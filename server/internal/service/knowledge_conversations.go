package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

const newConversationTitle = "新对话"

type ConversationCreate struct {
	Title          string      `json:"title"`
	SelectedDocIDs []uuid.UUID `json:"selected_doc_ids"`
}

type ConversationPatch struct {
	Title          *string      `json:"title"`
	SelectedDocIDs *[]uuid.UUID `json:"selected_doc_ids"`
}

type Conversation struct {
	ID             uuid.UUID   `json:"id"`
	Title          string      `json:"title"`
	SelectedDocIDs []uuid.UUID `json:"selected_doc_ids"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

type ConversationMessage struct {
	ID             uuid.UUID                `json:"id"`
	ConversationID uuid.UUID                `json:"conversation_id"`
	Role           model.MessageRole        `json:"role"`
	Content        string                   `json:"content"`
	Citations      []model.Citation         `json:"citations"`
	ReviewStatus   model.AnswerReviewStatus `json:"review_status"`
	ReviewResult   *ai.ReviewResult         `json:"review_result"`
	LatencyMS      int                      `json:"latency_ms"`
	IsSavedNote    bool                     `json:"is_saved_note"`
	Feedback       model.MessageFeedback    `json:"feedback"`
	CreatedAt      time.Time                `json:"created_at"`
}

type ConversationSnapshot struct {
	Title    string                `json:"title"`
	Messages []ConversationMessage `json:"messages"`
}

func conversationView(row model.KBConversation) Conversation {
	return Conversation{row.ID, row.Title, nonNilSlice(row.SelectedDocIDs), row.CreatedAt, row.UpdatedAt}
}

func messageView(row model.KBMessage) ConversationMessage {
	status := row.ReviewStatus
	if status == "" {
		status = model.AnswerReviewStatusNone
	}
	return ConversationMessage{
		ID: row.ID, ConversationID: row.ConversationID, Role: row.Role, Content: row.Content,
		Citations: nonNilSlice(row.Citations), ReviewStatus: status, ReviewResult: decodeReviewResult(row.ReviewResult),
		LatencyMS: row.LatencyMS, IsSavedNote: row.IsSavedNote, Feedback: row.Feedback, CreatedAt: row.CreatedAt,
	}
}

func decodeReviewResult(raw json.RawMessage) *ai.ReviewResult {
	var result ai.ReviewResult
	if err := json.Unmarshal(raw, &result); err != nil || result.Consistency == "" {
		return nil
	}
	result.Warnings = nonNilSlice(result.Warnings)
	return &result
}

func (s *KnowledgeService) ListConversations(ctx context.Context) ([]Conversation, error) {
	rows, err := s.repos.Conversations.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b model.KBConversation) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	out := make([]Conversation, 0, len(rows))
	for _, row := range rows {
		out = append(out, conversationView(row))
	}
	return out, nil
}

func (s *KnowledgeService) Conversation(ctx context.Context, id uuid.UUID) (Conversation, error) {
	row, err := s.repos.Conversations.Get(ctx, id)
	return conversationView(row), err
}

func (s *KnowledgeService) CreateConversation(ctx context.Context, input ConversationCreate) (Conversation, error) {
	var row model.KBConversation
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		selected, err := selectedDocuments(ctx, tx, input.SelectedDocIDs)
		if err != nil {
			return err
		}
		now := s.now()
		row = model.KBConversation{Title: conversationTitle(input.Title), SelectedDocIDs: selected, CreatedAt: now, UpdatedAt: now}
		return tx.Conversations.Create(ctx, &row)
	})
	return conversationView(row), err
}

func (s *KnowledgeService) EditConversation(ctx context.Context, id uuid.UUID, patch ConversationPatch) (Conversation, error) {
	if patch.Title == nil && patch.SelectedDocIDs == nil {
		return Conversation{}, fmt.Errorf("%w: conversation patch is empty", ErrInvalidInput)
	}
	var row model.KBConversation
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		var err error
		row, err = tx.Conversations.Get(ctx, id)
		if err != nil {
			return err
		}
		if patch.SelectedDocIDs != nil {
			row.SelectedDocIDs, err = selectedDocuments(ctx, tx, *patch.SelectedDocIDs)
			if err != nil {
				return err
			}
		}
		if patch.Title != nil {
			row.Title = conversationTitle(*patch.Title)
		}
		row.UpdatedAt = s.now()
		return tx.Conversations.Update(ctx, row)
	})
	return conversationView(row), err
}

func (s *KnowledgeService) DeleteConversation(ctx context.Context, id uuid.UUID) error {
	return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		if _, err := tx.Conversations.Get(ctx, id); err != nil {
			return err
		}
		messages, err := conversationMessages(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, message := range messages {
			if err := tx.Messages.Delete(ctx, message.ID); err != nil {
				return err
			}
		}
		return tx.Conversations.Delete(ctx, id)
	})
}

func (s *KnowledgeService) Messages(ctx context.Context, id uuid.UUID) ([]ConversationMessage, error) {
	if _, err := s.repos.Conversations.Get(ctx, id); err != nil {
		return nil, err
	}
	rows, err := conversationMessages(ctx, s.repos, id)
	if err != nil {
		return nil, err
	}
	out := make([]ConversationMessage, 0, len(rows))
	for _, row := range rows {
		out = append(out, messageView(row))
	}
	return out, nil
}

func conversationMessages(ctx context.Context, repos *repo.Repositories, id uuid.UUID) ([]model.KBMessage, error) {
	rows, err := repos.Messages.List(ctx)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(row model.KBMessage) bool { return row.ConversationID != id })
	slices.SortStableFunc(rows, func(a, b model.KBMessage) int {
		if order := a.CreatedAt.Compare(b.CreatedAt); order != 0 {
			return order
		}
		if a.Role == b.Role {
			return 0
		}
		if a.Role == model.MessageRoleUser {
			return -1
		}
		return 1
	})
	return rows, nil
}

func conversationTitle(title string) string {
	if title = strings.TrimSpace(title); title == "" {
		return newConversationTitle
	}
	return title
}

func selectedDocuments(ctx context.Context, repos *repo.Repositories, ids []uuid.UUID) ([]uuid.UUID, error) {
	selected := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return nil, fmt.Errorf("%w: invalid selected document ID", ErrInvalidInput)
		}
		if seen[id] {
			continue
		}
		if _, err := repos.Documents.Get(ctx, id); err != nil {
			return nil, err
		}
		seen[id] = true
		selected = append(selected, id)
	}
	return selected, nil
}

func (s *KnowledgeService) ShareConversation(ctx context.Context, id uuid.UUID) (string, error) {
	var token string
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		row, err := tx.Conversations.Get(ctx, id)
		if err != nil {
			return err
		}
		if row.ShareToken != nil && *row.ShareToken != "" {
			token = *row.ShareToken
			return nil
		}
		id, err := uuid.NewRandom()
		if err != nil {
			return err
		}
		token = id.String()
		row.ShareToken = &token
		return tx.Conversations.Update(ctx, row)
	})
	return token, err
}

func (s *KnowledgeService) SharedConversation(ctx context.Context, token string) (ConversationSnapshot, error) {
	if token == "" || len(token) > 64 {
		return ConversationSnapshot{}, repo.ErrNotFound
	}
	rows, err := s.repos.Conversations.List(ctx)
	if err != nil {
		return ConversationSnapshot{}, err
	}
	for _, row := range rows {
		if row.ShareToken != nil && *row.ShareToken == token {
			messages, err := s.Messages(ctx, row.ID)
			return ConversationSnapshot{Title: row.Title, Messages: messages}, err
		}
	}
	return ConversationSnapshot{}, repo.ErrNotFound
}

func (s *KnowledgeService) SaveNote(ctx context.Context, id uuid.UUID) (ConversationMessage, error) {
	return s.editAssistant(ctx, id, func(row *model.KBMessage) error {
		row.IsSavedNote = true
		return nil
	})
}

func (s *KnowledgeService) SetFeedback(ctx context.Context, id uuid.UUID, feedback model.MessageFeedback) (ConversationMessage, error) {
	if !feedback.Valid() {
		return ConversationMessage{}, fmt.Errorf("%w: invalid message feedback", ErrInvalidInput)
	}
	return s.editAssistant(ctx, id, func(row *model.KBMessage) error {
		row.Feedback = feedback
		return nil
	})
}

func (s *KnowledgeService) ReviewAction(ctx context.Context, id uuid.UUID, action string) (ConversationMessage, error) {
	var status model.AnswerReviewStatus
	switch action {
	case "approve":
		status = model.AnswerReviewStatusApproved
	case "needs_edit":
		status = model.AnswerReviewStatusNeedsEdit
	default:
		return ConversationMessage{}, fmt.Errorf("%w: invalid review action", ErrInvalidInput)
	}
	return s.editAssistant(ctx, id, func(row *model.KBMessage) error {
		switch row.ReviewStatus {
		case model.AnswerReviewStatusReady, model.AnswerReviewStatusApproved, model.AnswerReviewStatusNeedsEdit:
			if decodeReviewResult(row.ReviewResult) != nil {
				row.ReviewStatus = status
				return nil
			}
		}
		return fmt.Errorf("%w: answer review is not ready", ErrInvalidInput)
	})
}

func (s *KnowledgeService) editAssistant(ctx context.Context, id uuid.UUID, change func(*model.KBMessage) error) (ConversationMessage, error) {
	var row model.KBMessage
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		var err error
		row, err = tx.Messages.Get(ctx, id)
		if err != nil {
			return err
		}
		if row.Role != model.MessageRoleAssistant {
			return repo.ErrNotFound
		}
		if err := change(&row); err != nil {
			return err
		}
		return tx.Messages.Update(ctx, row)
	})
	return messageView(row), err
}
