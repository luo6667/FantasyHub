package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

type ReviewService struct {
	rounds  memoryReviewRounds
	imports ReviewImports
	repos   *repo.Repositories
	now     func() time.Time
}

func NewReviewService(repos *repo.Repositories, now func() time.Time) *ReviewService {
	return &ReviewService{repos: repos, now: now}
}

type ReviewSource struct {
	ErrorMsg      string           `json:"error_msg"`
	Categories    []string         `json:"categories"`
	DocID         uuid.UUID        `json:"doc_id"`
	Title         string           `json:"title"`
	SourceType    model.SourceType `json:"source_type"`
	Status        model.DocStatus  `json:"status"`
	FileSizeBytes int64            `json:"file_size_bytes"`
	CardCount     int              `json:"card_count"`
	DueCount      int              `json:"due_count"`
	LearningCount int              `json:"learning_count"`
	MasteredCount int              `json:"mastered_count"`
}

func reviewSource(doc model.ReviewDocument, cardCount, dueCount int) ReviewSource {
	return ReviewSource{DocID: doc.ID, Title: doc.Title, SourceType: doc.SourceType, Status: doc.Status,
		FileSizeBytes: doc.FileSizeBytes, CardCount: cardCount, DueCount: dueCount, ErrorMsg: doc.ErrorMsg, Categories: nonNilSlice(doc.Categories)}
}

type ReviewScheduleView struct {
	NextReviewAt time.Time          `json:"next_review_at"`
	IntervalDays int                `json:"interval_days"`
	MasteryState model.MasteryState `json:"mastery_state"`
}

type ReviewCardView struct {
	ReviewScheduleView
	ID             uuid.UUID        `json:"id"`
	DocID          uuid.UUID        `json:"doc_id"`
	ChunkID        *uuid.UUID       `json:"chunk_id"`
	HeadingPath    string           `json:"heading_path"`
	Question       string           `json:"question"`
	Answer         string           `json:"answer"`
	Hint           string           `json:"hint"`
	Difficulty     model.Difficulty `json:"difficulty"`
	Tags           []string         `json:"tags"`
	ReviewCount    int              `json:"review_count"`
	LastReviewedAt *time.Time       `json:"last_reviewed_at"`
}

type ReviewPatch struct {
	Question     *string             `json:"question"`
	Answer       *string             `json:"answer"`
	Tags         *[]string           `json:"tags"`
	RoundID      uuid.UUID           `json:"round_id"`
	MasteryState *model.MasteryState `json:"mastery_state"`
}

type ReviewRecord struct {
	CardID       uuid.UUID          `json:"card_id"`
	Question     string             `json:"question"`
	Rating       model.ReviewRating `json:"rating"`
	IntervalDays int                `json:"interval_days"`
	ReviewedAt   time.Time          `json:"reviewed_at"`
}

type RetentionPoint struct {
	Day       int `json:"day"`
	Retention int `json:"retention"`
}

type ReviewProgress struct {
	ReviewedCount int `json:"reviewed_count"`
	DueCount      int `json:"due_count"`
}

type ReviewStats struct {
	MasteryDistribution map[model.MasteryState]int `json:"mastery_distribution"`
	ForgettingCurve     []RetentionPoint           `json:"forgetting_curve"`
	RecentReviews       []ReviewRecord             `json:"recent_reviews"`
	TodayProgress       ReviewProgress             `json:"today_progress"`
}

func reviewDue(card model.ReviewCard, now time.Time) bool {
	return !card.NextReviewAt.IsZero() && !card.NextReviewAt.After(now)
}

