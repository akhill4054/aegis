CREATE TABLE audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    interaction_id UUID NOT NULL,
    session_id TEXT,
    user_ref TEXT,

    execution_status TEXT NOT NULL DEFAULT 'STARTED'
        CHECK (execution_status IN ('STARTED', 'SUCCEEDED', 'FAILED')),

    raw_prompt TEXT,
    sanitized_prompt TEXT,
    sanitized_response TEXT,
    raw_response TEXT,

    validator_decision TEXT
        CHECK (validator_decision IN ('APPROVED', 'REJECTED')),

    retry_count SMALLINT NOT NULL DEFAULT 0
        CHECK (retry_count IN (0, 1)),

    latency_ms INTEGER
        CHECK (latency_ms >= 0),
    stage_latencies_ms JSONB,

    error_stage TEXT,
    error_code TEXT,
    error_type TEXT,
    error_message TEXT,

    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_audit_logs_interaction_id UNIQUE (interaction_id)
);

CREATE INDEX idx_audit_created_at
    ON audit_logs (created_at DESC);

CREATE INDEX idx_audit_status_created_at
    ON audit_logs (execution_status, created_at DESC);
