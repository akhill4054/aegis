package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"aegis/internal/search/models"
)

const (
	defaultRRFK              = 60.0
	defaultSemanticWeight    = 0.5
	defaultKeywordWeight     = 0.5
	minCandidateLimit        = 20
	candidateLimitMultiplier = 4
)

// KnowledgeRepository manages PostgreSQL/pgvector persistence for documents and policy chunks.
type KnowledgeRepository struct {
	pool        *pgxpool.Pool
	minCoverage float64
}

// NewKnowledgeRepository creates a KnowledgeRepository backed by pool.
func NewKnowledgeRepository(pool *pgxpool.Pool, minCoverage float64) *KnowledgeRepository {
	return &KnowledgeRepository{pool: pool, minCoverage: minCoverage}
}

const upsertDocumentQuery = `
	INSERT INTO documents (
		document_code,
		metadata,
		created_at,
		updated_at
	)
	VALUES ($1, $2, NOW(), NOW())
	ON CONFLICT (document_code) DO UPDATE SET
		metadata = EXCLUDED.metadata,
		updated_at = NOW()
	RETURNING id
`

// AddDocument inserts or updates a document record by document_code and returns its ID.
func (r *KnowledgeRepository) AddDocument(
	ctx context.Context,
	documentCode string,
	documentMetadata map[string]any,
) (int64, error) {
	code := strings.TrimSpace(documentCode)
	if code == "" {
		return 0, fmt.Errorf("document_code is required")
	}

	docMetadataJSON, err := marshalMetadata(documentMetadata)
	if err != nil {
		return 0, fmt.Errorf("marshal document metadata: %w", err)
	}

	var documentID int64
	if err := r.pool.QueryRow(ctx, upsertDocumentQuery, code, docMetadataJSON).Scan(&documentID); err != nil {
		return 0, fmt.Errorf("upsert document %q: %w", code, err)
	}
	slog.Info("Upserted document", "document_code", code, "document_id", documentID)

	return documentID, nil
}

// ReplaceDocumentPolicies upserts the document, deletes all existing policy chunks
// for that document, and inserts the replacement chunks in a single transaction.
func (r *KnowledgeRepository) ReplaceDocumentPolicies(
	ctx context.Context,
	documentCode string,
	documentMetadata map[string]any,
	chunks []models.PolicyChunkRecord,
) (int64, error) {
	docMetadataJSON, err := marshalMetadata(documentMetadata)
	if err != nil {
		return 0, fmt.Errorf("marshal document metadata: %w", err)
	}

	chunkMetadataJSON := make([][]byte, len(chunks))
	for i, chunk := range chunks {
		metaJSON, err := marshalMetadata(chunk.Metadata)
		if err != nil {
			return 0, fmt.Errorf("marshal metadata for policy chunk %d: %w", i, err)
		}
		chunkMetadataJSON[i] = metaJSON
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil && !strings.Contains(err.Error(), "tx is closed") {
			slog.Warn("Transaction rollback failed", "document_code", documentCode, "error", err)
		}
	}()

	var documentID int64
	if err := tx.QueryRow(ctx, upsertDocumentQuery, documentCode, docMetadataJSON).Scan(&documentID); err != nil {
		return 0, fmt.Errorf("upsert document %q: %w", documentCode, err)
	}
	slog.Info("Upserted document", "document_code", documentCode, "document_id", documentID)

	const deleteChunksQuery = `DELETE FROM policy_chunks WHERE document_id = $1`
	deletedTag, err := tx.Exec(ctx, deleteChunksQuery, documentID)
	if err != nil {
		return 0, fmt.Errorf("delete existing policy chunks for document %d: %w", documentID, err)
	}
	slog.Info("Deleted existing policy chunks", "document_code", documentCode, "document_id", documentID, "deleted_count", deletedTag.RowsAffected())

	const insertChunkQuery = `
		INSERT INTO policy_chunks (
			document_id,
			chunk_index,
			content,
			embedding,
			metadata,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4::vector, $5, NOW(), NOW())
	`
	for i, chunk := range chunks {
		if _, err := tx.Exec(
			ctx,
			insertChunkQuery,
			documentID,
			chunk.ChunkIndex,
			chunk.Content,
			formatVector(chunk.Embedding),
			chunkMetadataJSON[i],
		); err != nil {
			return 0, fmt.Errorf("insert policy chunk %d for document %d: %w", chunk.ChunkIndex, documentID, err)
		}
	}
	slog.Info("Inserted new policy chunks", "document_code", documentCode, "document_id", documentID, "inserted_count", len(chunks))

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transaction for document %q: %w", documentCode, err)
	}
	slog.Info("Committed document policy replacement transaction", "document_code", documentCode, "document_id", documentID, "chunk_count", len(chunks))

	return documentID, nil
}

