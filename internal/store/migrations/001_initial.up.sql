CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE changes (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    pr_number       INTEGER NOT NULL,
    repo_owner      TEXT NOT NULL,
    repo_name       TEXT NOT NULL,
    head_sha        TEXT NOT NULL,
    base_branch     TEXT NOT NULL DEFAULT 'master',
    author          TEXT NOT NULL,
    affected_files  TEXT[] NOT NULL DEFAULT '{}',
    affected_targets TEXT[] NOT NULL DEFAULT '{}',
    submitted_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    priority        INTEGER NOT NULL DEFAULT 0,
    p_success       DOUBLE PRECISION NOT NULL DEFAULT 0.5,
    features        JSONB NOT NULL DEFAULT '{}',
    status          TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'building', 'committing', 'committed', 'rejected')),
    status_reason   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_changes_status ON changes(status);
CREATE INDEX idx_changes_submitted_at ON changes(submitted_at);
CREATE INDEX idx_changes_pr ON changes(repo_owner, repo_name, pr_number);
CREATE UNIQUE INDEX idx_changes_unique_pr ON changes(repo_owner, repo_name, pr_number)
    WHERE status IN ('pending', 'building', 'committing');

CREATE TABLE speculative_builds (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    spec_id         TEXT NOT NULL UNIQUE,
    change_ids      UUID[] NOT NULL,
    base_sha        TEXT NOT NULL,
    tc_build_id     TEXT,
    status          TEXT NOT NULL DEFAULT 'planned'
        CHECK (status IN ('planned', 'queued', 'running', 'success', 'failure', 'cancelled')),
    value           DOUBLE PRECISION NOT NULL DEFAULT 0,
    p_needed        DOUBLE PRECISION NOT NULL DEFAULT 0,
    triggered_at    TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_builds_status ON speculative_builds(status);
CREATE INDEX idx_builds_tc ON speculative_builds(tc_build_id);

CREATE TABLE epoch_state (
    id              INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    last_epoch_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    head_sha        TEXT NOT NULL DEFAULT '',
    active_spec_ids TEXT[] NOT NULL DEFAULT '{}',
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO epoch_state (head_sha) VALUES ('');

CREATE TABLE merge_history (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    change_id       UUID NOT NULL REFERENCES changes(id),
    pr_number       INTEGER NOT NULL,
    repo_owner      TEXT NOT NULL,
    repo_name       TEXT NOT NULL,
    author          TEXT NOT NULL,
    affected_files  TEXT[] NOT NULL DEFAULT '{}',
    affected_targets TEXT[] NOT NULL DEFAULT '{}',
    success         BOOLEAN NOT NULL,
    duration_ms     INTEGER,
    features        JSONB NOT NULL DEFAULT '{}',
    merged_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_history_author ON merge_history(author);
CREATE INDEX idx_history_merged_at ON merge_history(merged_at);

CREATE TABLE conflict_pairs (
    change_a_id     UUID NOT NULL REFERENCES changes(id),
    change_b_id     UUID NOT NULL REFERENCES changes(id),
    reason          TEXT NOT NULL,
    detected_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (change_a_id, change_b_id)
);

CREATE TABLE webhook_events (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    event_type      TEXT NOT NULL,
    delivery_id     TEXT NOT NULL UNIQUE,
    payload         JSONB NOT NULL,
    processed       BOOLEAN NOT NULL DEFAULT FALSE,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhooks_processed ON webhook_events(processed) WHERE NOT processed;
