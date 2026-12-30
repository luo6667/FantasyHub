package profiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	openai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
)

var errChat = errors.New("模型请求失败，请检查 API 地址、密钥、模型权限与网络")

func externalClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	// Check the resolved address at dial time, including after DNS changes.
	t.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, errChat
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, errChat
		}
		for _, a := range ips {
			ip := a.IP
			if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			d := net.Dialer{Timeout: 8 * time.Second}
			if conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); e == nil {
				return conn, nil
			}
		}
		return nil, errChat
	}
	return &http.Client{Transport: t, Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (m *Manager) models(ctx context.Context, in Input) ([]string, error) {
	if !validURL(in.URL) {
		return nil, errors.New("请填写 HTTPS API 地址")
	}
	if in.Key == "" {
		m.mu.RLock()
		p, e := m.read(in)
		if e != nil || p.URL != in.URL {
			m.mu.RUnlock()
			return nil, errors.New("请为该地址输入 API Key")
		}
		in.Key, e = m.vault(0, p.Secret, "")
		m.mu.RUnlock()
		if e != nil {
			return nil, errVault
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", in.URL+"/models", nil)
	if err != nil {
		return nil, errChat
	}
	req.Header.Set("Authorization", "Bearer "+in.Key)
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, errChat
	}
	defer resp.Body.Close()
	var data struct{ Data []struct{ ID string } }
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&data) != nil {
		return nil, errors.New("未能获取列表，可手动填写模型 ID")
	}
	out := []string{}
	for _, d := range data.Data {
		if d.ID != "" && !strings.Contains(d.ID, in.Key) {
			out = append(out, d.ID)
		}
	}
	return out, nil
}

func (m *Manager) client(ctx context.Context, p Profile) (model.BaseChatModel, error) {
	key, e := m.vault(0, p.Secret, "")
	if e != nil || key == "" {
		return nil, errVault
	}
	c, e := openai.NewChatModel(ctx, &openai.ChatModelConfig{Model: p.Model, BaseURL: p.URL, APIKey: key, HTTPClient: m.http})
	if e != nil {
		return nil, errChat
	}
	return c, nil
}

// liveClient reuses a client only for the same activated secret, endpoint and model.
// Call with m.mu held. A failed Keychain read is never cached.
func (m *Manager) liveClient(ctx context.Context, p Profile) (model.BaseChatModel, error) {
	if m.activeClient != nil && p.ID == m.activeProfile.ID && p.Secret == m.activeProfile.Secret &&
		p.URL == m.activeProfile.URL && p.Model == m.activeProfile.Model {
		return m.activeClient, nil
	}
	return m.client(ctx, p)
}

// ActiveModelName reads configuration metadata without opening the Keychain.
func (m *Manager) ActiveModelName(ctx context.Context) string {
	var name string
	if err := m.db.QueryRowContext(ctx, "SELECT live_model FROM fh_chat_profiles WHERE live_version IS NOT NULL").Scan(&name); err != nil {
		return ""
	}
	return name
}

func (m *Manager) current(ctx context.Context) (string, model.BaseChatModel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var p Profile
	err := m.db.QueryRowContext(ctx, "SELECT id,live_endpoint,live_model,live_secret FROM fh_chat_profiles WHERE live_version IS NOT NULL").Scan(&p.ID, &p.URL, &p.Model, &p.Secret)
	if err == sql.ErrNoRows {
		m.activeProfile, m.activeClient = Profile{}, nil
		if m.fallback != nil {
			return "", m.fallback, nil
		}
		return "", nil, &ai.ModelCallError{Kind: "not_configured", Message: "请先在模型配置中启用聊天模型。"}
	}
	if err != nil {
		return "", nil, errStore
	}
	c, err := m.liveClient(ctx, p)
	if err != nil {
		m.activeProfile, m.activeClient = Profile{}, nil
		return "", nil, err
	}
	m.activeProfile, m.activeClient = p, c
	return p.ID, c, nil
}

// A missing final frame leaves the call marked as unknown, never as zero tokens.
func (m *Manager) begin(id string) func(*schema.Message) {
	day := time.Now().Format(time.DateOnly)
	if id == "" {
		return func(*schema.Message) {}
	}
	_, err := m.db.Exec(`INSERT INTO fh_chat_usage(profile,day,calls,missing) VALUES($1,$2,1,1)
 ON CONFLICT(profile,day) DO UPDATE SET calls=fh_chat_usage.calls+1,missing=fh_chat_usage.missing+1`, id, day)
	if err != nil {
		log.Print("Model usage count unavailable")
		return func(*schema.Message) {}
	}
	recorded := false
	return func(msg *schema.Message) {
		if recorded || msg == nil || msg.ResponseMeta == nil || msg.ResponseMeta.Usage == nil {
			return
		}
		u := msg.ResponseMeta.Usage
		n := u.TotalTokens
		if n <= 0 {
			n = u.PromptTokens + u.CompletionTokens
		}
		if n <= 0 {
			return
		}
		recorded = true
		if _, err := m.db.Exec("UPDATE fh_chat_usage SET tokens=tokens+$3,missing=missing-1 WHERE profile=$1 AND day=$2", id, day, n); err != nil {
			log.Print("Model token count unavailable")
		}
	}
}
func (m *Manager) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	id, c, e := m.current(ctx)
	if e != nil {
		return nil, e
	}
	record := m.begin(id)
	msg, e := c.Generate(ctx, input, opts...)
	record(msg)
	if e != nil {
		return nil, ai.SafeModelCallError(e)
	}
	return msg, nil
}
func (m *Manager) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	id, c, e := m.current(ctx)
	if e != nil {
		return nil, e
	}
	record := m.begin(id)
	src, e := c.Stream(ctx, input, opts...)
	if e != nil {
		return nil, ai.SafeModelCallError(e)
	}
	r, w := schema.Pipe[*schema.Message](4)
	go func() {
		defer src.Close()
		defer w.Close()
		for {
			msg, err := src.Recv()
			if err == io.EOF {
				return
			}
			if err != nil {
				w.Send(nil, ai.SafeModelCallError(err))
				return
			}
			record(msg)
			if w.Send(msg, nil) {
				return
			}
		}
	}()
	return r, nil
}

