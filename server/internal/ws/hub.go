package ws

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/response"
)

type EventType string

const (
	CardsReady    EventType = "review.cards.ready"
	ReportFailed  EventType = "report.failed"
	SyncStatus    EventType = "sync.status"
	BookmarkReady EventType = "bookmark.ready"
	KBDocStatus   EventType = "kb.doc.status"
	KBReviewReady EventType = "kb.review.ready"
	ReportReady   EventType = "report.ready"
	PRFeedback    EventType = "pr.feedback"
	ReviewDue     EventType = "review.due"
)

const (
	sendBuffer  = 32
	writeWait   = 5 * time.Second
	pongWait    = 60 * time.Second
	pingPeriod  = 45 * time.Second
	maxReadSize = 4096
)

type event struct {
	Type EventType       `json:"type"`
	TS   time.Time       `json:"ts"`
	Data json.RawMessage `json:"data"`
}

type SyncStatusData struct {
	Percent    int    `json:"percent"`
	State      string `json:"state"`
	ActiveJobs int    `json:"active_jobs"`
}

type BookmarkReadyData struct {
	BookmarkID uuid.UUID          `json:"bookmark_id"`
	Status     model.EnrichStatus `json:"status"`
}

type ReviewDueData struct {
	DueCount int `json:"due_count"`
}

type client struct {
	conn *websocket.Conn
	send chan []byte
}

type Hub struct {
	mu       sync.Mutex
	clients  map[*client]struct{}
	closed   bool
	upgrader websocket.Upgrader
}

func NewHub(allowedOrigins []string) *Hub {
	origins := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origins[origin] = true
	}
	return &Hub{
		clients: make(map[*client]struct{}),
		upgrader: websocket.Upgrader{
			HandshakeTimeout: writeWait,
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				scheme := "http://"
				if r.TLS != nil {
					scheme = "https://"
				}
				return origin == "" || origin == scheme+r.Host || origins[origin]
			},
			Error: func(w http.ResponseWriter, _ *http.Request, status int, _ error) {
				response.ErrorHTTP(w, status, response.CodeInvalidParameter, "WebSocket upgrade failed")
			},
		},
	}
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{conn: conn, send: make(chan []byte, sendBuffer)}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = conn.Close()
		return
	}
	h.clients[c] = struct{}{}
	h.mu.Unlock()

	defer h.remove(c)
	go h.writeLoop(c)
	conn.SetReadLimit(maxReadSize)
	if err := conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		return
	}
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(pongWait)) })
	for {
		if _, _, err := conn.NextReader(); err != nil {
			return
		}
	}
}

// Broadcast queues one frame for each responsive client and gives the caller
// the number of recipients. Slow clients reconnect with a fresh snapshot.
func (h *Hub) Broadcast(kind EventType, data any) (int, error) {
	switch kind {
	case CardsReady, ReportFailed, SyncStatus, BookmarkReady, KBDocStatus, KBReviewReady, ReportReady, PRFeedback, ReviewDue:
	default:
		return 0, errors.New("unknown WebSocket event type")
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if len(payload) == 0 || payload[0] != '{' {
		return 0, errors.New("WebSocket event data must be a JSON object")
	}
	frame, err := json.Marshal(event{Type: kind, TS: time.Now(), Data: payload})
	if err != nil {
		return 0, err
	}
	h.mu.Lock()
	recipients := 0
	var slow []*client
	for c := range h.clients {
		select {
		case c.send <- frame:
			recipients++
		default:
			delete(h.clients, c)
			close(c.send)
			slow = append(slow, c)
		}
	}
	h.mu.Unlock()
	for _, c := range slow {
		_ = c.conn.Close()
	}
	return recipients, nil
}

func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	clients := h.clients
	h.clients = nil
	for c := range clients {
		close(c.send)
	}
	h.mu.Unlock()
	for c := range clients {
		_ = c.conn.Close()
	}
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	if _, exists := h.clients[c]; exists {
		delete(h.clients, c)
		close(c.send)
	}
	h.mu.Unlock()
	_ = c.conn.Close()
}

func (h *Hub) writeLoop(c *client) {
	defer h.remove(c)
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case payload, open := <-c.send:
			if !open {
				return
			}
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-ticker.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				return
			}
		}
	}
}
