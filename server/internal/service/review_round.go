package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

type ReviewRoundItem struct {
	ReviewCardView
	Position    int    `json:"position"`
	SourceTitle string `json:"source_title"`
}

type ReviewRoundView struct {
	RoundID   uuid.UUID         `json:"round_id"`
	Items     []ReviewRoundItem `json:"items"`
	Total     int               `json:"total"`
	Available int               `json:"available"`
	Completed int               `json:"completed"`
	Before    bool              `json:"before"`
	After     bool              `json:"after"`
}

type memoryReviewRound struct {
	expires   time.Time
	ids       []uuid.UUID
	consumed  map[uuid.UUID]bool
	available int
}

type memoryReviewRounds struct {
	sync.Mutex
	rounds map[uuid.UUID]*memoryReviewRound
}

func (s *ReviewService) Round(ctx context.Context, selection repo.ReviewSelection, cursor repo.ReviewRoundCursor, order string) (ReviewRoundView, error) {
	if !validReviewFilter(selection.Filter) || (order != "" && order != "normal" && order != "random") {
		return ReviewRoundView{}, fmt.Errorf("%w: invalid review queue options", ErrInvalidInput)
	}
	selection.Now = s.now()
	var err error
	if cursor.RoundID == uuid.Nil {
		if s.repos.Pages != nil {
			cursor.RoundID, err = s.repos.Pages.StartReviewRound(ctx, selection, order == "random")
		} else {
			cursor.RoundID, err = s.startMemoryRound(ctx, selection, order == "random")
		}
		if err != nil {
			return ReviewRoundView{}, err
		}
	}
	if s.repos.Pages == nil {
		return s.memoryBatch(ctx, cursor)
	}
	batch, err := s.repos.Pages.ReviewRoundBatch(ctx, cursor, selection.Now)
	out := ReviewRoundView{batch.RoundID, make([]ReviewRoundItem, 0, len(batch.Items)), batch.Total, batch.Available, batch.Completed, batch.Before, batch.After}
	for _, item := range batch.Items {
		out.Items = append(out.Items, ReviewRoundItem{reviewCardView(item.ReviewCard), item.Position, item.SourceTitle})
	}
	return out, err
}

func (s *ReviewService) startMemoryRound(ctx context.Context, selection repo.ReviewSelection, random bool) (uuid.UUID, error) {
	cards, err := s.Queue(ctx, uuid.Nil, selection.Filter)
	if err != nil {
		return uuid.Nil, err
	}
	sources, err := s.repos.Documents.List(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	titles := make(map[uuid.UUID]string, len(sources))
	for _, source := range sources {
		if len(selection.Categories) == 0 || slices.ContainsFunc(selection.Categories, func(category string) bool {
			return slices.Contains(source.Categories, category)
		}) {
			titles[source.ID] = source.Title
		}
	}
	id := uuid.New()
	round := &memoryReviewRound{expires: time.Now().Add(repo.ReviewRoundLifetime), consumed: make(map[uuid.UUID]bool)}
	for _, card := range cards {
		title, ok := titles[card.DocID]
		if !ok {
			continue
		}
		round.available++
		if selection.DocID != uuid.Nil && selection.DocID != card.DocID {
			continue
		}
		if matchesQuery(selection.Search, append([]string{title, card.Question, card.Answer}, card.Tags...)...) {
			round.ids = append(round.ids, card.ID)
		}
	}
	if random {
		rand.Shuffle(len(round.ids), func(i, j int) { round.ids[i], round.ids[j] = round.ids[j], round.ids[i] })
	}
	s.rounds.Lock()
	defer s.rounds.Unlock()
	for key, existing := range s.rounds.rounds {
		if !existing.expires.After(time.Now()) {
			delete(s.rounds.rounds, key)
		}
	}
	if s.rounds.rounds == nil {
		s.rounds.rounds = make(map[uuid.UUID]*memoryReviewRound)
	}
	s.rounds.rounds[id] = round
	return id, nil
}

func (s *ReviewService) memoryBatch(ctx context.Context, cursor repo.ReviewRoundCursor) (ReviewRoundView, error) {
	s.rounds.Lock()
	defer s.rounds.Unlock()
	round := s.rounds.rounds[cursor.RoundID]
	out := ReviewRoundView{RoundID: cursor.RoundID, Items: []ReviewRoundItem{}}
	if round == nil || !round.expires.After(time.Now()) {
		return out, repo.ErrNotFound
	}
	out.Available = round.available
	positions := make([]int, 0, len(round.ids))
	for i, id := range round.ids {
		if _, err := s.repos.ReviewCards.Get(ctx, id); err == repo.ErrNotFound {
			continue
		} else if err != nil {
			return out, err
		}
		if round.consumed[id] {
			out.Completed++
			continue
		}
		positions = append(positions, i+1)
	}
	out.Total = len(positions)
	start, end := 0, len(positions)
	if cursor.Backward {
		if cursor.Position > 0 {
			end, _ = slices.BinarySearch(positions, cursor.Position)
		}
		start = max(0, end-cursor.Limit)
	} else {
		start = sort.Search(len(positions), func(i int) bool { return positions[i] > cursor.Position })
		end = min(end, start+cursor.Limit)
	}
	out.Before, out.After = start > 0, end < len(positions)
	for _, position := range positions[start:end] {
		card, err := s.repos.ReviewCards.Get(ctx, round.ids[position-1])
		if err == repo.ErrNotFound {
			continue
		}
		if err != nil {
			return out, err
		}
		doc, err := s.repos.Documents.Get(ctx, card.DocID)
		if err == repo.ErrNotFound {
			continue
		}
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, ReviewRoundItem{reviewCardView(card), position, doc.Title})
	}
	return out, nil
}

// withRoundConsumption serializes fallback mutations. PostgreSQL consumes the
// card in the same transaction as the review using ConsumeReviewRoundCard.
func (s *ReviewService) withRoundConsumption(round, card uuid.UUID, apply func() error) error {
	if round == uuid.Nil || s.repos.Pages != nil {
		return apply()
	}
	s.rounds.Lock()
	defer s.rounds.Unlock()
	entry := s.rounds.rounds[round]
	if entry == nil || !entry.expires.After(time.Now()) || entry.consumed[card] || !slices.Contains(entry.ids, card) {
		return repo.ErrConflict
	}
	if err := apply(); err != nil {
		return err
	}
	entry.consumed[card] = true
	return nil
}