func (s *ReviewService) Sources(ctx context.Context) ([]ReviewSource, error) {
	docs, err := s.repos.Documents.List(ctx)
	if err != nil {
		return nil, err
	}
	cards, err := s.repos.ReviewCards.List(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	type counts struct{ total, due, learning, mastered int }
	byDocument := make(map[uuid.UUID]counts, len(docs))
	for _, card := range cards {
		count := byDocument[card.DocID]
		count.total++
		if reviewDue(card, now) {
			count.due++
		}
		switch card.MasteryState {
		case model.MasteryStateLearning:
			count.learning++
		case model.MasteryStateMastered:
			count.mastered++
		}
		byDocument[card.DocID] = count
	}
	slices.SortStableFunc(docs, func(a, b model.ReviewDocument) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	out := make([]ReviewSource, 0)
	for _, doc := range docs {
		count := byDocument[doc.ID]
		source := reviewSource(doc, count.total, count.due)
		source.LearningCount, source.MasteredCount = count.learning, count.mastered
		out = append(out, source)
	}
	return out, nil
}

func (s *ReviewService) Points(ctx context.Context, docID uuid.UUID) ([]ReviewCardView, error) {
	if _, err := s.repos.Documents.Get(ctx, docID); err != nil {
		return nil, err
	}
	passages, err := s.repos.Chunks.ForDocument(ctx, docID, nil, 0)
	if err != nil {
		return nil, err
	}
	order := make(map[uuid.UUID]int, len(passages))
	for i, passage := range passages {
		order[passage.ID] = i
	}
	cards, err := s.Queue(ctx, docID, "all")
	if err != nil {
		return nil, err
	}
	position := func(card ReviewCardView) int {
		if card.ChunkID != nil {
			if i, ok := order[*card.ChunkID]; ok {
				return i
			}
		}
		return len(passages)
	}
	slices.SortFunc(cards, func(a, b ReviewCardView) int {
		if order := position(a) - position(b); order != 0 {
			return order
		}
		return slices.Compare(a.ID[:], b.ID[:])
	})
	return cards, nil
}

func (s *ReviewService) Queue(ctx context.Context, docID uuid.UUID, filter string) ([]ReviewCardView, error) {
	if !validReviewFilter(filter) {
		return nil, fmt.Errorf("%w: invalid review filter", ErrInvalidInput)
	}
	cards, err := s.repos.ReviewCards.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(cards, func(a, b model.ReviewCard) int { return a.NextReviewAt.Compare(b.NextReviewAt) })
	now := s.now()
	out := make([]ReviewCardView, 0)
	for _, card := range cards {
		if docID != uuid.Nil && card.DocID != docID {
			continue
		}
		switch filter {
		case "due":
			if !reviewDue(card, now) {
				continue
			}
		case "learning", "mastered":
			if string(card.MasteryState) != filter {
				continue
			}
		}
		out = append(out, reviewCardView(card))
	}
	return out, nil
}

func (s *ReviewService) Rate(ctx context.Context, id uuid.UUID, rating model.ReviewRating) (ReviewScheduleView, error) {
	return s.RateInRound(ctx, id, rating, uuid.Nil)
}

func (s *ReviewService) RateInRound(ctx context.Context, id uuid.UUID, rating model.ReviewRating, round uuid.UUID) (ReviewScheduleView, error) {
	if !rating.Valid() {
		return ReviewScheduleView{}, fmt.Errorf("%w: invalid review rating", ErrInvalidInput)
	}
	now := s.now()
	var out ReviewScheduleView
	err := s.withRoundConsumption(round, id, func() error {
		return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
			card, err := tx.ReviewCards.Get(ctx, id)
			if err != nil {
				return err
			}
			if round != uuid.Nil && tx.Pages != nil {
				if err := tx.Pages.ConsumeReviewRoundCard(ctx, round, id); err != nil {
					return err
				}
			}
			schedule, err := ScheduleReview(card, rating, now)
			if err != nil {
				return err
			}
			card.NextReviewAt, card.IntervalDays, card.MasteryState = schedule.NextReviewAt, schedule.IntervalDays, schedule.MasteryState
			card.LastReviewedAt, card.UpdatedAt = &now, now
			card.ReviewCount++
			if err := tx.ReviewCards.Update(ctx, card); err != nil {
				return err
			}
			out = reviewScheduleView(card)
			return tx.ReviewLogs.Create(ctx, &model.ReviewLog{
				CardID: id, Rating: rating, ReviewedAt: now, IntervalDays: schedule.IntervalDays, RetentionEst: schedule.RetentionEst,
			})
		})
	})
	return out, err
}

