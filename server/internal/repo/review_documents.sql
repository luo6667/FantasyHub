DROP TABLE IF EXISTS review_logs, review_cards, kb_messages, kb_conversations, kb_chunks, kb_rss_feeds, kb_documents;
DROP EXTENSION IF EXISTS vector;
DELETE FROM job_runs WHERE job_type LIKE 'kb.%' OR job_type = 'review.extract';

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
