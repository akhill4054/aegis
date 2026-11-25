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


CREATE TABLE interaction_feedback (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    interaction_id UUID NOT NULL,
    user_ref TEXT NOT NULL,

    feedback TEXT NOT NULL
        CHECK (feedback IN ('UP', 'DOWN')),
    reason_code TEXT
        CHECK (
            reason_code IN (
                'INACCURATE',
                'INCOMPLETE',
                'IRRELEVANT',
                'UNHELPFUL',
                'UNSAFE',
                'OTHER'
            )
        ),
    comment TEXT
        CHECK (char_length(comment) <= 1000),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_interaction_feedback_interaction_id
        UNIQUE (interaction_id),
    CONSTRAINT fk_interaction_feedback_interaction_id
        FOREIGN KEY (interaction_id)
        REFERENCES audit_logs (interaction_id)
        ON DELETE CASCADE
);

CREATE INDEX idx_interaction_feedback_created_at
    ON interaction_feedback (created_at DESC);


CREATE TABLE documents (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    document_code TEXT NOT NULL UNIQUE,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


CREATE TABLE policy_chunks (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_id BIGINT NOT NULL,

    chunk_index INTEGER NOT NULL
        CHECK (chunk_index >= 0),

    content TEXT NOT NULL,
    embedding VECTOR(768) NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_policy_chunks_document_chunk_index
        UNIQUE (document_id, chunk_index),

    CONSTRAINT fk_policy_chunks_document_id
        FOREIGN KEY (document_id)
        REFERENCES documents (id)
        ON DELETE CASCADE
);

CREATE INDEX idx_policy_chunks_document_id
    ON policy_chunks (document_id);
