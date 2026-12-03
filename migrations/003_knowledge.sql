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
    fts TSVECTOR GENERATED ALWAYS AS (
        setweight(to_tsvector('english', COALESCE(metadata->>'title', '')), 'A') ||
        setweight(to_tsvector('simple', COALESCE(metadata->>'policy_code', '')), 'A') ||
        setweight(to_tsvector('english', content), 'B')
    ) STORED,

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

CREATE INDEX IF NOT EXISTS idx_policy_chunks_fts
    ON policy_chunks USING GIN (fts);

CREATE INDEX IF NOT EXISTS idx_policy_chunks_embedding_hnsw
    ON policy_chunks USING hnsw (embedding vector_cosine_ops);
