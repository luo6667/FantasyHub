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
	repos *repo.Repositories
	now   func() time.Time
}

func NewReviewService(repos *repo.Repositories, now func() time.Time) *ReviewService {
	return &ReviewService{repos: repos, now: now}
}

type ReviewSource struct {
	DocID         uuid.UUID        `json:"doc_id"`
	Title         string           `json:"title"`
	SourceType    model.SourceType `json:"source_type"`
	Status        model.DocStatus  `json:"status"`
	FileSizeBytes int64            `json:"file_size_bytes"`
	CardCount     int              `json:"card_count"`
	DueCount      int              `json:"due_count"`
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
	total, due := map[uuid.UUID]int{}, map[uuid.UUID]int{}
	for _, card := range cards {
		total[card.DocID]++
		if reviewDue(card, now) {
			due[card.DocID]++
		}
	}
	slices.SortStableFunc(docs, func(a, b model.KBDocument) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	out := make([]ReviewSource, 0)
	for _, doc := range docs {
		if total[doc.ID] != 0 {
			out = append(out, ReviewSource{doc.ID, doc.Title, doc.SourceType, doc.Status, doc.FileSizeBytes, total[doc.ID], due[doc.ID]})
		}
	}
	return out, nil
}

func (s *ReviewService) Queue(ctx context.Context, docID uuid.UUID, filter string) ([]ReviewCardView, error) {
	switch filter {
	case "", "all", "due", "learning", "mastered":
	default:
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
	if !rating.Valid() {
		return ReviewScheduleView{}, fmt.Errorf("%w: invalid review rating", ErrInvalidInput)
	}
	now := s.now()
	var out ReviewScheduleView
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		card, err := tx.ReviewCards.Get(ctx, id)
		if err != nil {
			return err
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
	return out, err
}

func (s *ReviewService) Edit(ctx context.Context, id uuid.UUID, patch ReviewPatch) (ReviewCardView, error) {
	if patch.Question == nil && patch.Answer == nil && patch.MasteryState == nil {
		return ReviewCardView{}, fmt.Errorf("%w: review patch is empty", ErrInvalidInput)
	}
	if patch.Question != nil && strings.TrimSpace(*patch.Question) == "" ||
		patch.Answer != nil && strings.TrimSpace(*patch.Answer) == "" ||
		patch.MasteryState != nil && *patch.MasteryState != model.MasteryStateMastered {
		return ReviewCardView{}, fmt.Errorf("%w: invalid review patch", ErrInvalidInput)
	}
	now := s.now()
	var out ReviewCardView
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		card, err := tx.ReviewCards.Get(ctx, id)
		if err != nil {
			return err
		}
		if patch.Question != nil {
			card.Question = strings.TrimSpace(*patch.Question)
		}
		if patch.Answer != nil {
			card.Answer = strings.TrimSpace(*patch.Answer)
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
	return out, err
}

func (s *ReviewService) Stats(ctx context.Context) (ReviewStats, error) {
	cards, err := s.repos.ReviewCards.List(ctx)
	if err != nil {
		return ReviewStats{}, err
	}
	logs, err := s.repos.ReviewLogs.List(ctx)
	if err != nil {
		return ReviewStats{}, err
	}
	now := s.now()
	out := ReviewStats{
		MasteryDistribution: map[model.MasteryState]int{"new": 0, "learning": 0, "fading": 0, "mastered": 0},
		ForgettingCurve:     []RetentionPoint{}, RecentReviews: []ReviewRecord{},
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
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, now.Location())
	tomorrow := today.AddDate(0, 0, 1)
	slices.SortStableFunc(logs, func(a, b model.ReviewLog) int { return b.ReviewedAt.Compare(a.ReviewedAt) })
	for _, entry := range logs {
		if !entry.ReviewedAt.Before(today) && entry.ReviewedAt.Before(tomorrow) {
			out.TodayProgress.ReviewedCount++
		}
		if question, ok := questions[entry.CardID]; ok && len(out.RecentReviews) < 8 {
			out.RecentReviews = append(out.RecentReviews, ReviewRecord{
				CardID: entry.CardID, Question: question, Rating: entry.Rating, IntervalDays: entry.IntervalDays, ReviewedAt: entry.ReviewedAt,
			})
		}
	}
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
