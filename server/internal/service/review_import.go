package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type ReviewImports struct {
	Files           DocumentFiles
	Jobs            *JobDispatcher
	ParserAvailable bool
	Events          Broadcaster
}

type reviewImportTask struct {
	DocID uuid.UUID `json:"doc_id"`
}

func (s *ReviewService) EnableImports(imports ReviewImports) {
	s.imports = imports
}

var reviewCategories = []string{"frontend", "backend", "database", "ai_agent", "engineering", "other"}

func validateReviewCategories(input []string) ([]string, error) {
	categories := normalizeTags(input)
	for _, category := range categories {
		if !slices.Contains(reviewCategories, category) {
			return nil, fmt.Errorf("%w: 无效的复习资料标签", ErrInvalidInput)
		}
	}
	return categories, nil
}

func (s *ReviewService) SetCategories(ctx context.Context, id uuid.UUID, input []string) error {
	categories, err := validateReviewCategories(input)
	if err != nil {
		return err
	}
	err = s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		doc, err := tx.Documents.Get(ctx, id)
		if err != nil {
			return err
		}
		doc.Categories = categories
		return tx.Documents.Update(ctx, doc)
	})
	if err == nil && s.imports.Events != nil {
		_, _ = s.imports.Events.Broadcast(ws.ReviewSourceStatus, map[string]uuid.UUID{"doc_id": id})
	}
	return err
}

func (s *ReviewService) Upload(ctx context.Context, filename string, input io.Reader, categories []string) (ReviewSource, error) {
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(filename, "\\", "/")))
	reader := bufio.NewReader(input)
	var source model.SourceType
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		source = model.SourceTypeMarkdown
	case ".pdf":
		source = model.SourceTypePDF
		prefix, _ := reader.Peek(5)
		if !bytes.Equal(prefix, []byte("%PDF-")) {
			return ReviewSource{}, fmt.Errorf("%w: 文件不是有效的 PDF", ErrInvalidInput)
		}
		if !s.imports.ParserAvailable {
			return ReviewSource{}, &ai.ModelCallError{Message: "PDF 解析服务未配置"}
		}
	default:
		return ReviewSource{}, fmt.Errorf("%w: 请选择 PDF 或 Markdown 文件", ErrInvalidInput)
	}
	if s.imports.Jobs == nil || s.imports.Files == nil {
		return ReviewSource{}, &ai.ModelCallError{Message: "复习资料导入需要已配置的模型和后台任务服务"}
	}
	tags, err := validateReviewCategories(categories)
	if err != nil {
		return ReviewSource{}, err
	}
	id := uuid.New()
	file, size, err := s.imports.Files.Save(ctx, id, source, reader)
	if err != nil {
		return ReviewSource{}, err
	}
	now := s.now()
	doc := model.ReviewDocument{ID: id, Title: name, SourceType: source, FilePath: file, Categories: tags,
		FileSizeBytes: size, Status: model.DocStatusPending, CreatedAt: now, UpdatedAt: now}
	if err := s.repos.Documents.Create(ctx, &doc); err != nil {
		return ReviewSource{}, errors.Join(err, s.imports.Files.Remove(file))
	}
	if err := s.enqueueImport(ctx, id); err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		doc.Status, doc.ErrorMsg = model.DocStatusFailed, "无法提交生成任务，请重试"
		_ = s.repos.Documents.Update(cleanup, doc)
		return ReviewSource{}, err
	}
	return reviewSource(doc, 0, 0), nil
}

func (s *ReviewService) DeleteSource(ctx context.Context, id uuid.UUID) error {
	doc, err := s.repos.DeleteReviewDocument(ctx, id)
	if err != nil {
		return err
	}
	if doc.FilePath != "" && s.imports.Files != nil {
		if err := s.imports.Files.Remove(doc.FilePath); err != nil {
			log.Printf("review source %s: could not remove original file", id)
		}
	}
	if s.imports.Events != nil {
		_, _ = s.imports.Events.Broadcast(ws.ReviewSourceStatus, map[string]uuid.UUID{"doc_id": id})
	}
	return nil
}

func (s *ReviewService) RetryImport(ctx context.Context, id uuid.UUID) error {
	if s.imports.Jobs == nil {
		return ErrJobPublish
	}
	doc, err := s.repos.Documents.Get(ctx, id)
	if err != nil {
		return err
	}
	if doc.Status != model.DocStatusFailed {
		return fmt.Errorf("%w: 只能重试生成失败的资料", ErrInvalidInput)
	}
	return s.enqueueImport(ctx, id)
}

func (s *ReviewService) enqueueImport(ctx context.Context, id uuid.UUID) error {
	_, err := s.imports.Jobs.Enqueue(ctx, mq.ReviewImport, "review_import:"+id.String(), reviewImportTask{id})
	return err
}

type ReviewExcerpt struct {
	Content     string `json:"content"`
	HeadingPath string `json:"heading_path"`
	PageNo      *int   `json:"page_no"`
}

func (s *ReviewService) Excerpt(ctx context.Context, id uuid.UUID) (ReviewExcerpt, error) {
	chunk, err := s.repos.Chunks.Get(ctx, id)
	return ReviewExcerpt{chunk.Content, chunk.HeadingPath, chunk.PageNo}, err
}

