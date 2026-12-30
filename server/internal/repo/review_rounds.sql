CREATE TABLE IF NOT EXISTS review_rounds (
    id uuid PRIMARY KEY,
    expires_at timestamptz NOT NULL,
    filter text NOT NULL,
    categories jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_review_rounds_expiry ON review_rounds (expires_at);

CREATE TABLE IF NOT EXISTS review_round_entries (
    round_id uuid NOT NULL REFERENCES review_rounds(id) ON DELETE CASCADE,
    position bigint NOT NULL,
    card_id uuid NOT NULL REFERENCES review_cards(id) ON DELETE CASCADE,
    consumed boolean NOT NULL DEFAULT false,
    PRIMARY KEY (round_id, position),
    UNIQUE (round_id, card_id)
);
CREATE INDEX IF NOT EXISTS idx_review_round_entries_card ON review_round_entries (card_id);
CREATE INDEX IF NOT EXISTS idx_review_round_entries_active ON review_round_entries (round_id, position) WHERE NOT consumed;
