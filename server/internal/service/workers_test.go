package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
	amqp "github.com/rabbitmq/amqp091-go"
)

type testingPublisher struct {
	messages []mq.Envelope
	routes   []string
}

func (p *testingPublisher) Publish(_ context.Context, exchange, key string, wire amqp.Publishing) error {
	var message mq.Envelope
	if err := json.Unmarshal(wire.Body, &message); err != nil {
		return err
	}
	p.messages = append(p.messages, message)
	p.routes = append(p.routes, exchange+"/"+key)
	return nil
}

type workerDelivery struct {
	deliveries   chan amqp.Delivery
	queue        string
	prefetch     int
	expectedQos  int
	dispositions []string
}

func (d *workerDelivery) Qos(count, size int, global bool) error {
	if count != d.expectedQos || size != 0 || global {
		return fmt.Errorf("unexpected QoS (%d, %d, %t)", count, size, global)
	}
	d.prefetch = count
	return nil
}

func (d *workerDelivery) ConsumeWithContext(_ context.Context, queue, _ string, autoAck, exclusive, noLocal, noWait bool, _ amqp.Table) (<-chan amqp.Delivery, error) {
	if queue != d.queue || d.prefetch == 0 || autoAck || exclusive || noLocal || noWait {
		return nil, fmt.Errorf("unexpected subscription options for %s", queue)
	}
	return d.deliveries, nil
}

func (d *workerDelivery) Ack(_ uint64, multiple bool) error {
	if multiple {
		return errors.New("unexpected batch acknowledgement")
	}
	d.dispositions = append(d.dispositions, "ack")
	return nil
}

func (d *workerDelivery) Nack(_ uint64, multiple, requeue bool) error {
	if multiple {
		return errors.New("unexpected batch rejection")
	}
	if requeue {
		d.dispositions = append(d.dispositions, "requeue")
	} else {
		d.dispositions = append(d.dispositions, "dlq")
	}
	return nil
}

func (d *workerDelivery) Reject(tag uint64, requeue bool) error {
	return d.Nack(tag, false, requeue)
}

type workerModel struct {
	bookmarkInput ai.BookmarkInput
	cardCalls     int
	weekCalls     int
}

func (m *workerModel) EnrichBookmark(_ context.Context, in ai.BookmarkInput) (ai.BookmarkEnrichment, error) {
	m.bookmarkInput = in
	return ai.BookmarkEnrichment{Tags: []string{"RAG"}, SuggestedPurpose: model.PurposeLearn}, nil
}

func (m *workerModel) ExtractCards(_ context.Context, sources []ai.StudySource) (ai.ExtractedCards, error) {
	m.cardCalls++
	card := ai.ExtractedCard{Question: "What is a vector?", Answer: "A sequence of values.", Difficulty: model.DifficultyEasy, HeadingPath: sources[0].HeadingPath}
	return ai.ExtractedCards{Cards: []ai.ExtractedCard{card, card}}, nil
}

func (m *workerModel) SummarizeWeek(context.Context, any) (ai.WeeklySummary, error) {
	m.weekCalls++
	return ai.WeeklySummary{
		AISummary: "Weekly summary", RepoComments: []ai.RepoComment{{Name: "example/project", AIComment: "An AI comment"}},
		Recommendations: []ai.Recommendation{{Title: "Project", URL: "https://github.com/example/project", Reason: "Relevant"}},
	}, nil
}

type workerPage struct{}

func (workerPage) Fetch(context.Context, string, string) (scraper.Page, error) {
	return scraper.Page{Title: "Page", Content: "Fetched", Status: model.ScrapeStatusSuccess}, nil
}

type workerWeeklySources struct{}

func (workerWeeklySources) LoadWeek(_ context.Context, start, _ time.Time) (service.ReportInputs, error) {
	return service.ReportInputs{
		Trending: []service.TrendingRepo{{Name: "example/project", URL: "https://github.com/example/project", Lang: "Go",
			Stars: 55, DeltaStars: 12, Tags: []string{"Go"}}},
		News: []service.ReportArticle{{Title: "New OpenAI release", URL: "https://example.org/ai", PublishedAt: start}},
	}, nil
}

