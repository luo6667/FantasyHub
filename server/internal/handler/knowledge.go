package handler

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

type knowledgeHandler struct {
	service *service.KnowledgeService
	chat    ChatStreamer
}

func WithKnowledge(knowledge *service.KnowledgeService, chat ChatStreamer) WorkspaceOption {
	h := knowledgeHandler{service: knowledge, chat: chat}
	return func(router *gin.Engine, api *gin.RouterGroup) {
		kb := api.Group("/kb")
		kb.GET("/documents", h.documents)
		kb.POST("/documents/upload", h.upload)
		kb.POST("/web", h.addWeb)
		kb.POST("/rss", h.addRSS)
		kb.DELETE("/documents/:id", h.deleteDocument)
		kb.POST("/documents/:id/reindex", h.reindex)
		kb.GET("/chunks/:id", h.chunk)
		kb.GET("/conversations", h.conversations)
		kb.POST("/conversations", h.createConversation)
		kb.GET("/conversations/:id", h.conversation)
		kb.PATCH("/conversations/:id", h.editConversation)
		kb.DELETE("/conversations/:id", h.deleteConversation)
		kb.GET("/conversations/:id/messages", h.messages)
		kb.POST("/conversations/:id/share", h.shareConversation)
		kb.POST("/messages/:id/save-note", h.saveNote)
		kb.POST("/messages/:id/feedback", h.feedback)
		kb.POST("/messages/:id/review-action", h.reviewAction)
		kb.GET("/stats", h.stats)
		kb.POST("/chat/stream", h.streamChat)
		router.GET("/kb/share/:token", h.sharedPage)
	}
}

func knowledgeResponse(c *gin.Context, data any, err error) {
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, data)
}

func (h knowledgeHandler) documents(c *gin.Context) {
	out, err := h.service.ListDocuments(c.Request.Context(), service.DocumentQuery{
		SourceType: model.SourceType(c.Query("source_type")), Status: model.DocStatus(c.Query("status")), Search: c.Query("q"),
	})
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxDocumentBytes+(1<<20))
	err := c.Request.ParseMultipartForm(2 << 20)
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	if err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid multipart document upload")
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "upload field file is required")
		return
	}
	defer file.Close()
	out, err := h.service.Upload(c.Request.Context(), header.Filename, file)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) addWeb(c *gin.Context) {
	input, ok := requestJSON[service.WebInput](c)
	if !ok {
		return
	}
	out, err := h.service.AddWeb(c.Request.Context(), *input)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) addRSS(c *gin.Context) {
	input, ok := requestJSON[service.RSSInput](c)
	if !ok {
		return
	}
	out, err := h.service.AddRSS(c.Request.Context(), *input)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) deleteDocument(c *gin.Context) {
	if id, ok := pathID(c); ok {
		knowledgeResponse(c, nil, h.service.DeleteDocument(c.Request.Context(), id))
	}
}

func (h knowledgeHandler) reindex(c *gin.Context) {
	if id, ok := pathID(c); ok {
		knowledgeResponse(c, gin.H{"status": "queued"}, h.service.Reindex(c.Request.Context(), id))
	}
}

func (h knowledgeHandler) chunk(c *gin.Context) {
	if id, ok := pathID(c); ok {
		out, err := h.service.Chunk(c.Request.Context(), id)
		knowledgeResponse(c, out, err)
	}
}

func (h knowledgeHandler) conversations(c *gin.Context) {
	out, err := h.service.ListConversations(c.Request.Context())
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) createConversation(c *gin.Context) {
	input := &service.ConversationCreate{}
	if c.Request.ContentLength != 0 {
		var ok bool
		input, ok = requestJSON[service.ConversationCreate](c)
		if !ok {
			return
		}
	}
	out, err := h.service.CreateConversation(c.Request.Context(), *input)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) conversation(c *gin.Context) {
	if id, ok := pathID(c); ok {
		out, err := h.service.Conversation(c.Request.Context(), id)
		knowledgeResponse(c, out, err)
	}
}

func (h knowledgeHandler) editConversation(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	input, ok := requestJSON[service.ConversationPatch](c)
	if !ok {
		return
	}
	out, err := h.service.EditConversation(c.Request.Context(), id, *input)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) deleteConversation(c *gin.Context) {
	if id, ok := pathID(c); ok {
		knowledgeResponse(c, nil, h.service.DeleteConversation(c.Request.Context(), id))
	}
}

func (h knowledgeHandler) messages(c *gin.Context) {
	if id, ok := pathID(c); ok {
		out, err := h.service.Messages(c.Request.Context(), id)
		knowledgeResponse(c, out, err)
	}
}

func (h knowledgeHandler) shareConversation(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	token, err := h.service.ShareConversation(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	link := url.URL{Scheme: scheme, Host: c.Request.Host, Path: "/kb/share/" + token}
	response.OK(c, gin.H{"share_token": token, "url": link.String()})
}

var sharedConversationTemplate = template.Must(template.New("shared-conversation").Parse(`<!doctype html>
<html lang="zh-CN">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>{{.Title}} · Fantasy Hub</title>
<style>
body { margin: 2rem auto; max-width: 48rem; padding: 0 1rem; font: 1rem/1.65 system-ui, sans-serif; color: #26241e; background: #faf7ef }
article { margin: 1rem 0; padding: 1rem; border: 1px solid #dfd6c8; border-radius: .5rem; background: #fffdf8 }
p { white-space: pre-wrap; overflow-wrap: anywhere; margin: .5rem 0 }
</style>
<main>
<h1>{{.Title}}</h1>
<p>Fantasy Hub · 只读对话</p>
{{range .Messages}}
<article><strong>{{if eq .Role "user"}}提问{{else}}回答{{end}}</strong>
<p>{{.Content}}</p>
{{if .Citations}}<ul>{{range .Citations}}<li>[{{.Num}}] {{.DocTitle}} · {{.Snippet}}</li>{{end}}</ul>{{end}}
</article>
{{else}}<p>这个对话还没有消息。</p>{{end}}
</main>
</html>`))

func (h knowledgeHandler) sharedPage(c *gin.Context) {
	out, err := h.service.SharedConversation(c.Request.Context(), c.Param("token"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	var html bytes.Buffer
	if err := sharedConversationTemplate.Execute(&html, out); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	c.Data(http.StatusOK, "text/html; charset=utf-8", html.Bytes())
}

func (h knowledgeHandler) saveNote(c *gin.Context) {
	if id, ok := pathID(c); ok {
		out, err := h.service.SaveNote(c.Request.Context(), id)
		knowledgeResponse(c, out, err)
	}
}

func (h knowledgeHandler) feedback(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	input, ok := requestJSON[struct {
		Feedback *model.MessageFeedback `json:"feedback"`
	}](c)
	if !ok {
		return
	}
	if input.Feedback == nil {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "feedback is required")
		return
	}
	out, err := h.service.SetFeedback(c.Request.Context(), id, *input.Feedback)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) reviewAction(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	input, ok := requestJSON[struct {
		Action string `json:"action"`
	}](c)
	if !ok {
		return
	}
	out, err := h.service.ReviewAction(c.Request.Context(), id, input.Action)
	knowledgeResponse(c, out, err)
}

func (h knowledgeHandler) stats(c *gin.Context) {
	var id uuid.UUID
	if raw, present := c.GetQuery("conversation_id"); present {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid conversation_id")
			return
		}
		id = parsed
	}
	out, err := h.service.Stats(c.Request.Context(), id)
	knowledgeResponse(c, out, err)
}