func (w Workers) importReviewDocument(ctx context.Context, envelope mq.Envelope) error {
	task, err := taskPayload[reviewImportTask](envelope)
	if err != nil {
		return err
	}
	if w.AI == nil || w.Documents == nil {
		return errors.New("review worker unavailable")
	}

	doc, err := w.updateReviewDocumentStatus(ctx, task.DocID, model.DocStatusParsing, "")
	if err != nil || doc.Status == model.DocStatusReady {
		return retryUnlessMissing(err)
	}

	markdown, err := w.Documents.LoadDocument(ctx, doc)
	if err != nil {
		return mq.Retryable(fmt.Errorf("读取资料失败: %w", err))
	}
	passages := ai.SplitMarkdown(markdown)
	if len(passages) == 0 {
		return errors.New("资料中没有可提取的文本")
	}

	chunks := make([]model.ReviewChunk, 0, len(passages))
	for i, passage := range passages {
		chunks = append(chunks, model.ReviewChunk{ID: uuid.New(), DocID: doc.ID, ChunkIndex: i,
			HeadingPath: passage.HeadingPath, PageNo: passage.PageNo, Content: passage.Content})
	}

	cards := make([]model.ReviewCard, 0)
	seen := make(map[string]bool)
	const batchSize = 8
	for start := 0; start < len(chunks); start += batchSize {
		batch := chunks[start:min(start+batchSize, len(chunks))]
		input := make([]ai.StudySource, 0, len(batch))
		for i, chunk := range batch {
			input = append(input, ai.StudySource{SourceIndex: i, HeadingPath: chunk.HeadingPath, Content: chunk.Content})
		}
		result, err := w.AI.ExtractCards(ctx, input)
		if err != nil {
			return mq.Retryable(err)
		}
		for _, point := range result.Cards {
			if point.SourceIndex < 0 || point.SourceIndex >= len(batch) {
				return mq.Retryable(errors.New("模型返回了无效的原文位置"))
			}
			chunk := batch[point.SourceIndex]
			question, answer := strings.TrimSpace(point.Question), strings.TrimSpace(point.Answer)
			key := chunk.HeadingPath + "\x00" + strings.ToLower(question)
			if question == "" || answer == "" || seen[key] {
				continue
			}
			seen[key] = true
			now := w.Now()
			cards = append(cards, model.ReviewCard{DocID: doc.ID, ChunkID: &chunk.ID, HeadingPath: chunk.HeadingPath,
				Question: question, Answer: answer, Hint: point.Hint, Difficulty: point.Difficulty, Tags: nonNilSlice(point.Tags),
				MasteryState: model.MasteryStateNew, EaseFactor: 2.5, NextReviewAt: now, CreatedAt: now, UpdatedAt: now})
		}
	}
	if len(cards) == 0 {
		return errors.New("未能从资料中提取出可复习的知识点")
	}
	err = w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		current, err := tx.Documents.Get(ctx, doc.ID)
		if err != nil || current.Status == model.DocStatusReady {
			return err
		}
		for _, chunk := range chunks {
			if err := tx.Chunks.Create(ctx, &chunk); err != nil {
				return err
			}
		}
		for _, card := range cards {
			if err := tx.ReviewCards.Create(ctx, &card); err != nil {
				return err
			}
		}
		current.Status, current.UpdatedAt = model.DocStatusReady, w.Now()
		return tx.Documents.Update(ctx, current)
	})
	if err != nil {
		return retryUnlessMissing(err)
	}
	w.broadcastReviewSource(doc)
	return nil
}

func (w Workers) failReviewDocument(ctx context.Context, envelope mq.Envelope, cause error) error {
	task, err := taskPayload[reviewImportTask](envelope)
	if err != nil {
		return err
	}
	var failure *ai.ModelCallError
	message := "生成知识点失败，请检查资料或模型配置后重试"
	if errors.As(cause, &failure) {
		message = failure.Message
	}
	_, err = w.updateReviewDocumentStatus(ctx, task.DocID, model.DocStatusFailed, message)
	return retryUnlessMissing(err)
}

func (w Workers) updateReviewDocumentStatus(ctx context.Context, id uuid.UUID, status model.DocStatus, message string) (model.ReviewDocument, error) {
	var doc model.ReviewDocument
	err := w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		var err error
		doc, err = tx.Documents.Get(ctx, id)
		if err != nil || doc.Status == model.DocStatusReady {
			return err
		}
		doc.Status, doc.ErrorMsg, doc.UpdatedAt = status, message, w.Now()
		return tx.Documents.Update(ctx, doc)
	})
	if err == nil && doc.Status == status {
		w.broadcastReviewSource(doc)
	}
	return doc, err
}

func (w Workers) broadcastReviewSource(doc model.ReviewDocument) {
	w.broadcast(ws.ReviewSourceStatus, map[string]uuid.UUID{"doc_id": doc.ID})
}

func (s *ReviewService) OpenOriginal(ctx context.Context, id uuid.UUID) (model.ReviewDocument, *os.File, error) {
	doc, err := s.repos.Documents.Get(ctx, id)
	if err != nil {
		return doc, nil, err
	}
	if s.imports.Files == nil {
		return doc, nil, repo.ErrNotFound
	}
	file, err := s.imports.Files.Open(doc.FilePath)
	if errors.Is(err, os.ErrNotExist) {
		err = repo.ErrNotFound
	}
	return doc, file, err
}