type workerMail struct{ subjects []string }

func (*workerMail) Enabled() bool { return true }

func (m *workerMail) Send(_ context.Context, subject, _ string) error {
	m.subjects = append(m.subjects, subject)
	return nil
}

type workerEvents struct {
	types []ws.EventType
	last  any
}

func (e *workerEvents) Broadcast(event ws.EventType, data any) (int, error) {
	e.types = append(e.types, event)
	e.last = data
	return 1, nil
}

type workerPR struct{ observed service.ObservedPR }

func (pr workerPR) PullRequests(context.Context, string, time.Time, map[string]model.GitHubPR) ([]service.ObservedPR, error) {
	return []service.ObservedPR{pr.observed}, nil
}

func fixtureWorkers() (service.Workers, *testingPublisher, service.JobLedger) {
	now := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	repos := repo.NewMemory()
	publisher := &testingPublisher{}
	jobs := service.NewJobDispatcher(repos.JobRuns, publisher, clock)
	worker := service.Workers{
		Repos: repos, Jobs: jobs, AI: &workerModel{}, Events: &workerEvents{},
		Pages: workerPage{}, Documents: service.LocalDocumentLoader{}, Reports: workerWeeklySources{}, Mailer: &workerMail{},
		PROwner: "owner", Now: clock,
	}
	return worker, publisher, service.JobLedger{Runs: repos.JobRuns, Reservations: repo.NewMemoryReservations(clock), Now: clock}
}

func testEnvelope(t *testing.T, w service.Workers, event mq.EventType, key string, value any) mq.Envelope {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	message, err := mq.NewEnvelope(uuid.New(), event, key, w.Now(), data)
	if err != nil {
		t.Fatal(err)
	}
	return message
}

func runRegistered(t *testing.T, w service.Workers, ledger service.JobLedger, message mq.Envelope) {
	t.Helper()
	publisher := &testingPublisher{}
	dispositions := deliverWorkerMessages(t, w, ledger, publisher, message)
	if !slices.Equal(dispositions, []string{"ack"}) || len(publisher.messages) != 0 {
		t.Fatalf("consume %s: dispositions %v, retry messages %v", message.EventType, dispositions, publisher.messages)
	}
}

func deliverWorkerMessages(t *testing.T, w service.Workers, ledger service.JobLedger, publisher mq.Publisher, messages ...mq.Envelope) []string {
	t.Helper()
	event := messages[0].EventType
	prefetch := map[mq.EventType]int{
		mq.BookmarkEnrich: 3, mq.ReviewImport: 2, mq.ReportWeekly: 1, mq.ReportNotify: 1, mq.PRSync: 1,
	}
	delivery := &workerDelivery{
		deliveries: make(chan amqp.Delivery, len(messages)), queue: "q." + string(event), expectedQos: prefetch[event],
	}
	for i, message := range messages {
		body, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		delivery.deliveries <- amqp.Delivery{Acknowledger: delivery, DeliveryTag: uint64(i + 1), Body: body}
	}
	close(delivery.deliveries)
	for _, registration := range w.Registrations() {
		if registration.Event == event {
			err := mq.Consume(context.Background(), delivery, publisher, ledger, event, registration.Handler)
			if !errors.Is(err, mq.ErrConsumerClosed) {
				t.Fatalf("consume %s: %v", event, err)
			}
			return delivery.dispositions
		}
	}
	t.Fatalf("missing handler for %s", event)
	return nil
}

