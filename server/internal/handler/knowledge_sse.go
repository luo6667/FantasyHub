package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

type ChatStreamer interface {
	Stream(context.Context, ai.RAGRequest, func(ai.RAGEvent) error) error
}

type sseError struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func (h knowledgeHandler) streamChat(c *gin.Context) {
	input, ok := requestJSON[service.KBChatInput](c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	request, err := h.service.PrepareChat(ctx, *input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no")
	if h.chat == nil {
		_ = writeFrame(c, "error", sseError{response.CodeUpstream, "模型服务尚未配置"})
		return
	}

	var messageID uuid.UUID
	done := false
	invalid := errors.New("invalid chat stream event")
	err = h.chat.Stream(ctx, request, func(event ai.RAGEvent) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if done {
			return invalid
		}
		switch event.Name {
		case "citations":
			data, ok := event.Data.(ai.CitationsEvent)
			if !ok || messageID != uuid.Nil || data.MessageID == uuid.Nil {
				return invalid
			}
			messageID = data.MessageID
			if data.Citations == nil {
				data.Citations = []model.Citation{}
			}
			event.Data = data
		case "delta":
			if _, ok := event.Data.(ai.DeltaEvent); !ok || messageID == uuid.Nil {
				return invalid
			}
		case "done":
			data, ok := event.Data.(ai.DoneEvent)
			if !ok || messageID == uuid.Nil || data.MessageID != messageID ||
				data.ReviewStatus != model.AnswerReviewStatusPending || data.LatencyMS < 0 {
				return invalid
			}
			done = true
		default:
			return invalid
		}
		return writeFrame(c, event.Name, event.Data)
	})
	if done {
		if errors.Is(err, ai.ErrReviewDispatch) {
			log.Printf("answer %s review dispatch: %v", messageID, err)
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	_ = writeFrame(c, "error", chatError(err))
}

func writeFrame(c *gin.Context, name string, data any) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", name, encoded); err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
}

func chatError(err error) sseError {
	var timeout net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return sseError{response.CodeUpstream, "模型接口超时"}
	case errors.Is(err, ai.ErrUpstream):
		return sseError{response.CodeUpstream, "模型接口调用失败"}
	default:
		return sseError{response.CodeInternal, "回答流未完成"}
	}
}
