-- Keep this bootstrap schema in sync with docs/02-database-schema.md.
BEGIN;

-- 扩展
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ============================================================
-- 1. 收藏模块（Bookmarks）
-- ============================================================
CREATE TABLE bookmark_tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE bookmark_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purpose TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    icon TEXT NOT NULL,
    position INTEGER NOT NULL
);

INSERT INTO bookmark_categories (purpose, name, icon, position) VALUES
    ('learn', '想学', 'book', 0),
    ('use', '想用', 'rocket', 1),
    ('reference', '参考', 'bookmark', 2),
    ('interview', '面试', 'briefcase', 3),
    ('inspire', '灵感', 'lightbulb', 4),
    ('tool', '工具', 'wrench', 5);

CREATE TABLE bookmarks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    url             TEXT NOT NULL,
    url_hash        CHAR(64) NOT NULL UNIQUE,           -- SHA256(normalized_url) 去重
    title           TEXT NOT NULL DEFAULT '',
    domain          TEXT NOT NULL DEFAULT '',
    purpose         TEXT NOT NULL REFERENCES bookmark_categories (purpose),
    ai_suggested_purpose VARCHAR(20),                   -- AI 建议用途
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
CREATE TABLE review_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    categories JSONB NOT NULL DEFAULT '[]'::jsonb,
    source_type TEXT NOT NULL CHECK (source_type IN ('markdown','pdf')),
    file_path TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','parsing','ready','failed')),
    error_msg TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE review_chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_id UUID NOT NULL REFERENCES review_documents(id) ON DELETE CASCADE,
    chunk_index INT NOT NULL,
    heading_path TEXT NOT NULL DEFAULT '',
    page_no INT,
    content TEXT NOT NULL,
    UNIQUE (doc_id, chunk_index)
);

CREATE TABLE review_cards (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_id          UUID NOT NULL REFERENCES review_documents(id) ON DELETE CASCADE,
    chunk_id        UUID REFERENCES review_chunks(id) ON DELETE SET NULL,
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
    job_type        VARCHAR(32) NOT NULL,                 -- pr.sync | report.weekly | review.import | bookmark.enrich | ...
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

COMMIT;
