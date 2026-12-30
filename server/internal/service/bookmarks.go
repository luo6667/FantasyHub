package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

var ErrInvalidInput = errors.New("invalid input")

type BookmarkService struct {
	repos *repo.Repositories
	mu    sync.Mutex
	rows  repo.Repository[model.Bookmark]
	jobs  *JobDispatcher
	now   func() time.Time
}

func NewBookmarkService(repos *repo.Repositories, jobs *JobDispatcher, now func() time.Time) *BookmarkService {
	return &BookmarkService{repos: repos, rows: repos.Bookmarks, jobs: jobs, now: now}
}

type BookmarkCreate struct {
	URL          string                `json:"url"`
	Title        string                `json:"title"`
	Purpose      *model.Purpose        `json:"purpose"`
	Source       *model.BookmarkSource `json:"source"`
	SelectedText string                `json:"selected_text"`
	Tags         []string              `json:"tags"`
}

type BookmarkPatch struct {
	Title   *string        `json:"title"`
	Purpose *model.Purpose `json:"purpose"`
	Tags    *[]string      `json:"tags"`
}

type BookmarkQuery struct {
	Purpose       model.Purpose
	Search        string
	LimitPerGroup int
}

type BookmarkBadge struct {
	Lang  string `json:"lang,omitempty"`
	Stars string `json:"stars,omitempty"`
}

