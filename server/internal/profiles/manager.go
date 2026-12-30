// Package profiles manages tested, versioned chat configurations on a local Mac.
package profiles

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
)

var errVault = &ai.ModelCallError{Kind: "keychain", Message: "无法访问 macOS 钥匙串，请解锁并允许 FantasyHub 访问。"}
var errStore = errors.New("无法更新模型配置，请刷新后重试")
var errChanged = errors.New("配置已发生变化，请刷新后重试")

type Profile struct {
	ID, Name, URL, Model, Version string
	Tested, Active, Changed       bool
	Secret                        string `json:"-"`
	Today, Total                  Stats
}
type Stats struct{ Calls, Tokens, Missing int64 }
type Input struct{ ID, Name, URL, Model, Key, Version string }
type Manager struct {
	db            *sql.DB
	mu            sync.RWMutex
	vault         func(int, string, string) (string, error)
	http          *http.Client
	fallback      model.BaseChatModel
	activeClient  model.BaseChatModel
	activeProfile Profile
}

const ddl = `
CREATE TABLE IF NOT EXISTS fh_chat_profiles(
 id uuid primary key, name text not null, endpoint text not null, model text not null,
 secret uuid not null, version uuid not null, tested boolean not null default false,
 live_version uuid,live_endpoint text,live_model text,live_secret uuid,
 created_at timestamptz not null default now());
CREATE UNIQUE INDEX IF NOT EXISTS fh_one_live ON fh_chat_profiles((true)) WHERE live_version IS NOT NULL;
CREATE TABLE IF NOT EXISTS fh_chat_usage(
 profile uuid references fh_chat_profiles(id) ON DELETE CASCADE, day date,
 calls bigint not null default 0,tokens bigint not null default 0,missing bigint not null default 0,
 PRIMARY KEY(profile,day));`

func New(db *sql.DB, fallback model.BaseChatModel) (*Manager, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, errStore
	}
	defer tx.Rollback()
	for _, stmt := range strings.Split(ddl, ";") {
		if strings.TrimSpace(stmt) != "" {
			if _, err = tx.Exec(stmt); err != nil {
				return nil, errStore
			}
		}
	}
	if tx.Commit() != nil {
		return nil, errStore
	}
	return &Manager{db: db, vault: credential, http: externalClient(), fallback: fallback}, nil
}

const selectProfile = `SELECT id,name,endpoint,model,secret,version,tested,live_version is not null,coalesce(version<>live_version,false) FROM fh_chat_profiles `

func scan(row interface{ Scan(...any) error }) (Profile, error) {
	var p Profile
	err := row.Scan(&p.ID, &p.Name, &p.URL, &p.Model, &p.Secret, &p.Version, &p.Tested, &p.Active, &p.Changed)
	return p, err
}
func (m *Manager) read(in Input) (Profile, error) {
	p, err := scan(m.db.QueryRow(selectProfile+"WHERE id=$1", in.ID))
	if err != nil || p.Version != in.Version {
		return Profile{}, errChanged
	}
	return p, nil
}
func (m *Manager) list() ([]Profile, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rows, err := m.db.Query(selectProfile + "ORDER BY created_at")
	if err != nil {
		return nil, errStore
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		p, e := scan(rows)
		if e != nil {
			return nil, errStore
		}
		out = append(out, p)
	}
	if rows.Err() != nil {
		return nil, errStore
	}
	for i := range out {
		p := &out[i]
		a, b := &p.Today, &p.Total
		err = m.db.QueryRow(`SELECT coalesce(sum(calls) filter(where day=$2),0),coalesce(sum(tokens) filter(where day=$2),0),coalesce(sum(missing) filter(where day=$2),0),coalesce(sum(calls),0),coalesce(sum(tokens),0),coalesce(sum(missing),0) FROM fh_chat_usage WHERE profile=$1`, p.ID, time.Now().Format(time.DateOnly)).Scan(&a.Calls, &a.Tokens, &a.Missing, &b.Calls, &b.Tokens, &b.Missing)
		if err != nil {
			return nil, errStore
		}
	}
	return out, nil
}

