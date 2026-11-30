ALTER TABLE policy_chunks
    ADD COLUMN IF NOT EXISTS fts TSVECTOR GENERATED ALWAYS AS (
        setweight(to_tsvector('english', COALESCE(metadata->>'title', '')), 'A') ||
        setweight(to_tsvector('simple', COALESCE(metadata->>'policy_code', '')), 'A') ||
        setweight(to_tsvector('english', content), 'B')
    ) STORED;

CREATE INDEX IF NOT EXISTS idx_policy_chunks_fts
    ON policy_chunks USING GIN (fts);

CREATE INDEX IF NOT EXISTS idx_policy_chunks_embedding_hnsw
    ON policy_chunks USING hnsw (embedding vector_cosine_ops);