type BookmarkView struct {
	ID                 uuid.UUID      `json:"id"`
	URL                string         `json:"url"`
	Title              string         `json:"title"`
	Domain             string         `json:"domain"`
	Purpose            model.Purpose  `json:"purpose"`
	AISuggestedPurpose *model.Purpose `json:"ai_suggested_purpose"`

	ScrapeStatus model.ScrapeStatus   `json:"scrape_status"`
	EnrichStatus model.EnrichStatus   `json:"enrich_status"`
	Tags         []string             `json:"tags"`
	Badges       []BookmarkBadge      `json:"badges"`
	Source       model.BookmarkSource `json:"source"`
	ErrorMsg     string               `json:"error_msg"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
}

type BookmarkStats struct {
	GroupCount int `json:"group_count"`
	Total      int `json:"total"`
	WeekNew    int `json:"week_new"`
}

type BookmarkGroup struct {
	BookmarkCategoryView
	Count int `json:"count"`

	Items []BookmarkView `json:"items"`
}

type BookmarkGroups struct {
	Stats  BookmarkStats   `json:"stats"`
	Groups []BookmarkGroup `json:"groups"`
}

type BookmarkEnrichTask struct {
	BookmarkID   uuid.UUID `json:"bookmark_id"`
	SelectedText string    `json:"selected_text,omitempty"`
}

func (s *BookmarkService) List(ctx context.Context, query BookmarkQuery) ([]BookmarkView, error) {
	if query.LimitPerGroup < 0 {
		return nil, fmt.Errorf("%w: invalid bookmark filter", ErrInvalidInput)
	}
	if query.Purpose != "" {
		if _, err := findBookmarkCategory(ctx, s.repos, query.Purpose); err != nil {
			return nil, err
		}
	}
	if s.repos.Pages != nil && query.LimitPerGroup > 0 {
		rows, err := s.repos.Pages.BookmarkPreviews(ctx, query.Purpose, query.Search, query.LimitPerGroup)
		out := make([]BookmarkView, 0, len(rows))
		for _, row := range rows {
			out = append(out, bookmarkView(row))
		}
		return out, err
	}
	rows, err := s.rows.List(ctx)
	if err != nil {
		return nil, err
	}
	sortBookmarks(rows)
	results := make([]BookmarkView, 0)
	counts := make(map[model.Purpose]int)
	search := strings.TrimSpace(query.Search)
	for _, row := range rows {
		if query.Purpose != "" && row.Purpose != query.Purpose {
			continue
		}
		if !matchesQuery(search, append([]string{bookmarkTitle(row.Title, row.Domain), row.URL}, row.Tags...)...) {
			continue
		}
		if query.LimitPerGroup > 0 && counts[row.Purpose] >= query.LimitPerGroup {
			continue
		}
		counts[row.Purpose]++
		results = append(results, bookmarkView(row))
	}
	return results, nil
}

func (s *BookmarkService) Groups(ctx context.Context) (BookmarkGroups, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	categories, err := bookmarkCategories(ctx, s.repos)
	if err != nil {
		return BookmarkGroups{}, err
	}
	out := BookmarkGroups{
		Stats:  BookmarkStats{GroupCount: len(categories)},
		Groups: make([]BookmarkGroup, 0, len(categories)),
	}
	index := make(map[model.Purpose]int, len(categories))
	for i, category := range categories {
		index[category.Purpose] = i
		out.Groups = append(out.Groups, BookmarkGroup{BookmarkCategoryView: bookmarkCategoryView(category), Items: []BookmarkView{}})
	}
	cutoff := s.now().Add(-7 * 24 * time.Hour)
	if s.repos.Pages != nil {
		counts, err := s.repos.Pages.BookmarkCounts(ctx, cutoff)
		if err != nil {
			return BookmarkGroups{}, err
		}
		for _, count := range counts {
			out.Stats.Total += count.Total
			out.Stats.WeekNew += count.WeekNew
			if i, ok := index[count.Purpose]; ok {
				out.Groups[i].Count = count.Total
			}
		}
		rows, err := s.repos.Pages.BookmarkPreviews(ctx, "", "", 3)
		if err != nil {
			return BookmarkGroups{}, err
		}
		for _, row := range rows {
			if i, ok := index[row.Purpose]; ok {
				out.Groups[i].Items = append(out.Groups[i].Items, bookmarkView(row))
			}
		}
		return out, nil
	}
	rows, err := s.rows.List(ctx)
	if err != nil {
		return BookmarkGroups{}, err
	}
	sortBookmarks(rows)
	out.Stats.Total = len(rows)
	for _, row := range rows {
		if !row.CreatedAt.Before(cutoff) {
			out.Stats.WeekNew++
		}
		i, exists := index[row.Purpose]
		if !exists {
			continue
		}
		group := &out.Groups[i]
		group.Count++
		if len(group.Items) < 3 {
			group.Items = append(group.Items, bookmarkView(row))
		}
	}
	return out, nil
}

func (s *BookmarkService) Create(ctx context.Context, input BookmarkCreate) (BookmarkView, error) {
	return s.create(ctx, input, input.Tags)
}

func (s *BookmarkService) CreateRecommendation(ctx context.Context, title, address string, purpose *model.Purpose, tags []string) (BookmarkView, error) {
	source := model.BookmarkSourceReport
	return s.create(ctx, BookmarkCreate{URL: address, Title: title, Purpose: purpose, Source: &source}, tags)
}

func (s *BookmarkService) create(ctx context.Context, input BookmarkCreate, tags []string) (BookmarkView, error) {
	address, domain, err := canonicalBookmarkURL(input.URL)
	if err != nil {
		return BookmarkView{}, err
	}
	if input.Purpose == nil {
		return BookmarkView{}, fmt.Errorf("%w: select a bookmark category", ErrInvalidInput)
	}
	purpose := *input.Purpose
	source := model.BookmarkSourceWeb
	if input.Source != nil {
		source = *input.Source
	}
	if !source.Valid() {
		return BookmarkView{}, fmt.Errorf("%w: invalid bookmark purpose or source", ErrInvalidInput)
	}

	hash := bookmarkURLHash(*address)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := findBookmarkCategory(ctx, s.repos, purpose); err != nil {
		return BookmarkView{}, err
	}
	existing, found, err := s.findURL(ctx, hash)
	if err != nil {
		return BookmarkView{}, err
	}
	if found {
		return s.retryBookmark(ctx, existing)
	}

	now := s.now()
	row := model.Bookmark{
		URL: address.String(), URLHash: hash, Domain: domain, Title: strings.TrimSpace(input.Title),
		Purpose: purpose, Source: source, ContentSnapshot: strings.TrimSpace(input.SelectedText),
		ScrapeStatus: model.ScrapeStatusPending, EnrichStatus: model.EnrichStatusPending,
		Tags: normalizeTags(tags), Badges: json.RawMessage("[]"), CreatedAt: now, UpdatedAt: now,
	}
	err = s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		if err := tx.Bookmarks.Create(ctx, &row); err != nil {
			return err
		}
		return tx.EnsureBookmarkTags(ctx, row.Tags)
	})
	if err != nil {
		if errors.Is(err, repo.ErrConflict) {
			existing, found, lookupErr := s.findURL(ctx, hash)
			if lookupErr != nil {
				return BookmarkView{}, lookupErr
			}
			if found {
				return s.retryBookmark(ctx, existing)
			}
		}
		return BookmarkView{}, err
	}
	return bookmarkView(row), s.enqueueEnrichment(ctx, row)
}

func (s *BookmarkService) findURL(ctx context.Context, hash string) (model.Bookmark, bool, error) {
	rows, err := s.rows.List(ctx)
	if err != nil {
		return model.Bookmark{}, false, err
	}
	for _, row := range rows {
		if row.URLHash == hash {
			return row, true, nil
		}
		if row.URLHash == "" {
			address, _, err := canonicalBookmarkURL(row.URL)
			if err == nil && bookmarkURLHash(*address) == hash {
				return row, true, nil
			}
		}
	}
	return model.Bookmark{}, false, nil
}

func (s *BookmarkService) Edit(ctx context.Context, id uuid.UUID, patch BookmarkPatch) (BookmarkView, error) {
	if patch.Title == nil && patch.Purpose == nil && patch.Tags == nil {
		return BookmarkView{}, fmt.Errorf("%w: bookmark patch is empty", ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var row model.Bookmark
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		if patch.Purpose != nil {
			if _, err := findBookmarkCategory(ctx, tx, *patch.Purpose); err != nil {
				return err
			}
		}
		var err error
		row, err = tx.Bookmarks.Get(ctx, id)
		if err != nil {
			return err
		}
		if patch.Title != nil {
			row.Title = bookmarkTitle(*patch.Title, row.Domain)
		}
		if patch.Purpose != nil {
			row.Purpose = *patch.Purpose
		}
		if patch.Tags != nil {
			row.Tags = normalizeTags(*patch.Tags)
			if err := tx.EnsureBookmarkTags(ctx, row.Tags); err != nil {
				return err
			}
		}
		row.UpdatedAt = s.now()
		return tx.Bookmarks.Update(ctx, row)
	})
	if err != nil {
		return BookmarkView{}, err
	}
	return bookmarkView(row), nil
}

func (s *BookmarkService) Delete(ctx context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rows.Delete(ctx, id)
}

func bookmarkDedupeKey(id uuid.UUID) string { return "bookmark:" + id.String() }

func (s *BookmarkService) enqueueEnrichment(ctx context.Context, row model.Bookmark) error {
	payload := BookmarkEnrichTask{BookmarkID: row.ID, SelectedText: row.ContentSnapshot}
	_, err := s.jobs.Enqueue(ctx, mq.BookmarkEnrich, bookmarkDedupeKey(row.ID), payload)
	if err == nil {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(err, s.repos.Transact(cleanup, func(tx *repo.Repositories) error {
		current, e := tx.Bookmarks.Get(cleanup, row.ID)
		if e != nil || current.EnrichStatus != model.EnrichStatusPending {
			return e
		}
		current.EnrichStatus, current.ErrorMsg = model.EnrichStatusFailed, publishErrorText
		return tx.Bookmarks.Update(cleanup, current)
	}))
}

func sortBookmarks(rows []model.Bookmark) {
	slices.SortStableFunc(rows, func(a, b model.Bookmark) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
}

func canonicalBookmarkURL(raw string) (*url.URL, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, "", fmt.Errorf("%w: expected an HTTP(S) bookmark URL", ErrInvalidInput)
	}
	hostname := parsed.Hostname()
	domain, zone, _ := strings.Cut(hostname, "%")
	domain = strings.TrimSuffix(strings.ToLower(domain), ".")
	if domain == "" {
		return nil, "", fmt.Errorf("%w: invalid bookmark host", ErrInvalidInput)
	}
	if zone != "" {
		domain += "%" + zone
	}
	port := parsed.Port()
	if port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return nil, "", fmt.Errorf("%w: invalid bookmark port", ErrInvalidInput)
		}
		port = strconv.FormatUint(number, 10)
	}
	if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
		port = ""
	}
	switch {
	case port != "":
		parsed.Host = net.JoinHostPort(domain, port)
	case strings.Contains(domain, ":"):
		parsed.Host = "[" + domain + "]"
	default:
		parsed.Host = domain
	}
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	parsed.ForceQuery = false
	return parsed, domain, nil
}

func bookmarkURLHash(address url.URL) string {
	address.Fragment, address.RawFragment = "", ""
	return fmt.Sprintf("%x", sha256.Sum256([]byte(address.String())))
}

func bookmarkTitle(title, domain string) string {
	if title = strings.TrimSpace(title); title == "" {
		return domain
	}
	return title
}

func bookmarkView(row model.Bookmark) BookmarkView {
	badges := []BookmarkBadge{}
	if err := json.Unmarshal(row.Badges, &badges); err != nil {
		// Older rows can contain a single metadata object.
		badges = []BookmarkBadge{}
		var badge BookmarkBadge
		if json.Unmarshal(row.Badges, &badge) == nil && (badge.Lang != "" || badge.Stars != "") {
			badges = []BookmarkBadge{badge}
		}
	}
	return BookmarkView{
		ID: row.ID, URL: row.URL, Title: bookmarkTitle(row.Title, row.Domain), Domain: row.Domain, Purpose: row.Purpose,
		AISuggestedPurpose: row.AISuggestedPurpose, ScrapeStatus: row.ScrapeStatus,
		EnrichStatus: row.EnrichStatus, Tags: nonNilSlice(row.Tags), Badges: nonNilSlice(badges), Source: row.Source,
		ErrorMsg: row.ErrorMsg, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func nonNilSlice[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func matchesQuery(query string, fields ...string) bool {
	terms := strings.Fields(strings.ToLower(query))
	for _, term := range terms {
		if !slices.ContainsFunc(fields, func(field string) bool {
			return strings.Contains(strings.ToLower(field), term)
		}) {
			return false
		}
	}
	return true
}

func (s *BookmarkService) retryBookmark(ctx context.Context, row model.Bookmark) (BookmarkView, error) {
	if row.EnrichStatus == model.EnrichStatusFailed && row.ErrorMsg == publishErrorText {
		row.EnrichStatus, row.ErrorMsg = model.EnrichStatusPending, ""
		if err := s.rows.Update(ctx, row); err != nil {
			return BookmarkView{}, err
		}
	}
	if row.EnrichStatus == model.EnrichStatusPending {
		return bookmarkView(row), s.enqueueEnrichment(ctx, row)
	}
	return bookmarkView(row), nil
}
