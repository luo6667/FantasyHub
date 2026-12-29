package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/notifier"
	"github.com/luo6667/fantasy-hub/server/internal/profiles"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

func main() {
	check := flag.Bool("check-config", false, "validate configuration and consumer registrations, then exit")
	workers := flag.Bool("workers", false, "use PostgreSQL, Redis and the seven RabbitMQ consumers")
	flag.Parse()
	if err := run(*check, *workers); err != nil {
		log.Fatal(err)
	}
}

func run(check, enableWorkers bool) error {
	cfg, err := config.Load(".env", "../.env")
	if err != nil {
		return err
	}
	if err := cfg.Check(); err != nil {
		return err
	}
	if check {
		registrations := (service.Workers{}).Registrations()
		if err := mq.ValidateConsumers(registrations); err != nil {
			return err
		}
		log.Printf("Configuration OK (%d RabbitMQ consumers registered)", len(registrations))
		return nil
	}
	if cfg.Server.Environment == "prod" || cfg.Server.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	hub := ws.NewHub(cfg.Server.CORSOrigins)
	defer hub.Close()

	deps, err := buildDependencies(ctx, cfg, enableWorkers)
	if err != nil {
		return err
	}
	defer deps.close()
	repositories := deps.repositories
	jobs := service.NewJobDispatcher(repositories.JobRuns, deps.publisher, time.Now)
	knowledge := service.NewKnowledgeService(repositories, jobs, service.NewDiskDocuments(filepath.Join("data", "uploads")), cfg.AI.Embedding.Model, time.Now)
	var structured service.WorkerAI
	var digest service.BookmarkDigester
	var vectors ai.Vectorizer
	var chat handler.ChatStreamer
	var manager *profiles.Manager
	if cfg.AI.Chat.APIKey != "" || enableWorkers {
		clients, err := ai.NewClients(ctx, cfg.AI, nil)
		if err != nil {
			return err
		}
		if deps.pool != nil {
			fallback := clients.Chat
			if cfg.AI.Chat.APIKey == "" {
				fallback = nil
			}
			manager, err = profiles.New(deps.pool, fallback)
			if err != nil {
				return err
			}
			clients.Chat = manager
		}
		adapter := ai.Structured{Model: clients.Chat}
		structured, digest, vectors = adapter, adapter, clients.Vectors
		chat, err = ai.NewRAG(ctx, clients.Vectors, deps.retriever,
			clients.Rerank, clients.Chat, knowledge, knowledge)
		if err != nil {
			return err
		}
	}
	bookmarks := service.NewBookmarkService(repositories, jobs, digest, time.Now)
	system := service.NewSystemService(repositories, jobs, deps.reservations, hub, service.SystemOptions{
		Now: time.Now, PRMonitoringEnabled: strings.TrimSpace(cfg.GitHub.Username) != "",
		PRSyncStaleAfter: time.Duration(cfg.GitHub.PRSyncStaleMinutes) * time.Minute,
	})
	reports := service.NewReportService(repositories, jobs, bookmarks, time.Now)
	prs := service.NewPRService(repositories, jobs, time.Now)
	reviews := service.NewReviewService(repositories, time.Now)

	var registrations []mq.Registration
	var ledger service.JobLedger
	if deps.broker != nil {
		pages, err := scraper.NewWebScraper(cfg.JinaReader, nil)
		if err != nil {
			return err
		}
		feeds := scraper.NewFeedClient(nil)
		knowledge.SetImportSources(pages, feeds)
		github := service.GitHubMonitor{Client: scraper.NewGitHubClient(cfg.GitHub.Token, deps.etags, nil)}
		prs.Dates = github
		registrations = (service.Workers{
			Repos: repositories, Jobs: jobs, Knowledge: knowledge, AI: structured, Vectors: vectors,
			Pages: pages, Documents: service.LocalDocumentLoader{ParserURL: cfg.ParserServiceURL, Feeds: feeds},
			Reports: service.WeeklySources{Trending: scraper.NewTrendingClient(nil), Feeds: feeds},
			PRs:     github, PROwner: cfg.GitHub.Username, Mailer: notifier.NewSMTPMailer(cfg.SMTP, nil),
			Events: hub, Now: time.Now,
		}).Registrations()
		if err := mq.ValidateConsumers(registrations); err != nil {
			return err
		}
		ledger = service.JobLedger{Runs: repositories.JobRuns, Reservations: deps.reservations, Now: time.Now, Changed: system.BroadcastSyncStatus}
	}
	options := []handler.WorkspaceOption{handler.WithKnowledge(knowledge, chat), handler.WithDashboard(reports, prs, reviews)}
	if manager != nil {
		options = append(options, manager.Routes)
	}
	server := &http.Server{
		Addr: cfg.Server.Address(),
		Handler: handler.NewWorkspaceRouter(cfg.Server.CORSOrigins, bookmarks, system, hub,
			options...),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	if deps.broker != nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			err := mq.RunConsumers(ctx, deps.broker, ledger, registrations, func(event mq.EventType, err error) {
				log.Printf("consumer %s: %v", event, err)
			})
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("run consumers: %v", err)
			}
		}()
		defer func() {
			stop()
			<-done
		}()
	}
	log.Printf("Fantasy Hub listening on http://%s", listener.Addr())
	startupDone := make(chan struct{})
	go func() {
		defer close(startupDone)
		if err := runStartupTasks(ctx, jobs, system); err != nil && ctx.Err() == nil {
			log.Printf("startup catch-up: %v", err)
		}
	}()
	defer func() {
		stop()
		<-startupDone
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		hub.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		stop()
		<-done
		return err
	}
	<-done
	return nil
}

func runStartupTasks(ctx context.Context, jobs *service.JobDispatcher, system *service.SystemService) error {
	replayCtx, cancelReplay := context.WithTimeout(ctx, 30*time.Second)
	replayErr := jobs.ReplayQueued(replayCtx)
	cancelReplay()
	if replayErr != nil {
		replayErr = fmt.Errorf("replay queued jobs: %w", replayErr)
	}

	catchUpCtx, cancelCatchUp := context.WithTimeout(ctx, 30*time.Second)
	defer cancelCatchUp()
	_, catchUpErr := system.CatchUp(catchUpCtx)
	return errors.Join(replayErr, catchUpErr)
}