func validURL(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(s, "?#") && len(s) <= 1024
}
func (m *Manager) discard(id string) {
	if id == "" {
		return
	}
	var used bool
	if m.db.QueryRow("SELECT EXISTS(SELECT 1 FROM fh_chat_profiles WHERE secret=$1 OR live_secret=$1)", id).Scan(&used) == nil && !used {
		if _, e := m.vault(2, id, ""); e != nil {
			log.Print("Unused FantasyHub credential could not be removed from Keychain")
		}
	}
}
func (m *Manager) save(in Input) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !validURL(in.URL) || in.Name == "" || in.Model == "" || len(in.Model) > 256 || len(in.Name) > 160 || strings.ContainsAny(in.Key, "\r\n\x00") || len(in.Key) > 8192 {
		return "", errors.New("请填写配置名称、HTTPS API 地址和模型 ID")
	}
	var old Profile
	if in.ID != "" {
		var err error
		old, err = m.read(in)
		if err != nil {
			return "", err
		}
	}
	secret := old.Secret
	if in.Key != "" {
		secret = uuid.NewString()
		if _, err := m.vault(1, secret, in.Key); err != nil {
			return "", errVault
		}
	} else if old.URL != in.URL || secret == "" {
		return "", errors.New("请为该地址输入 API Key")
	}
	version := uuid.NewString()
	var err error
	if in.ID == "" {
		in.ID = uuid.NewString()
		_, err = m.db.Exec("INSERT INTO fh_chat_profiles(id,name,endpoint,model,secret,version) VALUES($1,$2,$3,$4,$5,$6)", in.ID, in.Name, in.URL, in.Model, secret, version)
	} else if secret == old.Secret && old.Model == in.Model {
		_, err = m.db.Exec("UPDATE fh_chat_profiles SET name=$2 WHERE id=$1", in.ID, in.Name)
	} else {
		_, err = m.db.Exec("UPDATE fh_chat_profiles SET name=$2,endpoint=$3,model=$4,secret=$5,version=$6,tested=false WHERE id=$1", in.ID, in.Name, in.URL, in.Model, secret, version)
	}
	if err != nil {
		m.discard(secret)
		return "", errStore
	}
	if old.Secret != secret {
		m.discard(old.Secret)
	}
	return in.ID, nil
}
func (m *Manager) change(in Input, remove bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, err := m.read(in)
	if err != nil {
		return err
	}
	if remove {
		if p.Active {
			return errors.New("请先启用另一套配置再删除当前配置")
		}
		if _, err = m.db.Exec("DELETE FROM fh_chat_profiles WHERE id=$1", p.ID); err != nil {
			return errStore
		}
		m.discard(p.Secret)
		return nil
	}
	if !p.Tested {
		return errors.New("请先通过两项连接测试")
	}
	client, err := m.liveClient(context.Background(), p)
	if err != nil {
		return err
	}
	tx, err := m.db.Begin()
	if err != nil {
		return errStore
	}
	defer tx.Rollback()
	var previous string
	err = tx.QueryRow("SELECT live_secret FROM fh_chat_profiles WHERE live_version IS NOT NULL FOR UPDATE").Scan(&previous)
	if err != nil && err != sql.ErrNoRows {
		return errStore
	}
	if _, err = tx.Exec("UPDATE fh_chat_profiles SET live_version=NULL,live_endpoint=NULL,live_model=NULL,live_secret=NULL WHERE live_version IS NOT NULL"); err != nil {
		return errStore
	}
	_, err = tx.Exec("UPDATE fh_chat_profiles SET live_version=version,live_endpoint=endpoint,live_model=model,live_secret=secret WHERE id=$1", p.ID)
	if err != nil || tx.Commit() != nil {
		return errStore
	}
	m.activeProfile, m.activeClient = p, client
	m.discard(previous)
	return nil
}

func (m *Manager) Routes(_ *gin.Engine, api *gin.RouterGroup) {
	api.POST("/model-config/:action", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		host := c.Request.Host
		if host != "localhost:5173" && host != "127.0.0.1:5173" && host != "localhost:8080" && host != "127.0.0.1:8080" {
			c.AbortWithStatus(403)
			return
		}
		if c.GetHeader("X-FantasyHub") != "models" || c.ContentType() != "application/json" {
			c.AbortWithStatus(403)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
		var in Input
		if c.ShouldBindJSON(&in) != nil {
			c.AbortWithStatus(400)
			return
		}
		in.URL = strings.TrimRight(strings.TrimSpace(in.URL), "/")
		in.Key = strings.TrimSpace(in.Key)
		in.Name = strings.TrimSpace(in.Name)
		in.Model = strings.TrimSpace(in.Model)
		var result any
		var err error
		switch c.Param("action") {
		case "list":
			result, err = m.list()
		case "save":
			result, err = m.save(in)
		case "delete", "activate":
			err = m.change(in, c.Param("action") == "delete")
		case "models":
			result, err = m.models(c.Request.Context(), in)
		case "test":
			result, err = m.test(c.Request.Context(), in)
		default:
			c.AbortWithStatus(404)
			return
		}
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"data": result})
	})
}