func TestBookmarkWorkerPreservesUserMetadataAndUsesSelectedText(t *testing.T) {
	w, _, ledger := fixtureWorkers()
	ctx := context.Background()
	row := model.Bookmark{URL: "https://example.com", Title: "User title", EnrichStatus: model.EnrichStatusPending,
		Purpose: model.PurposeReference, Tags: []string{"user"}}
	if err := w.Repos.Bookmarks.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	message := testEnvelope(t, w, mq.BookmarkEnrich, "bookmark", service.BookmarkEnrichTask{BookmarkID: row.ID, SelectedText: "Selection"})
	runRegistered(t, w, ledger, message)
	row, err := w.Repos.Bookmarks.Get(ctx, row.ID)
	if err != nil || row.EnrichStatus != model.EnrichStatusReady || row.Title != "User title" || row.Purpose != model.PurposeReference ||
		row.ContentSnapshot != "Selection" || row.Tags[0] != "user" || w.AI.(*workerModel).bookmarkInput.Content != "Selection" {
		t.Fatalf("bookmark = %+v, err %v", row, err)
	}
}

type unavailablePage struct{}

func (unavailablePage) Fetch(context.Context, string, string) (scraper.Page, error) {
	return scraper.Page{}, errors.New("web source unavailable")
}

func TestBookmarkWorkerCoalescesDuplicateDedupeKeyDuringRetryAndDeadLettersFailure(t *testing.T) {
	w, _, ledger := fixtureWorkers()
	w.Pages = unavailablePage{}
	ctx := context.Background()
	row := model.Bookmark{URL: "https://example.com", Title: "Page", EnrichStatus: model.EnrichStatusPending}
	if err := w.Repos.Bookmarks.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	task := service.BookmarkEnrichTask{BookmarkID: row.ID}
	first := testEnvelope(t, w, mq.BookmarkEnrich, "bookmark:"+row.ID.String(), task)
	duplicate := testEnvelope(t, w, mq.BookmarkEnrich, first.DedupeKey, task)
	retries := &testingPublisher{}
	dispositions := deliverWorkerMessages(t, w, ledger, retries, first, first, duplicate)
	if !slices.Equal(dispositions, []string{"ack", "ack", "ack"}) ||
		!slices.Equal(retries.routes, []string{"fh.retry/bookmark.enrich.retry.1"}) {
		t.Fatalf("first delivery and duplicates: dispositions %v, retry routes %v", dispositions, retries.routes)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		message := retries.messages[len(retries.messages)-1]
		if message.Attempt != attempt || message.JobID != first.JobID || string(message.Payload) != string(first.Payload) {
			t.Fatalf("unexpected retry envelope %+v", message)
		}
		want := "ack"
		if attempt == 3 {
			want = "dlq"
		}
		if got := deliverWorkerMessages(t, w, ledger, retries, message); !slices.Equal(got, []string{want}) {
			t.Fatalf("retry %d got %v, want %s", attempt, got, want)
		}
	}
	if !slices.Equal(retries.routes, []string{
		"fh.retry/bookmark.enrich.retry.1", "fh.retry/bookmark.enrich.retry.2", "fh.retry/bookmark.enrich.retry.3",
	}) {
		t.Fatalf("retry routes = %v", retries.routes)
	}
	bookmarkService := service.NewBookmarkService(w.Repos, w.Jobs, w.Now)
	groups, err := bookmarkService.List(ctx, service.BookmarkQuery{})
	if err != nil {
		t.Fatal(err)
	}
	events := w.Events.(*workerEvents)
	if len(groups) != 1 || groups[0].EnrichStatus != model.EnrichStatusFailed || groups[0].ErrorMsg == "" ||
		!slices.Equal(events.types, []ws.EventType{ws.BookmarkReady}) {
		t.Fatalf("terminal failure: bookmarks %v, notifications %v", groups, events.types)
	}
}

