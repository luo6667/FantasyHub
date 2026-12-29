# 02 · PostgreSQL 16 + `pgvector` 表结构草案

> 默认 Embedding 模型为本地 Ollama **`bge-m3`（1024 维）**。若日后切换至 OpenAI `1536` 维模型，需重建向量列/索引（通过 `embedding_model` + `embedding_dim` 字段显式追踪）。

```sql
-- 扩展
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ============================================================
-- 1. 收藏模块（Bookmarks）
-- ============================================================
CREATE TABLE bookmarks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    url             TEXT NOT NULL,
    url_hash        CHAR(64) NOT NULL UNIQUE,           -- SHA256(normalized_url) 去重
    title           TEXT NOT NULL DEFAULT '',
    domain          TEXT NOT NULL DEFAULT '',
    purpose         VARCHAR(20) NOT NULL DEFAULT 'learn'
                    CHECK (purpose IN ('learn','use','reference','interview','inspire','tool')),
    ai_suggested_purpose VARCHAR(20),                   -- AI 建议用途
    summary         TEXT NOT NULL DEFAULT '',           -- AI 摘要
    content_snapshot TEXT NOT NULL DEFAULT '',          -- 抓到的正文快照（降级可为空）
    scrape_status   VARCHAR(20) NOT NULL DEFAULT 'pending'
                    CHECK (scrape_status IN ('pending','success','degraded','failed')),
    enrich_status   VARCHAR(20) NOT NULL DEFAULT 'pending'
                    CHECK (enrich_status IN ('pending','running','ready','failed')),
    tags            JSONB NOT NULL DEFAULT '[]'::jsonb, -- ["Agent","RAG","Go"]
    badges          JSONB NOT NULL DEFAULT '[]'::jsonb, -- 卡片角标/元信息，如 {"stars":"42.1k","lang":"Go"}
    source          VARCHAR(20) NOT NULL DEFAULT 'web'  -- web | extension | report
                    CHECK (source IN ('web','extension','report')),
    error_msg       TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_bookmarks_purpose_updated ON bookmarks (purpose, updated_at DESC);
CREATE INDEX idx_bookmarks_title_trgm ON bookmarks USING gin (title gin_trgm_ops);
CREATE INDEX idx_bookmarks_tags_gin ON bookmarks USING gin (tags);

CREATE TABLE bookmark_daily_digests (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    digest_date     DATE NOT NULL UNIQUE,
    content         TEXT NOT NULL,                      -- AI 今日整理横幅正文（基于近 7 天）
    highlights      JSONB NOT NULL DEFAULT '[]'::jsonb, -- 结构化建议列表
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- 2. 知识库与 RAG 模块（Knowledge Base）
-- ============================================================
CREATE TABLE kb_documents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           TEXT NOT NULL,
    source_type     VARCHAR(20) NOT NULL
                    CHECK (source_type IN ('markdown','pdf','rss','web')),
    source_url      TEXT NOT NULL DEFAULT '',           -- 原始链接（RSS/网页来源）
    file_path       TEXT NOT NULL DEFAULT '',           -- 本地上传文件存储路径
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    content_markdown TEXT NOT NULL DEFAULT '',          -- 正文快照（统一转 Markdown）
    status          VARCHAR(20) NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending','parsing','embedding','ready','failed')),
    embedding_model VARCHAR(64) NOT NULL DEFAULT 'bge-m3',
    embedding_dim   INT NOT NULL DEFAULT 1024,
    chunk_count     INT NOT NULL DEFAULT 0,
    card_count      INT NOT NULL DEFAULT 0,             -- 抽取出的复习卡片数量
    error_msg       TEXT NOT NULL DEFAULT '',
    last_synced_at  TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_kb_docs_status ON kb_documents (status, updated_at DESC);
CREATE INDEX idx_kb_docs_source_type ON kb_documents (source_type);

-- RSS 订阅源
CREATE TABLE kb_rss_feeds (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           TEXT NOT NULL,
    feed_url        TEXT NOT NULL UNIQUE,
    site_url        TEXT NOT NULL DEFAULT '',
    etag            TEXT NOT NULL DEFAULT '',
    last_modified   TEXT NOT NULL DEFAULT '',
    item_count      INT NOT NULL DEFAULT 0,
    status          VARCHAR(20) NOT NULL DEFAULT 'active', -- active | error | paused
    last_fetched_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 文档切片 + 向量索引（删文档时级联清理）
CREATE TABLE kb_chunks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_id          UUID NOT NULL REFERENCES kb_documents(id) ON DELETE CASCADE,
    chunk_index     INT NOT NULL,
    heading_path    TEXT NOT NULL DEFAULT '',           -- 如 "第 3.2 节 > 检索质量"
    page_no         INT,                                -- PDF 页码（可选）
    content         TEXT NOT NULL,                      -- 切片原文
    token_count     INT NOT NULL DEFAULT 0,
    embedding_model VARCHAR(64) NOT NULL DEFAULT 'bge-m3',
    embedding       vector(1024) NOT NULL,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_kb_chunks_doc_id ON kb_chunks (doc_id);
CREATE INDEX idx_kb_chunks_embedding_hnsw
    ON kb_chunks USING hnsw (embedding vector_cosine_ops)
    WITH (m = 16, ef_construction = 64);
CREATE INDEX idx_kb_chunks_content_trgm ON kb_chunks USING gin (content gin_trgm_ops);

-- 问答会话
CREATE TABLE kb_conversations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           TEXT NOT NULL DEFAULT '新对话',
    selected_doc_ids JSONB NOT NULL DEFAULT '[]'::jsonb, -- 限定检索范围，空数组表示全部
    model_name      VARCHAR(64) NOT NULL DEFAULT '',
    share_token     VARCHAR(64) UNIQUE,                  -- 分享短链 token（按需生成）
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 问答消息（含引用与异步评审卡片）
CREATE TABLE kb_messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES kb_conversations(id) ON DELETE CASCADE,
    role            VARCHAR(16) NOT NULL CHECK (role IN ('user','assistant')),
    content         TEXT NOT NULL,
    citations       JSONB NOT NULL DEFAULT '[]'::jsonb,  -- [{num:1, chunk_id, doc_id, doc_title, heading_path, page_no, snippet, score}]
    review_status   VARCHAR(20) NOT NULL DEFAULT 'none'  -- none | pending | ready | approved | needs_edit | failed
                    CHECK (review_status IN ('none','pending','ready','approved','needs_edit','failed')),
    review_result   JSONB NOT NULL DEFAULT '{}'::jsonb,  -- {score, citation_total, citation_verified, consistency, warnings:[], items:[]}
    latency_ms      INT NOT NULL DEFAULT 0,
    is_saved_note   BOOLEAN NOT NULL DEFAULT false,
    feedback        VARCHAR(16) NOT NULL DEFAULT '',     -- '' | up | down
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_kb_messages_conv_time ON kb_messages (conversation_id, created_at ASC);

-- ============================================================
-- 3. 热点周报模块（Weekly Hotspot Reports）
-- ============================================================
CREATE TABLE weekly_reports (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_key       VARCHAR(16) NOT NULL UNIQUE,         -- 如 "2026-W52"
    issue_no        INT NOT NULL,                        -- 第 N 期
    period_start    DATE NOT NULL,
    period_end      DATE NOT NULL,
    ai_summary      TEXT NOT NULL DEFAULT '',
    metrics         JSONB NOT NULL DEFAULT '{}'::jsonb,  -- github_count, new_stars, news_count, pr_alerts, 环比
    trending_repos  JSONB NOT NULL DEFAULT '[]'::jsonb,  -- [{name, lang, stars, delta_stars, forks, desc, ai_comment, sparkline:[]}]
    ai_news         JSONB NOT NULL DEFAULT '[]'::jsonb,  -- AI 资讯本周精选
    ai_opinions     JSONB NOT NULL DEFAULT '[]'::jsonb,  -- AI 观点精选 + 总结
    keyword_trends  JSONB NOT NULL DEFAULT '[]'::jsonb,  -- [{keyword, count}]
    recommendations JSONB NOT NULL DEFAULT '[]'::jsonb,  -- 与我相关推荐（带 reason、url、is_bookmarked）
    status          VARCHAR(20) NOT NULL DEFAULT 'generating'
                    CHECK (status IN ('generating','ready','failed')),
    notified_at     TIMESTAMPTZ,                         -- 邮件通知发送时间
    error_msg       TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- 4. PR 监控模块（GitHub: luo6667）
-- ============================================================
CREATE TABLE github_prs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    repo_full_name  TEXT NOT NULL,                       -- 如 "owner/repo"
    pr_number       INT NOT NULL,
    title           TEXT NOT NULL,
    url             TEXT NOT NULL,
    state           VARCHAR(16) NOT NULL                 -- open | closed | merged
                    CHECK (state IN ('open','closed','merged')),
    author          VARCHAR(64) NOT NULL,
    base_branch     VARCHAR(128) NOT NULL DEFAULT '',
    head_branch     VARCHAR(128) NOT NULL DEFAULT '',
    ci_status       VARCHAR(20) NOT NULL DEFAULT 'unknown'
                    CHECK (ci_status IN ('passed','failed','pending','unknown')),
    ci_passed_count INT NOT NULL DEFAULT 0,
    ci_total_count  INT NOT NULL DEFAULT 0,
    has_new_feedback BOOLEAN NOT NULL DEFAULT false,     -- 仅他人评论/Review/请求修改时置 true
    review_state    VARCHAR(24) NOT NULL DEFAULT 'pending', -- pending | approved | changes_requested | commented
    comment_count   INT NOT NULL DEFAULT 0,
    labels          JSONB NOT NULL DEFAULT '[]'::jsonb,
    last_feedback_by VARCHAR(64) NOT NULL DEFAULT '',
    last_feedback_summary TEXT NOT NULL DEFAULT '',
    last_feedback_at TIMESTAMPTZ,
    github_updated_at TIMESTAMPTZ NOT NULL,
    synced_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (repo_full_name, pr_number)
);

CREATE INDEX idx_github_prs_state ON github_prs (state, github_updated_at DESC);
CREATE INDEX idx_github_prs_feedback ON github_prs (has_new_feedback, github_updated_at DESC);

-- ============================================================
-- 5. 复习卡片模块（Spaced Repetition）
-- ============================================================
CREATE TABLE review_cards (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_id          UUID NOT NULL REFERENCES kb_documents(id) ON DELETE CASCADE,
    chunk_id        UUID REFERENCES kb_chunks(id) ON DELETE SET NULL,
    heading_path    TEXT NOT NULL DEFAULT '',
    question        TEXT NOT NULL,
    answer          TEXT NOT NULL,
    hint            TEXT NOT NULL DEFAULT '',
    difficulty      VARCHAR(16) NOT NULL DEFAULT 'medium' -- easy | medium | hard
                    CHECK (difficulty IN ('easy','medium','hard')),
    tags            JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- 遗忘曲线字段（一期 1/3/7 天，预留 ease_factor 方便未来升级 SM-2/FSRS）
    mastery_state   VARCHAR(20) NOT NULL DEFAULT 'new'
                    CHECK (mastery_state IN ('new','learning','fading','mastered')),
    interval_days   INT NOT NULL DEFAULT 0,
    ease_factor     REAL NOT NULL DEFAULT 2.5,
    review_count    INT NOT NULL DEFAULT 0,
    next_review_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_reviewed_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_review_cards_due ON review_cards (next_review_at ASC);
CREATE INDEX idx_review_cards_doc_state ON review_cards (doc_id, mastery_state);

CREATE TABLE review_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    card_id         UUID NOT NULL REFERENCES review_cards(id) ON DELETE CASCADE,
    rating          VARCHAR(16) NOT NULL CHECK (rating IN ('forgot','vague','remembered')), -- 1/3/7 天
    interval_days   INT NOT NULL,
    retention_est   REAL NOT NULL DEFAULT 0,              -- 估算记忆保持率（供曲线展示）
    reviewed_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_review_logs_time ON review_logs (reviewed_at DESC);

-- ============================================================
-- 6. 异步任务与启动补偿记录（Job Runs）
-- ============================================================
CREATE TABLE job_runs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_type        VARCHAR(32) NOT NULL,                 -- pr.sync | report.weekly | kb.ingest | bookmark.enrich | ...
    dedupe_key      VARCHAR(128) NOT NULL DEFAULT '',     -- 防重 key，如 "report:2026-W52"
    status          VARCHAR(20) NOT NULL
                    CHECK (status IN ('queued','running','succeeded','failed')),
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_msg       TEXT NOT NULL DEFAULT '',
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_job_runs_type_created ON job_runs (job_type, created_at DESC);
```
