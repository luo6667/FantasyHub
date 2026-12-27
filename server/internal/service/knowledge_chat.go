package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

type KBChatInput struct {
	ConversationID uuid.UUID    `json:"conversation_id"`
	Question       string       `json:"question"`
	SelectedDocIDs *[]uuid.UUID `json:"selected_doc_ids"`
}

func (s *KnowledgeService) PrepareChat(ctx context.Context, input KBChatInput) (ai.RAGRequest, error) {
	question := strings.TrimSpace(input.Question)
	if input.ConversationID == uuid.Nil || question == "" {
		return ai.RAGRequest{}, fmt.Errorf("%w: conversation_id and question are required", ErrInvalidInput)
	}
	conversation, err := s.repos.Conversations.Get(ctx, input.ConversationID)
	if err != nil {
		return ai.RAGRequest{}, err
	}
	selected := nonNilSlice(conversation.SelectedDocIDs)
	if input.SelectedDocIDs != nil {
		selected, err = selectedDocuments(ctx, s.repos, *input.SelectedDocIDs)
		if err != nil {
			return ai.RAGRequest{}, err
		}
	}
	history, err := conversationMessages(ctx, s.repos, conversation.ID)
	if err != nil {
		return ai.RAGRequest{}, err
	}
	return ai.RAGRequest{ConversationID: conversation.ID, Question: question, SelectedDocIDs: selected, History: history}, nil
}

// SaveTurn commits the two messages, conversation changes, and a queued
// review intent together. Publication is triggered after the SSE done frame.
func (s *KnowledgeService) SaveTurn(ctx context.Context, turn ai.AnswerTurn) error {
	task := turn.Review
	if task.ConversationID == uuid.Nil || task.ConversationID != turn.User.ConversationID ||
		task.ConversationID != turn.Assistant.ConversationID || task.MessageID == uuid.Nil ||
		task.MessageID != turn.Assistant.ID || task.QuestionMessageID == uuid.Nil || task.QuestionMessageID != turn.User.ID ||
		turn.User.Role != model.MessageRoleUser || turn.Assistant.Role != model.MessageRoleAssistant {
		return fmt.Errorf("%w: inconsistent answer turn", ErrInvalidInput)
	}
	payload, err := json.Marshal(task)
	if err != nil {
		return err
	}
	for _, message := range []*model.KBMessage{&turn.User, &turn.Assistant} {
		message.Citations = nonNilSlice(message.Citations)
		if len(message.ReviewResult) == 0 {
			message.ReviewResult = json.RawMessage("{}")
		}
	}
	return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		conv, err := tx.Conversations.Get(ctx, task.ConversationID)
		if err != nil {
			return err
		}
		if err := tx.Messages.Create(ctx, &turn.User); err != nil {
			return err
		}
		if err := tx.Messages.Create(ctx, &turn.Assistant); err != nil {
			return err
		}
		conv.SelectedDocIDs = make([]uuid.UUID, 0, len(turn.SelectedDocIDs))
		for _, id := range turn.SelectedDocIDs {
			// A document can be deleted while the answer is streaming.
			if _, err := tx.Documents.Get(ctx, id); err != nil {
				if errors.Is(err, repo.ErrNotFound) {
					continue
				}
				return err
			}
			conv.SelectedDocIDs = append(conv.SelectedDocIDs, id)
		}
		if conv.Title == newConversationTitle {
			question := []rune(turn.User.Content)
			conv.Title = string(question[:min(24, len(question))])
		}
		conv.UpdatedAt = latestTime(conv.UpdatedAt, turn.Assistant.CreatedAt)
		if err := tx.Conversations.Update(ctx, conv); err != nil {
			return err
		}
		run := model.JobRun{
			ID: task.MessageID, JobType: string(mq.KBReviewAnswer), DedupeKey: "kb_review:" + task.MessageID.String(),
			Status: model.JobStatusQueued, Payload: payload, CreatedAt: turn.Assistant.CreatedAt,
		}
		return tx.JobRuns.Create(ctx, &run)
	})
}

func (s *KnowledgeService) EnqueueReview(ctx context.Context, task ai.ReviewTask) error {
	return s.jobs.DispatchRecorded(ctx, task.MessageID)
}

var (
	_ ai.AnswerStore = (*KnowledgeService)(nil)
	_ ai.ReviewQueue = (*KnowledgeService)(nil)
	_ ai.ReviewStore = (*KnowledgeService)(nil)
)

func (s *KnowledgeService) LoadForReview(ctx context.Context, task ai.ReviewTask) (ai.StoredReview, error) {
	answer, err := s.repos.Messages.Get(ctx, task.MessageID)
	if errors.Is(err, repo.ErrNotFound) {
		return ai.StoredReview{Status: model.AnswerReviewStatusNone}, nil
	}
	if err != nil {
		return ai.StoredReview{}, err
	}
	if answer.ConversationID != task.ConversationID || answer.Role != model.MessageRoleAssistant {
		return ai.StoredReview{Status: model.AnswerReviewStatusNone}, nil
	}
	out := ai.StoredReview{Status: answer.ReviewStatus, Result: decodeReviewResult(answer.ReviewResult)}
	if answer.ReviewStatus != model.AnswerReviewStatusPending {
		return out, nil
	}
	question, err := s.repos.Messages.Get(ctx, task.QuestionMessageID)
	if err != nil {
		return ai.StoredReview{}, err
	}
	if question.ConversationID != task.ConversationID || question.Role != model.MessageRoleUser {
		return ai.StoredReview{}, fmt.Errorf("%w: invalid review question", ErrInvalidInput)
	}
	out.Input = ai.ReviewInput{Question: question.Content, Answer: answer.Content, Sources: []ai.ReviewSource{}}
	for _, citation := range answer.Citations {
		raw := citation.Snippet
		chunk, err := s.repos.Chunks.Get(ctx, citation.ChunkID)
		if err == nil && chunk.DocID == citation.DocID {
			raw = chunk.Content
		} else if err != nil && !errors.Is(err, repo.ErrNotFound) {
			return ai.StoredReview{}, err
		}
		out.Input.Sources = append(out.Input.Sources, ai.ReviewSource{Citation: citation, Content: raw})
	}
	return out, nil
}

func (s *KnowledgeService) SaveReadyReview(ctx context.Context, task ai.ReviewTask, result ai.ReviewResult) (bool, error) {
	encoded, err := json.Marshal(result)
	if err != nil {
		return false, err
	}
	return s.updatePendingReview(ctx, task, model.AnswerReviewStatusReady, encoded)
}

func (s *KnowledgeService) FailPendingReview(ctx context.Context, task ai.ReviewTask, _ string) error {
	_, err := s.updatePendingReview(ctx, task, model.AnswerReviewStatusFailed, json.RawMessage("{}"))
	return err
}

func (s *KnowledgeService) updatePendingReview(ctx context.Context, task ai.ReviewTask, status model.AnswerReviewStatus, result json.RawMessage) (bool, error) {
	changed := false
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		row, err := tx.Messages.Get(ctx, task.MessageID)
		if errors.Is(err, repo.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.ConversationID != task.ConversationID || row.Role != model.MessageRoleAssistant || row.ReviewStatus != model.AnswerReviewStatusPending {
			return nil
		}
		row.ReviewStatus, row.ReviewResult = status, result
		changed = true
		return tx.Messages.Update(ctx, row)
	})
	return changed && err == nil, err
}
