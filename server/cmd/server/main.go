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

	einomodel "github.com/cloudwego/eino/components/model"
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
	workers := flag.Bool("workers", false, "use PostgreSQL, Redis and the RabbitMQ consumers")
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

	listener, err := net.Listen("tcp", cfg.Server.Address())
	if err != nil {
		return fmt.Errorf("start HTTP server on %s: %w", cfg.Server.Address(), err)
	}
	defer listener.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	hub := ws.NewHub(cfg.Server.CORSOrigins)
	defer hub.Close()

	deps, err := buildDependencies(ctx, cfg, enableWorkers)
	if err != nil {
		return err
	}
	defer deps.close()
	var startupDone, consumersDone <-chan struct{}
	defer func() {
		stop()
		if deps.broker != nil {
			if err := deps.broker.Close(); err != nil {
				log.Printf("close RabbitMQ: %v", err)
			}
		}
		timeout := time.NewTimer(3 * time.Second)
		defer timeout.Stop()
		for startupDone != nil || consumersDone != nil {
			select {
			case <-startupDone:
				startupDone = nil
			case <-consumersDone:
				consumersDone = nil
			case <-timeout.C:
				log.Print("timed out waiting for background jobs to stop")
				return
			}
		}
	}()
	repositories := deps.repositories
	jobs := service.NewJobDispatcher(repositories.JobRuns, deps.publisher, time.Now)
	var structured service.WorkerAI
	var manager *profiles.Manager
	var generator ai.Generator
	var fallback einomodel.BaseChatModel
	if cfg.AI.Chat.APIKey != "" {
		client, err := ai.NewChatModel(ctx, cfg.AI.Chat, nil)
		if err != nil {
			return err
		}
		generator = client
		fallback = client
	}
	if deps.pool != nil {
		manager, err = profiles.New(deps.pool, fallback)
		if err != nil {
			return err
		}
		generator = manager
	}
	if generator != nil {
		structured = ai.Structured{Model: generator}
	}
	bookmarks := service.NewBookmarkService(repositories, jobs, time.Now)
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
		reviews.EnableImports(service.ReviewImports{Files: service.NewDiskDocuments(filepath.Join("data", "review-uploads")), Jobs: jobs, ParserAvailable: cfg.ParserServiceURL != "", Events: hub})
		github := service.GitHubMonitor{Client: scraper.NewGitHubClient(cfg.GitHub.Token, deps.etags, nil)}
		prs.Dates = github
		registrations = (service.Workers{
			Repos: repositories, Jobs: jobs, AI: structured,
			Pages: pages, Documents: service.LocalDocumentLoader{ParserURL: cfg.ParserServiceURL},
			Reports: service.WeeklySources{Trending: scraper.NewTrendingClient(nil), Feeds: feeds},
			PRs:     github, PROwner: cfg.GitHub.Username, Mailer: notifier.NewSMTPMailer(cfg.SMTP, nil),
			Events: hub, Now: time.Now,
		}).Registrations()
		if err := mq.ValidateConsumers(registrations); err != nil {
			return err
		}
		ledger = service.JobLedger{Runs: repositories.JobRuns, Reservations: deps.reservations, Now: time.Now, Changed: system.BroadcastSyncStatus}
	}
	options := []handler.WorkspaceOption{handler.WithDashboard(reports, prs, reviews)}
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
	if deps.broker != nil {
		done := make(chan struct{})
		consumersDone = done
		go func() {
			defer close(done)
			err := mq.RunConsumers(ctx, deps.broker, ledger, registrations, func(event mq.EventType, err error) {
				log.Printf("consumer %s: %v", event, err)
			})
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("run consumers: %v", err)
			}
		}()
	}
	log.Printf("Fantasy Hub listening on http://%s", listener.Addr())
	startupFinished := make(chan struct{})
	startupDone = startupFinished
	go func() {
		defer close(startupFinished)
		if err := runStartupTasks(ctx, jobs, system); err != nil && ctx.Err() == nil {
			log.Printf("startup catch-up: %v", err)
		}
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