func (s *ReviewService) Edit(ctx context.Context, id uuid.UUID, patch ReviewPatch) (ReviewCardView, error) {
	if patch.Question == nil && patch.Answer == nil && patch.Tags == nil && patch.MasteryState == nil {
		return ReviewCardView{}, fmt.Errorf("%w: review patch is empty", ErrInvalidInput)
	}
	if patch.Question != nil && strings.TrimSpace(*patch.Question) == "" ||
		patch.Answer != nil && strings.TrimSpace(*patch.Answer) == "" ||
		patch.MasteryState != nil && *patch.MasteryState != model.MasteryStateMastered {
		return ReviewCardView{}, fmt.Errorf("%w: invalid review patch", ErrInvalidInput)
	}
	round := uuid.Nil
	if patch.MasteryState != nil {
		round = patch.RoundID
	}
	now := s.now()
	var out ReviewCardView
	err := s.withRoundConsumption(round, id, func() error {
		return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
			card, err := tx.ReviewCards.Get(ctx, id)
			if err != nil {
				return err
			}
			if round != uuid.Nil && tx.Pages != nil {
				if err := tx.Pages.ConsumeReviewRoundCard(ctx, round, id); err != nil {
					return err
				}
			}
			if patch.Question != nil {
				card.Question = strings.TrimSpace(*patch.Question)
			}
			if patch.Answer != nil {
				card.Answer = strings.TrimSpace(*patch.Answer)
			}
			if patch.Tags != nil {
				card.Tags = normalizeTags(*patch.Tags)
			}
			if patch.MasteryState != nil {
				schedule, err := ScheduleReview(card, model.ReviewRatingRemembered, now)
				if err != nil {
					return err
				}
				card.MasteryState, card.IntervalDays, card.NextReviewAt = schedule.MasteryState, schedule.IntervalDays, schedule.NextReviewAt
			}
			card.UpdatedAt = now
			out = reviewCardView(card)
			return tx.ReviewCards.Update(ctx, card)
		})
	})
	return out, err
}

func (s *ReviewService) DeleteCard(ctx context.Context, id uuid.UUID) error {
	return s.repos.DeleteReviewCard(ctx, id)
}

func (s *ReviewService) Stats(ctx context.Context) (ReviewStats, error) {
	now := s.now()
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, now.Location())
	tomorrow := today.AddDate(0, 0, 1)
	out := ReviewStats{
		MasteryDistribution: map[model.MasteryState]int{"new": 0, "learning": 0, "fading": 0, "mastered": 0},
		ForgettingCurve:     []RetentionPoint{}, RecentReviews: []ReviewRecord{},
	}
	if s.repos.Pages != nil {
		stats, err := s.repos.Pages.ReviewStats(ctx, now, today, tomorrow)
		if err != nil {
			return ReviewStats{}, err
		}
		out.TodayProgress.ReviewedCount = stats.ReviewedToday
		for _, row := range stats.States {
			if row.MasteryState.Valid() {
				out.MasteryDistribution[row.MasteryState] = row.Total
			}
			out.TodayProgress.DueCount += row.Due
		}
		for _, point := range stats.Retention {
			out.ForgettingCurve = append(out.ForgettingCurve, RetentionPoint{point.Day, point.Retention})
		}
		for _, record := range stats.Records {
			out.RecentReviews = append(out.RecentReviews, ReviewRecord(record))
		}
		return out, nil
	}
	cards, err := s.repos.ReviewCards.List(ctx)
	if err != nil {
		return ReviewStats{}, err
	}
	logs, err := s.repos.ReviewLogs.List(ctx)
	if err != nil {
		return ReviewStats{}, err
	}
	withHistory := 0
	days := []int{0, 1, 3, 7, 14, 30}
	totals := make([]float64, len(days))
	questions := make(map[uuid.UUID]string, len(cards))
	for _, card := range cards {
		questions[card.ID] = card.Question
		if card.MasteryState.Valid() {
			out.MasteryDistribution[card.MasteryState]++
		}
		if reviewDue(card, now) {
			out.TodayProgress.DueCount++
		}
		if card.LastReviewedAt == nil || card.IntervalDays <= 0 {
			continue
		}
		withHistory++
		for i, day := range days {
			point := card.LastReviewedAt.Add(time.Duration(day) * 24 * time.Hour)
			totals[i] += float64(EstimateRetention(*card.LastReviewedAt, card.IntervalDays, point))
		}
	}
	if withHistory > 0 {
		for i, day := range days {
			out.ForgettingCurve = append(out.ForgettingCurve, RetentionPoint{day, int(math.Round(100 * totals[i] / float64(withHistory)))})
		}
	}
	slices.SortStableFunc(logs, func(a, b model.ReviewLog) int { return b.ReviewedAt.Compare(a.ReviewedAt) })
	reviewedToday := make(map[uuid.UUID]struct{})
	for _, entry := range logs {
		question, exists := questions[entry.CardID]
		if !exists {
			continue
		}
		if !entry.ReviewedAt.Before(today) && entry.ReviewedAt.Before(tomorrow) {
			reviewedToday[entry.CardID] = struct{}{}
		}
		if len(out.RecentReviews) < 8 {
			out.RecentReviews = append(out.RecentReviews, ReviewRecord{
				CardID: entry.CardID, Question: question, Rating: entry.Rating, IntervalDays: entry.IntervalDays, ReviewedAt: entry.ReviewedAt,
			})
		}
	}
	out.TodayProgress.ReviewedCount = len(reviewedToday)
	return out, nil
}