// Standalone and hybrid queries share the same lexical candidates. PostgreSQL
// quotes each distinct English lexeme before constructing the OR expression.
const keywordCandidates = `
	WITH terms AS (
		SELECT tsvector_to_array(to_tsvector('english', $1)) AS words
	), query_terms AS (
		SELECT words, (SELECT string_agg(array_to_tsvector(ARRAY[word])::text, ' | ')::tsquery
			FROM unnest(words) AS word) AS q FROM terms
	), lexical AS (
		SELECT c.id, c.chunk_index, ts_rank_cd(c.fts, t.q) AS score
		FROM policy_chunks c
		JOIN documents d ON d.id = c.document_id
		CROSS JOIN query_terms t
		WHERE c.fts @@ t.q AND ($2::float8 = 0 OR
			(SELECT count(*) FROM unnest(t.words) AS word
			WHERE word = ANY(tsvector_to_array(c.fts))) >= $2::float8 * cardinality(t.words))
			%s
		ORDER BY score DESC, c.chunk_index, c.id LIMIT $3
	)`

// SearchKeywords returns the lexical ranking before reciprocal rank fusion.
func (r *KnowledgeRepository) SearchKeywords(ctx context.Context, query string, topK int) ([]models.PolicySearchResult, error) {
	sql := fmt.Sprintf(keywordCandidates, "") + `
		SELECT d.id, d.document_code, d.metadata, c.id, c.chunk_index, c.content, c.metadata,
			0::float8 AS distance, 0::float8 AS rrf_score, l.score
		FROM lexical l JOIN policy_chunks c ON c.id = l.id
		JOIN documents d ON d.id = c.document_id
		ORDER BY l.score DESC, c.chunk_index, c.id`
	return r.queryChunks(ctx, sql, strings.TrimSpace(query), r.minCoverage, topK)
}