func TestReportWorkerPersistsMetricsAndSendsOneNotification(t *testing.T) {
	w, pub, ledger := fixtureWorkers()
	ctx := context.Background()
	message := testEnvelope(t, w, mq.ReportWeekly, "report", map[string]string{"issue_key": "2026-W52"})
	runRegistered(t, w, ledger, message)
	runRegistered(t, w, ledger, message)
	if len(pub.messages) != 1 || pub.messages[0].EventType != mq.ReportNotify {
		t.Fatalf("notification jobs = %+v", pub.messages)
	}
	runRegistered(t, w, ledger, pub.messages[0])
	runRegistered(t, w, ledger, pub.messages[0])
	reportService := service.NewReportService(w.Repos, w.Jobs, nil, w.Now)
	report, err := reportService.Get(ctx, "2026-W52")
	if err != nil || report.Status != model.ReportStatusReady || report.Metrics.NewStars != 12 || report.Metrics.NewsCount != 1 ||
		len(report.TrendingRepos) != 1 || report.TrendingRepos[0].AIComment != "An AI comment" || len(report.Recommendations) != 1 ||
		report.Recommendations[0].Stars != 55 {
		t.Fatalf("generated report = %+v, err %v", report, err)
	}
	rows, err := w.Repos.Reports.List(ctx)
	if err != nil || rows[0].NotifiedAt == nil || len(w.Mailer.(*workerMail).subjects) != 1 || w.AI.(*workerModel).weekCalls != 1 {
		t.Fatalf("notification state = %+v, err %v", rows, err)
	}
}

func TestPRWorkerPreservesAcknowledgementOnResync(t *testing.T) {
	w, _, ledger := fixtureWorkers()
	ctx := context.Background()
	observed := service.ObservedPR{
		Row: model.GitHubPR{RepoFullName: "example/project", PRNumber: 6, Title: "Improve CI", State: model.PRStateOpen},
		Activities: []service.PRActivity{
			{Kind: service.PRActivityChangesRequested, Author: "maintainer", OccurredAt: w.Now().Add(-2 * time.Minute)},
			{Kind: service.PRActivityComment, Author: "OWNER", OccurredAt: w.Now().Add(-time.Minute)},
		},
	}
	w.PRs = workerPR{observed}
	runRegistered(t, w, ledger, testEnvelope(t, w, mq.PRSync, "pr:sync", struct{}{}))
	rows, err := w.Repos.PullRequests.List(ctx)
	if err != nil || len(rows) != 1 || !rows[0].HasNewFeedback || rows[0].LastFeedbackBy != "maintainer" {
		t.Fatalf("PRs = %+v, err %v", rows, err)
	}
	prs := service.NewPRService(w.Repos, w.Jobs, w.Now)
	if _, err := prs.Acknowledge(ctx, rows[0].ID); err != nil {
		t.Fatal(err)
	}
	runRegistered(t, w, ledger, testEnvelope(t, w, mq.PRSync, "pr:sync", struct{}{}))
	rows, err = w.Repos.PullRequests.List(ctx)
	events := w.Events.(*workerEvents)
	if err != nil || len(rows) != 1 || rows[0].HasNewFeedback || len(events.types) != 1 || events.types[0] != ws.PRFeedback {
		t.Fatalf("PRs = %+v, events %v, err %v", rows, events.types, err)
	}
}

func TestJobLedgerSkipsOldAttemptsAndPersistsDeadLetters(t *testing.T) {
	w, _, ledger := fixtureWorkers()
	ctx := context.Background()
	message := testEnvelope(t, w, mq.PRSync, "pr:sync", struct{}{})
	calls := 0
	run := func(message mq.Envelope, outcome mq.JobOutcome, want mq.Disposition) {
		t.Helper()
		disposition, err := ledger.WithJob(ctx, message, func() (mq.JobOutcome, error) {
			calls++
			return outcome, nil
		})
		if err != nil || disposition != want {
			t.Fatalf("disposition %v, err %v, want %v", disposition, err, want)
		}
	}
	run(message, mq.JobRetryScheduled, mq.Acknowledge)
	run(message, mq.JobSucceeded, mq.Acknowledge)
	message.Attempt++
	run(message, mq.JobFailed, mq.DeadLetter)
	run(message, mq.JobSucceeded, mq.DeadLetter)
	if calls != 2 {
		t.Fatalf("work called %d times", calls)
	}
	row, err := w.Repos.JobRuns.Get(ctx, message.JobID)
	if err != nil || row.Status != model.JobStatusFailed || row.FinishedAt == nil {
		t.Fatalf("recorded run = %+v, err %v", row, err)
	}
}

