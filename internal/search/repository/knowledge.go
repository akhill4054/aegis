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
	pool *pgxpool.Pool
}

// NewKnowledgeRepository creates a KnowledgeRepository backed by pool.
func NewKnowledgeRepository(pool *pgxpool.Pool) *KnowledgeRepository {
	return &KnowledgeRepository{pool: pool}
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
		vectorLiteral,            // $1
		strings.TrimSpace(query), // $2
		maxDistance,              // $3
		candidateLimit,           // $4
		opts.TopK,                // $5
		defaultRRFK,              // $6
		defaultSemanticWeight,    // $7
		defaultKeywordWeight,     // $8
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

	semanticConds := append([]string{"c.embedding <=> $1::vector <= $3"}, sharedFilters...)
	keywordConds := append([]string{"c.fts @@ websearch_to_tsquery('english', $2)"}, sharedFilters...)

	sqlQuery := fmt.Sprintf(`
		-- 1. Dense vector branch: rank top candidates by cosine distance within maxDistance ($3).
		WITH semantic AS (
			SELECT
				c.id,
				ROW_NUMBER() OVER (ORDER BY c.embedding <=> $1::vector ASC, c.chunk_index ASC) AS rank_ix
			FROM policy_chunks AS c
			JOIN documents AS d ON d.id = c.document_id
			WHERE %s
			ORDER BY c.embedding <=> $1::vector ASC, c.chunk_index ASC
			LIMIT $4
		),
		-- 2. Full-text branch: rank top candidates matching the english websearch query ($2) by cover density.
		keyword AS (
			SELECT
				c.id,
				ROW_NUMBER() OVER (ORDER BY ts_rank_cd(c.fts, websearch_to_tsquery('english', $2)) DESC, c.chunk_index ASC) AS rank_ix
			FROM policy_chunks AS c
			JOIN documents AS d ON d.id = c.document_id
			WHERE %s
			ORDER BY ts_rank_cd(c.fts, websearch_to_tsquery('english', $2)) DESC, c.chunk_index ASC
			LIMIT $4
		)
		-- 3. RRF fusion & hydration: union both candidate sets, compute weighted 1/(k + rank) score,
		--    join back to chunk/document rows to return full payload and true cosine distance.
		SELECT
			d.id,
			d.document_code,
			d.metadata,
			c.id,
			c.chunk_index,
			c.content,
			c.metadata,
			c.embedding <=> $1::vector AS distance,
			COALESCE(1.0::float8 / ($6::float8 + s.rank_ix), 0.0) * $7::float8 +
				COALESCE(1.0::float8 / ($6::float8 + k.rank_ix), 0.0) * $8::float8 AS rrf_score
		FROM semantic AS s
		FULL OUTER JOIN keyword AS k ON k.id = s.id
		JOIN policy_chunks AS c ON c.id = COALESCE(s.id, k.id)
		JOIN documents AS d ON d.id = c.document_id
		ORDER BY rrf_score DESC, distance ASC, c.chunk_index ASC
		LIMIT $5
	`, strings.Join(semanticConds, " AND "), strings.Join(keywordConds, " AND "))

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
