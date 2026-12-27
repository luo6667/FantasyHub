package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type ObservedPR struct {
	Row        model.GitHubPR
	Activities []PRActivity
}

type PRMonitor interface {
	PullRequests(context.Context, string, time.Time, map[string]model.GitHubPR) ([]ObservedPR, error)
}

func prKey(row model.GitHubPR) string {
	return fmt.Sprintf("%s#%d", strings.ToLower(row.RepoFullName), row.PRNumber)
}

func (w Workers) syncPRs(ctx context.Context, _ mq.Envelope) error {
	owner := strings.TrimSpace(w.PROwner)
	if owner == "" {
		return nil
	}
	if w.PRs == nil {
		return fmt.Errorf("PR sync requires a GitHub client")
	}
	now := w.Now()
	rows, err := w.Repos.PullRequests.List(ctx)
	if err != nil {
		return mq.Retryable(err)
	}
	previous := make(map[string]model.GitHubPR, len(rows))
	for _, row := range rows {
		previous[prKey(row)] = row
	}
	observed, err := w.PRs.PullRequests(ctx, owner, now, previous)
	if err != nil {
		return mq.Retryable(err)
	}
	for _, item := range observed {
		old := previous[prKey(item.Row)]
		if err := w.persistPR(ctx, now, owner, old.ID, item); err != nil {
			return mq.Retryable(err)
		}
	}
	return nil
}

func (w Workers) persistPR(ctx context.Context, now time.Time, owner string, id uuid.UUID, item ObservedPR) error {
	row := item.Row
	var feedback PRFeedback
	var fresh bool
	err := w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		checkpoint := now.AddDate(0, 0, -7)
		if id != uuid.Nil {
			current, err := tx.PullRequests.Get(ctx, id)
			if err != nil {
				return err
			}
			row.ID, row.HasNewFeedback = current.ID, current.HasNewFeedback
			row.LastFeedbackAt, row.LastFeedbackBy = current.LastFeedbackAt, current.LastFeedbackBy
			row.LastFeedbackSummary = current.LastFeedbackSummary
			if !current.SyncedAt.IsZero() {
				checkpoint = current.SyncedAt
			}
			if current.LastFeedbackAt != nil && current.LastFeedbackAt.After(checkpoint) {
				checkpoint = *current.LastFeedbackAt
			}
			for i, activity := range item.Activities {
				if activity.Kind == PRActivityCI {
					item.Activities[i].PreviousCIStatus = current.CIStatus
				}
			}
		}
		feedback, fresh = LatestPRFeedback(owner, checkpoint, item.Activities)
		if fresh {
			row.HasNewFeedback, row.LastFeedbackAt = true, &feedback.OccurredAt
			row.LastFeedbackBy = feedback.Author
			row.LastFeedbackSummary = limitWorkerText(feedback.Summary, 500)
			if row.LastFeedbackSummary == "" {
				row.LastFeedbackSummary = feedbackSummary(feedback.Reason)
			}
		}
		row.SyncedAt = now
		if id == uuid.Nil {
			return tx.PullRequests.Create(ctx, &row)
		}
		return tx.PullRequests.Update(ctx, row)
	})
	if err == nil && fresh {
		reason := feedback.Reason
		if reason == "comment" || reason == "review" {
			reason = "commented"
		}
		w.broadcast(ws.PRFeedback, map[string]string{
			"pr_id": row.ID.String(), "repo": row.RepoFullName, "title": row.Title, "reason": reason,
		})
	}
	return err
}

func feedbackSummary(reason string) string {
	switch reason {
	case "comment":
		return "新增评论"
	case "review":
		return "新增代码评审"
	case "approved":
		return "评审已通过"
	case "changes_requested":
		return "评审要求修改"
	case "ci_failed":
		return "CI 检查失败"
	default:
		return reason
	}
}