type checks struct {
	Stream, JSON bool
	Millis       int64
}

func (m *Manager) test(ctx context.Context, in Input) (checks, error) {
	var result checks
	m.mu.RLock()
	p, e := m.read(in)
	if e != nil {
		m.mu.RUnlock()
		return result, e
	}
	c, e := m.client(ctx, p)
	m.mu.RUnlock()
	if e != nil {
		return result, e
	}
	start := time.Now()
	record := m.begin(p.ID)
	stream, e := c.Stream(ctx, []*schema.Message{schema.UserMessage("Reply only with OK.")})
	if e == nil {
		var text strings.Builder
		for {
			msg, err := stream.Recv()
			if err != nil {
				result.Stream = err == io.EOF && strings.TrimSpace(text.String()) != ""
				break
			}
			record(msg)
			text.WriteString(msg.Content)
			if text.Len() > 4096 {
				break
			}
		}
		stream.Close()
	}
	if ctx.Err() != nil {
		return result, errChat
	}
	record = m.begin(p.ID)
	msg, e := c.Generate(ctx, []*schema.Message{schema.UserMessage(`Return exactly this JSON object without markdown: {"ok":true}`)})
	record(msg)
	if e == nil && msg != nil {
		var obj struct{ OK bool }
		result.JSON = json.Unmarshal([]byte(msg.Content), &obj) == nil && obj.OK
	}
	result.Millis = time.Since(start).Milliseconds()
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.db.Exec("UPDATE fh_chat_profiles SET tested=$1 WHERE id=$2 AND version=$3", result.Stream && result.JSON, p.ID, p.Version)
	if err != nil {
		return result, errStore
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return result, errChanged
	}
	return result, nil
}