type subscriptionBroker struct{ subscribed chan mq.EventType }

func (b subscriptionBroker) Consume(ctx context.Context, _ mq.JobStore, event mq.EventType, _ mq.Handler) error {
	b.subscribed <- event
	<-ctx.Done()
	return ctx.Err()
}

func TestConsumerRunnerStartsAllSubscriptions(t *testing.T) {
	w, _, ledger := fixtureWorkers()
	registrations := w.Registrations()
	if err := mq.ValidateConsumers(registrations[:len(registrations)-1]); err == nil {
		t.Fatal("partial consumer registration accepted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	broker := subscriptionBroker{make(chan mq.EventType, 7)}
	done := make(chan error, 1)
	go func() { done <- mq.RunConsumers(ctx, broker, ledger, registrations, nil) }()
	want := map[mq.EventType]bool{
		mq.BookmarkEnrich: true, mq.ReviewImport: true,
		mq.ReportWeekly: true, mq.ReportNotify: true, mq.PRSync: true,
	}
	for len(want) > 0 {
		select {
		case event := <-broker.subscribed:
			if !want[event] {
				t.Fatalf("unexpected subscription %s", event)
			}
			delete(want, event)
		case <-ctx.Done():
			t.Fatalf("missing subscriptions %v", want)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("runner finished with %v", err)
	}
}

func TestBookmarkWithoutTitleUsesFetchedPage(t *testing.T) {
	w, pub, ledger := fixtureWorkers()
	svc := service.NewBookmarkService(w.Repos, w.Jobs, w.Now)
	purpose := model.PurposeLearn
	item, err := svc.Create(context.Background(), service.BookmarkCreate{URL: "https://example.org/page", Purpose: &purpose})
	if err != nil || item.Title != "example.org" {
		t.Fatal(item, err)
	}
	runRegistered(t, w, ledger, pub.messages[0])
	row, err := w.Repos.Bookmarks.Get(context.Background(), item.ID)
	if err != nil || row.Title != "Page" {
		t.Fatal(row, err)
	}
}

func TestReviewPDFImportKeepsPageLocation(t *testing.T) {
	ctx := context.Background()
	w, publisher, ledger := fixtureWorkers()
	parser := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		raw, err := io.ReadAll(req.Body)
		if err != nil || req.URL.Path != "/parse" || req.Header.Get("Content-Type") != "application/pdf" ||
			!strings.HasPrefix(string(raw), "%PDF-") {
			t.Error("parser did not receive the original PDF")
			res.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(res, `{"pages":[{"page_no":3,"markdown":"# 原子操作\n\n原子操作整体完成。"}]}`)
	}))
	defer parser.Close()
	w.Documents = service.LocalDocumentLoader{ParserURL: parser.URL}
	reviews := service.NewReviewService(w.Repos, w.Now)
	reviews.EnableImports(service.ReviewImports{
		Files: service.NewDiskDocuments(t.TempDir()), Jobs: w.Jobs, ParserAvailable: true,
	})
	source, err := reviews.Upload(ctx, "notes.pdf", strings.NewReader("%PDF-1.4\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(publisher.messages) != 1 || publisher.messages[0].EventType != mq.ReviewImport {
		t.Fatalf("expected one review import, got %+v", publisher.messages)
	}
	runRegistered(t, w, ledger, publisher.messages[0])
	cards, err := reviews.Points(ctx, source.DocID)
	if err != nil || len(cards) != 1 || cards[0].ChunkID == nil {
		t.Fatalf("points: %+v, %v", cards, err)
	}
	excerpt, err := reviews.Excerpt(ctx, *cards[0].ChunkID)
	if err != nil || excerpt.HeadingPath != "原子操作" || excerpt.PageNo == nil || *excerpt.PageNo != 3 {
		t.Fatalf("excerpt: %+v, %v", excerpt, err)
	}
}
