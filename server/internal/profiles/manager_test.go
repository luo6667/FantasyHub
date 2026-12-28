package profiles

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

func TestEndpoints(t *testing.T) {
	for _, s := range []string{"http://example.com", "https://a:b@example.com", "https://example.com/v1?key=1", "https:///v1"} {
		if validURL(s) {
			t.Fatal("invalid endpoint accepted")
		}
	}
	if !validURL("https://example.com/v1") {
		t.Fatal("valid endpoint refused")
	}
	if _, err := externalClient().Get("https://127.0.0.1:11434/"); err == nil {
		t.Fatal("local endpoint")
	}
}

func TestProfilesPostgres(t *testing.T) {
	if os.Getenv("FH_PROFILE_TEST") != "1" {
		t.Skip("set FH_PROFILE_TEST=1 for isolated PostgreSQL integration")
	}
	ctx := context.Background()
	cfg, e := config.Load("../../../.env")
	if e != nil {
		t.Fatal("config")
	}
	_, db, e := repo.OpenPostgres(ctx, cfg.Postgres)
	if e != nil {
		t.Fatal("postgres")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ns := "fh_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = db.Exec("CREATE SCHEMA " + ns); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("DROP SCHEMA " + ns + " CASCADE")
	if _, e = db.Exec("SET search_path=" + ns); e != nil {
		t.Fatal(e)
	}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sample" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"alpha"},{"id":"beta"}]}`)
			return
		}
		var q struct {
			Messages []struct{ Content string }
			Stream   bool
			Model    string
		}
		json.NewDecoder(r.Body).Decode(&q)
		if q.Stream && len(q.Messages) > 1 {
			if !strings.Contains(fmt.Sprint(q.Messages), os.Getenv("FH_TEST_MARKER")) {
				t.Error("expected source not present in prompt")
			}
		}
		if q.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: %s\n\ndata: %s\n\ndata: [DONE]\n\n", `{"choices":[{"index":0,"delta":{"role":"assistant","content":"OK"}}]}`, `{"choices":[],"usage":{"total_tokens":9,"prompt_tokens":8,"completion_tokens":1}}`)
		} else {
			w.Header().Set("Content-Type", "application/json")
			if q.Model == "bad" {
				io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"invalid"}}]}`)
				return
			}
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"{\"ok\":true}"}}],"usage":{"total_tokens":11,"prompt_tokens":8,"completion_tokens":3}}`)
		}
	}))
	defer ts.Close()
	secrets := map[string]string{}
	makeManager := func() *Manager {
		m, e := New(db, nil)
		if e != nil {
			t.Fatal(e)
		}
		m.http = ts.Client()
		m.vault = func(op int, id, key string) (string, error) {
			switch op {
			case 1:
				secrets[id] = key
			case 2:
				delete(secrets, id)
			case 0:
				if secrets[id] == "" {
					return "", errVault
				}
			}
			return secrets[id], nil
		}
		return m
	}
	m := makeManager()
	get := func(id string) Profile {
		rows, err := m.list()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range rows {
			if p.ID == id {
				return p
			}
		}
		t.Fatal("missing profile")
		return Profile{}
	}
	save := func(name string) Input {
		in := Input{Name: name, Model: name, URL: ts.URL + "/v1", Key: "sample"}
		id, e := m.save(in)
		if e != nil {
			t.Fatal(e)
		}
		in.ID = id
		in.Version = get(id).Version
		in.Key = ""
		return in
	}
	a, b := save("alpha"), save("beta")
	if m.change(a, false) == nil {
		t.Fatal("untested activation")
	}
	if list, e := m.models(ctx, a); e != nil || len(list) != 2 {
		t.Fatal("model list")
	}
	for _, in := range []Input{a, b} {
		result, e := m.test(ctx, in)
		if e != nil || !result.Stream || !result.JSON {
			t.Fatal(result, e)
		}
		if got := get(in.ID).Total; got != (Stats{2, 20, 0}) {
			t.Fatal(got)
		}
	}
	if m.change(a, false) != nil {
		t.Fatal("activate")
	}
	sr, e := m.Stream(ctx, []*schema.Message{schema.UserMessage("hello")})
	if e != nil {
		t.Fatal(e)
	}
	if e = m.change(b, false); e != nil {
		t.Fatal(e)
	}
	for {
		_, e = sr.Recv()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	sr.Close()
	if get(a.ID).Today.Calls != 3 || get(b.ID).Total.Calls != 2 {
		t.Fatal("attribution")
	}
	m = makeManager()
	if !get(b.ID).Active || m.change(b, true) == nil {
		t.Fatal("restore or delete")
	}
	bad := b
	bad.URL = "https://other.example/v1"
	if _, e = m.save(bad); e == nil {
		t.Fatal("credential reused")
	}
	bad = b
	bad.Model = "bad"
	if _, e = m.save(bad); e != nil {
		t.Fatal(e)
	}
	bad.Version = get(b.ID).Version
	result, e := m.test(ctx, bad)
	if e != nil || result.JSON || m.change(bad, false) == nil || !get(b.ID).Changed || get(b.ID).Total.Missing != 1 {
		t.Fatal("failed test isolation", e, result, get(b.ID).Total)
	}
	msg, e := m.Generate(ctx, []*schema.Message{schema.UserMessage("hello")})
	if e != nil || !strings.Contains(msg.Content, "true") {
		t.Fatal("live version lost")
	}
	if doc := os.Getenv("FH_TEST_DOC"); doc != "" {
		if os.Getenv("FH_TEST_MARKER") == "" || cfg.AI.Embedding.BaseURL != "http://127.0.0.1:11434/v1" {
			t.Fatal("requires marker and local embedding")
		}
		live, pool, e := repo.OpenPostgres(ctx, cfg.Postgres)
		if e != nil {
			t.Fatal("database unavailable")
		}
		defer pool.Close()
		clients, e := ai.NewClients(ctx, cfg.AI, nil)
		if e != nil {
			t.Fatal("client setup")
		}
		sink := &capture{}
		rag, e := ai.NewRAG(ctx, clients.Vectors, repo.PostgresKnowledgeRetriever{DB: live, EmbeddingModel: cfg.AI.Embedding.Model}, nil, m, sink, sink)
		if e != nil {
			t.Fatal(e)
		}
		docID := uuid.MustParse(doc)
		e = rag.Stream(ctx, ai.RAGRequest{ConversationID: uuid.New(), SelectedDocIDs: []uuid.UUID{docID}, Question: "星港试验站的临时验收编号是什么？"}, func(ai.RAGEvent) error { return nil })
		if e != nil || sink.turn.Assistant.Content != "OK" || len(sink.turn.Assistant.Citations) == 0 || sink.turn.Assistant.Citations[0].DocID != docID {
			t.Fatal("RAG integration failed", e)
		}
		t.Log("local embedding, selected document citation, prompt and simulated SSE response verified")
	}
	if m.change(a, true) != nil || len(secrets) != 1 {
		t.Fatal("delete")
	}
}

type capture struct{ turn ai.AnswerTurn }

func (c *capture) SaveTurn(_ context.Context, t ai.AnswerTurn) error  { c.turn = t; return nil }
func (c *capture) EnqueueReview(context.Context, ai.ReviewTask) error { return nil }