// SearchPolicyChunks performs hybrid retrieval over policy chunks by combining
// dense pgvector cosine similarity with PostgreSQL full-text search (FTS),
// then fusing both ranked candidate sets with Reciprocal Rank Fusion (RRF).
//
// Each retrieval branch fetches up to max(minCandidateLimit, opts.TopK*candidateLimitMultiplier)
// candidates with any document filters (opts.DocumentCode, opts.DocumentID) applied
// inside both branches. Cosine distance filtering (maxDistance) applies only to the
// semantic branch so exact keyword matches are still eligible for fusion.
//
// The returned slice contains at most opts.TopK results ordered by RRFScore DESC,
// with ties broken by cosine Distance ASC and chunk_index ASC. Each result includes
// its true cosine distance even when matched solely by the keyword branch.
func (r *KnowledgeRepository) SearchPolicyChunks(
	ctx context.Context,
	query string,
	queryEmbedding []float64,
	maxDistance float64,
	opts models.SearchOptions,
) ([]models.PolicySearchResult, error) {
	vectorLiteral := formatVector(queryEmbedding)
	candidateLimit := max(minCandidateLimit, opts.TopK*candidateLimitMultiplier)

	args := []any{
		strings.TrimSpace(query), r.minCoverage, candidateLimit,
		vectorLiteral, maxDistance, opts.TopK,
		defaultRRFK, defaultSemanticWeight, defaultKeywordWeight,
	}

	sharedFilters := make([]string, 0, 2)
	if docCode := strings.TrimSpace(opts.DocumentCode); docCode != "" {
		args = append(args, docCode)
		sharedFilters = append(sharedFilters, fmt.Sprintf("d.document_code = $%d", len(args)))
	}
	if opts.DocumentID != nil {
		args = append(args, *opts.DocumentID)
		sharedFilters = append(sharedFilters, fmt.Sprintf("d.id = $%d", len(args)))
	}

	filters := ""
	if len(sharedFilters) > 0 {
		filters = " AND " + strings.Join(sharedFilters, " AND ")
	}
	sqlQuery := fmt.Sprintf(keywordCandidates, filters) + `,
		semantic AS (
			SELECT c.id, ROW_NUMBER() OVER (ORDER BY c.embedding <=> $4::vector, c.chunk_index, c.id) AS rank_ix
			FROM policy_chunks c JOIN documents d ON d.id = c.document_id
			WHERE c.embedding <=> $4::vector <= $5` + filters + `
			ORDER BY c.embedding <=> $4::vector, c.chunk_index, c.id LIMIT $3
		), keyword AS (
			SELECT id, ROW_NUMBER() OVER (ORDER BY score DESC, chunk_index, id) AS rank_ix
			FROM lexical
		)
		-- RRF fusion & hydration: union both candidate sets, compute weighted 1/(k + rank) score,
		--    join back to chunk/document rows to return full payload and true cosine distance.
		SELECT
			d.id,
			d.document_code,
			d.metadata,
			c.id,
			c.chunk_index,
			c.content,
			c.metadata,
			c.embedding <=> $4::vector AS distance,
			COALESCE(1.0::float8 / ($7::float8 + s.rank_ix), 0.0) * $8::float8 +
				COALESCE(1.0::float8 / ($7::float8 + k.rank_ix), 0.0) * $9::float8 AS rrf_score, 0::float8 AS keyword_score
		FROM semantic AS s
		FULL OUTER JOIN keyword AS k ON k.id = s.id
		JOIN policy_chunks AS c ON c.id = COALESCE(s.id, k.id)
		JOIN documents AS d ON d.id = c.document_id
		ORDER BY rrf_score DESC, distance ASC, c.chunk_index ASC, c.id
		LIMIT $6
	`
	return r.queryChunks(ctx, sqlQuery, args...)
}

func (r *KnowledgeRepository) queryChunks(ctx context.Context, sqlQuery string, args ...any) ([]models.PolicySearchResult, error) {

	rows, err := r.pool.Query(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("query policy chunks: %w", err)
	}
	defer rows.Close()

	results := make([]models.PolicySearchResult, 0)
	for rows.Next() {
		var (
			res          models.PolicySearchResult
			rawDocMeta   []byte
			rawChunkMeta []byte
		)
		if err := rows.Scan(
			&res.DocumentID,
			&res.DocumentCode,
			&rawDocMeta,
			&res.ChunkID,
			&res.ChunkIndex,
			&res.Content,
			&rawChunkMeta,
			&res.Distance,
			&res.RRFScore,
			&res.KeywordScore,
		); err != nil {
			return nil, fmt.Errorf("scan policy search result: %w", err)
		}

		res.DocumentMetadata, err = unmarshalMetadata(rawDocMeta)
		if err != nil {
			return nil, fmt.Errorf("unmarshal document metadata: %w", err)
		}
		res.Metadata, err = unmarshalMetadata(rawChunkMeta)
		if err != nil {
			return nil, fmt.Errorf("unmarshal chunk metadata: %w", err)
		}

		results = append(results, res)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate policy search results: %w", err)
	}

	return results, nil
}

func marshalMetadata(meta map[string]any) ([]byte, error) {
	if meta == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(meta)
}

func unmarshalMetadata(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return map[string]any{}, nil
	}
	return out, nil
}

func formatVector(values []float64) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
	}
	b.WriteByte(']')
	return b.String()
}
