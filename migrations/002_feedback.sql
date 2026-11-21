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
