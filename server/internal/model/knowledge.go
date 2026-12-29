package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

type KBDocument struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Title           string     `gorm:"type:text;not null"`
	SourceType      SourceType `gorm:"type:varchar(20);not null;check:kb_documents_source_type_check,source_type IN ('markdown','pdf','rss','web');index:idx_kb_docs_source_type"`
	SourceURL       string     `gorm:"type:text;not null;default:''"`
	FilePath        string     `gorm:"type:text;not null;default:''"`
	FileSizeBytes   int64      `gorm:"type:bigint;not null;default:0"`
	ContentMarkdown string     `gorm:"type:text;not null;default:''"`
	Status          DocStatus  `gorm:"type:varchar(20);not null;default:pending;check:kb_documents_status_check,status IN ('pending','parsing','embedding','ready','failed');index:idx_kb_docs_status,priority:1"`
	EmbeddingModel  string     `gorm:"type:varchar(64);not null;default:bge-m3"`
	EmbeddingDim    int        `gorm:"type:integer;not null;default:1024"`
	ChunkCount      int        `gorm:"type:integer;not null;default:0"`
	CardCount       int        `gorm:"type:integer;not null;default:0"`
	ErrorMsg        string     `gorm:"type:text;not null;default:''"`
	LastSyncedAt    *time.Time `gorm:"type:timestamptz"`
	CreatedAt       time.Time  `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt       time.Time  `gorm:"type:timestamptz;not null;default:now();index:idx_kb_docs_status,priority:2,sort:desc"`
}

func (KBDocument) TableName() string { return "kb_documents" }

type KBRSSFeed struct {
	ID            uuid.UUID     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Title         string        `gorm:"type:text;not null"`
	FeedURL       string        `gorm:"type:text;not null;unique"`
	SiteURL       string        `gorm:"type:text;not null;default:''"`
	ETag          string        `gorm:"column:etag;type:text;not null;default:''"`
	LastModified  string        `gorm:"type:text;not null;default:''"`
	ItemCount     int           `gorm:"type:integer;not null;default:0"`
	Status        RSSFeedStatus `gorm:"type:varchar(20);not null;default:active"`
	LastFetchedAt *time.Time    `gorm:"type:timestamptz"`
	CreatedAt     time.Time     `gorm:"type:timestamptz;not null;default:now()"`
}

func (KBRSSFeed) TableName() string { return "kb_rss_feeds" }

type KBChunk struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	DocID          uuid.UUID       `gorm:"type:uuid;not null;index:idx_kb_chunks_doc_id"`
	ChunkIndex     int             `gorm:"type:integer;not null"`
	HeadingPath    string          `gorm:"type:text;not null;default:''"`
	PageNo         *int            `gorm:"type:integer"`
	Content        string          `gorm:"type:text;not null;index:idx_kb_chunks_content_trgm,type:gin,expression:content gin_trgm_ops"`
	TokenCount     int             `gorm:"type:integer;not null;default:0"`
	EmbeddingModel string          `gorm:"type:varchar(64);not null;default:bge-m3"`
	Embedding      pgvector.Vector `gorm:"type:vector(1024);not null;index:idx_kb_chunks_embedding_hnsw,type:hnsw,expression:embedding vector_cosine_ops,option:WITH (m = 16\\, ef_construction = 64)"`
	Metadata       json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'{}'::jsonb"`
	CreatedAt      time.Time       `gorm:"type:timestamptz;not null;default:now()"`

	Document *KBDocument `gorm:"foreignKey:DocID;references:ID;constraint:kb_chunks_doc_id_fkey,OnDelete:CASCADE" json:"-"`
}

func (KBChunk) TableName() string { return "kb_chunks" }

type KBConversation struct {
	ID             uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Title          string      `gorm:"type:text;not null;default:新对话"`
	SelectedDocIDs []uuid.UUID `gorm:"type:jsonb;serializer:json;not null;default:'[]'::jsonb"`
	ModelName      string      `gorm:"type:varchar(64);not null;default:''"`
	ShareToken     *string     `gorm:"type:varchar(64);unique"`
	CreatedAt      time.Time   `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt      time.Time   `gorm:"type:timestamptz;not null;default:now()"`
}

func (KBConversation) TableName() string { return "kb_conversations" }

type Citation struct {
	Num         int       `json:"num"`
	ChunkID     uuid.UUID `json:"chunk_id"`
	DocID       uuid.UUID `json:"doc_id"`
	DocTitle    string    `json:"doc_title"`
	HeadingPath string    `json:"heading_path"`
	PageNo      *int      `json:"page_no"`
	Snippet     string    `json:"snippet"`
	Score       float64   `json:"score"`
}

type KBMessage struct {
	ID             uuid.UUID          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ConversationID uuid.UUID          `gorm:"type:uuid;not null;index:idx_kb_messages_conv_time,priority:1"`
	Role           MessageRole        `gorm:"type:varchar(16);not null;check:kb_messages_role_check,role IN ('user','assistant')"`
	Content        string             `gorm:"type:text;not null"`
	Citations      []Citation         `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	ReviewStatus   AnswerReviewStatus `gorm:"type:varchar(20);not null;default:none;check:kb_messages_review_status_check,review_status IN ('none','pending','ready','approved','needs_edit','failed')"`
	ReviewResult   json.RawMessage    `gorm:"serializer:json;type:jsonb;not null;default:'{}'::jsonb"`
	LatencyMS      int                `gorm:"column:latency_ms;type:integer;not null;default:0"`
	IsSavedNote    bool               `gorm:"type:boolean;not null;default:false"`
	Feedback       MessageFeedback    `gorm:"type:varchar(16);not null;default:''"`
	CreatedAt      time.Time          `gorm:"type:timestamptz;not null;default:now();index:idx_kb_messages_conv_time,priority:2,sort:asc"`

	Conversation *KBConversation `gorm:"foreignKey:ConversationID;references:ID;constraint:kb_messages_conversation_id_fkey,OnDelete:CASCADE" json:"-"`
}

func (KBMessage) TableName() string { return "kb_messages" }