func reviewScheduleView(card model.ReviewCard) ReviewScheduleView {
	return ReviewScheduleView{card.NextReviewAt, card.IntervalDays, card.MasteryState}
}

func reviewCardView(card model.ReviewCard) ReviewCardView {
	return ReviewCardView{
		ReviewScheduleView: reviewScheduleView(card), ID: card.ID, DocID: card.DocID, ChunkID: card.ChunkID,
		HeadingPath: card.HeadingPath, Question: card.Question, Answer: card.Answer, Hint: card.Hint,
		Difficulty: card.Difficulty, Tags: nonNilSlice(card.Tags), ReviewCount: card.ReviewCount, LastReviewedAt: card.LastReviewedAt,
	}
}

func (s *ReviewService) SummaryPage(ctx context.Context, text string, desc bool, page, size int) (repo.ReviewSummaryPage, error) {
	if s.repos.ReviewSummaryPage != nil {
		return s.repos.ReviewSummaryPage(ctx, text, desc, page, size)
	}
	result := repo.ReviewSummaryPage{Items: []repo.ReviewSummaryRow{}, PageSize: size}
	cards, err := s.repos.ReviewCards.List(ctx)
	if err != nil {
		return result, err
	}
	text = strings.ToLower(strings.TrimSpace(text))
	cards = slices.DeleteFunc(cards, func(card model.ReviewCard) bool { return !strings.Contains(strings.ToLower(card.Question), text) })
	slices.SortStableFunc(cards, func(a, b model.ReviewCard) int {
		if desc {
			return b.ReviewCount - a.ReviewCount
		}
		return a.ReviewCount - b.ReviewCount
	})
	result.Total = len(cards)
	result.Page = min(page, max(1, (result.Total+size-1)/size))
	start := (result.Page - 1) * size
	titles := make(map[uuid.UUID]string)
	for _, card := range cards[start:min(start+size, result.Total)] {
		if _, ok := titles[card.DocID]; !ok {
			doc, err := s.repos.Documents.Get(ctx, card.DocID)
			if err != nil && err != repo.ErrNotFound {
				return result, err
			}
			titles[card.DocID] = doc.Title
		}
	}
	for _, card := range cards[start:min(start+size, result.Total)] {
		result.Items = append(result.Items, repo.ReviewSummaryRow{ID: card.ID, DocID: card.DocID, SourceTitle: titles[card.DocID], Question: card.Question, ReviewCount: card.ReviewCount, LastReviewedAt: card.LastReviewedAt})
	}
	return result, nil
}
