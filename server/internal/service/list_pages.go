package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

func (s *BookmarkService) BookmarkPage(ctx context.Context, query BookmarkQuery, page repo.PageRequest) (repo.Page[BookmarkView], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[BookmarkView]{}, false, nil
	}
	if query.Purpose != "" {
		if _, err := findBookmarkCategory(ctx, s.repos, query.Purpose); err != nil {
			return repo.Page[BookmarkView]{}, true, err
		}
	}
	rows, err := s.repos.Pages.BookmarkPage(ctx, query.Purpose, query.LimitPerGroup, page)
	return repo.MapPage(rows, bookmarkView), true, err
}

func (s *BookmarkService) TagPage(ctx context.Context, page repo.PageRequest) (repo.Page[repo.BookmarkTagCount], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[repo.BookmarkTagCount]{}, false, nil
	}
	rows, err := s.repos.Pages.BookmarkTagPage(ctx, page)
	return rows, true, err
}

func (s *ReportService) Page(ctx context.Context, page repo.PageRequest) (repo.Page[ReportIssue], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[ReportIssue]{}, false, nil
	}
	rows, err := s.repos.Pages.ReportPage(ctx, page)
	return repo.MapPage(rows, reportIssue), true, err
}

type RankedTrend struct {
	Item TrendingRepo `json:"item"`
	Rank int          `json:"rank"`
}

func (s *ReportService) TrendPage(ctx context.Context, issue, language string, page repo.PageRequest) (repo.Page[RankedTrend], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[RankedTrend]{}, false, nil
	}
	rows, err := s.reportItems(ctx, issue, language, true, page)
	result := repo.MapPage(rows, func(row repo.ReportItem) RankedTrend { return RankedTrend{Rank: row.Rank} })
	if err != nil {
		return result, true, err
	}
	for i, row := range rows.Items {
		item := &result.Items[i].Item
		if err := json.Unmarshal(row.Item, item); err != nil {
			return result, true, err
		}
		item.Tags, item.Sparkline = nonNilSlice(item.Tags), nonNilSlice(item.Sparkline)
	}
	return result, true, nil
}

func (s *ReportService) RecommendationPage(ctx context.Context, issue string, page repo.PageRequest) (repo.Page[ReportRecommendation], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[ReportRecommendation]{}, false, nil
	}
	rows, err := s.reportItems(ctx, issue, "", false, page)
	result := repo.MapPage(rows, func(repo.ReportItem) ReportRecommendation { return ReportRecommendation{} })
	if err != nil {
		return result, true, err
	}
	for i, row := range rows.Items {
		if err := json.Unmarshal(row.Item, &result.Items[i]); err != nil {
			return result, true, err
		}
	}
	return result, true, s.setRecommendationBookmarks(ctx, result.Items)
}

func (s *ReportService) reportItems(ctx context.Context, issue, language string, trending bool, page repo.PageRequest) (repo.Page[repo.ReportItem], error) {
	if _, _, err := issuePeriod(issue, s.now().Location()); err != nil {
		return repo.Page[repo.ReportItem]{}, err
	}
	return s.repos.Pages.ReportItems(ctx, issue, language, trending, page)
}

func reviewSourceRow(row repo.ReviewSourceRow) ReviewSource {
	source := reviewSource(row.ReviewDocument, row.CardCount, row.DueCount)
	source.LearningCount, source.MasteredCount = row.LearningCount, row.MasteredCount
	return source
}

func (s *ReviewService) SourcePage(ctx context.Context, filter string, categories []string, page repo.PageRequest) (repo.Page[ReviewSource], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[ReviewSource]{}, false, nil
	}
	if !validReviewFilter(filter) {
		return repo.Page[ReviewSource]{}, true, fmt.Errorf("%w: invalid review filter", ErrInvalidInput)
	}
	rows, err := s.repos.Pages.ReviewSources(ctx, repo.ReviewSelection{Filter: filter, Categories: categories, Search: page.Search, Now: s.now()}, page)
	return repo.MapPage(rows, reviewSourceRow), true, err
}

func (s *ReviewService) Source(ctx context.Context, id uuid.UUID) (ReviewSource, error) {
	if s.repos.Pages != nil {
		row, err := s.repos.Pages.ReviewSource(ctx, id, s.now())
		return reviewSourceRow(row), err
	}
	sources, err := s.Sources(ctx)
	if err != nil {
		return ReviewSource{}, err
	}
	if index := slices.IndexFunc(sources, func(source ReviewSource) bool { return source.DocID == id }); index >= 0 {
		return sources[index], nil
	}
	return ReviewSource{}, repo.ErrNotFound
}

func (s *ReviewService) PointPage(ctx context.Context, id uuid.UUID, page repo.PageRequest) (repo.Page[ReviewCardView], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[ReviewCardView]{}, false, nil
	}
	if _, err := s.repos.Documents.Get(ctx, id); err != nil {
		return repo.Page[ReviewCardView]{}, true, err
	}
	rows, err := s.repos.Pages.ReviewPoints(ctx, id, page)
	return repo.MapPage(rows, reviewCardView), true, err
}

func validReviewFilter(filter string) bool {
	switch filter {
	case "", "all", "due", "learning", "mastered":
		return true
	default:
		return false
	}
}

func (s *ReviewService) QueuePage(ctx context.Context, id uuid.UUID, filter string, page repo.PageRequest) (repo.Page[ReviewCardView], bool, error) {
	if s.repos.Pages == nil {
		return repo.Page[ReviewCardView]{}, false, nil
	}
	if !validReviewFilter(filter) {
		return repo.Page[ReviewCardView]{}, true, fmt.Errorf("%w: invalid review filter", ErrInvalidInput)
	}
	rows, err := s.repos.Pages.ReviewQueuePage(ctx, repo.ReviewSelection{DocID: id, Filter: filter, Search: page.Search, Now: s.now()}, page)
	return repo.MapPage(rows, reviewCardView), true, err
}
