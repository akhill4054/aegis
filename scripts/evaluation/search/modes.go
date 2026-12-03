package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	searchmodels "aegis/internal/search/models"
)

// searchSemanticOnly runs the dense pgvector branch directly for baseline comparison
// without modifying the production repository implementation.
func searchSemanticOnly(
	ctx context.Context,
	pool *pgxpool.Pool,
	queryEmbedding []float64,
	maxDistance float64,
	opts searchmodels.SearchOptions,
) ([]searchResultOutput, error) {
	vectorLiteral := formatVector(queryEmbedding)

	conditions := []string{"c.embedding <=> $1::vector <= $2"}
	args := []any{vectorLiteral, maxDistance}

	if docCode := strings.TrimSpace(opts.DocumentCode); docCode != "" {
		args = append(args, docCode)
		conditions = append(conditions, fmt.Sprintf("d.document_code = $%d", len(args)))
	}
	if opts.DocumentID != nil {
		args = append(args, *opts.DocumentID)
		conditions = append(conditions, fmt.Sprintf("d.id = $%d", len(args)))
	}

	args = append(args, opts.TopK)
	limitPlaceholder := fmt.Sprintf("$%d", len(args))

	sqlQuery := fmt.Sprintf(`
		SELECT
			d.id,
			d.document_code,
			d.metadata,
			c.id,
			c.chunk_index,
			c.content,
			c.metadata,
			c.embedding <=> $1::vector AS distance
		FROM policy_chunks AS c
		JOIN documents AS d ON d.id = c.document_id
		WHERE %s
		ORDER BY distance ASC, c.chunk_index ASC
		LIMIT %s
	`, strings.Join(conditions, " AND "), limitPlaceholder)

	return queryRawSearchOutputs(ctx, pool, sqlQuery, args, false)
}

// searchKeywordOnly runs the PostgreSQL full-text search branch directly for baseline
// comparison without modifying the production repository implementation.
func searchKeywordOnly(
	ctx context.Context,
	pool *pgxpool.Pool,
	query string,
	opts searchmodels.SearchOptions,
) ([]searchResultOutput, error) {
	conditions := []string{"c.fts @@ websearch_to_tsquery('english', $1)"}
	args := []any{strings.TrimSpace(query)}

	if docCode := strings.TrimSpace(opts.DocumentCode); docCode != "" {
		args = append(args, docCode)
		conditions = append(conditions, fmt.Sprintf("d.document_code = $%d", len(args)))
	}
	if opts.DocumentID != nil {
		args = append(args, *opts.DocumentID)
		conditions = append(conditions, fmt.Sprintf("d.id = $%d", len(args)))
	}

	args = append(args, opts.TopK)
	limitPlaceholder := fmt.Sprintf("$%d", len(args))

	sqlQuery := fmt.Sprintf(`
		SELECT
			d.id,
			d.document_code,
			d.metadata,
			c.id,
			c.chunk_index,
			c.content,
			c.metadata,
			ts_rank_cd(c.fts, websearch_to_tsquery('english', $1)) AS keyword_score
		FROM policy_chunks AS c
		JOIN documents AS d ON d.id = c.document_id
		WHERE %s
		ORDER BY keyword_score DESC, c.chunk_index ASC
		LIMIT %s
	`, strings.Join(conditions, " AND "), limitPlaceholder)

	return queryRawSearchOutputs(ctx, pool, sqlQuery, args, true)
}

func queryRawSearchOutputs(
	ctx context.Context,
	pool *pgxpool.Pool,
	sqlQuery string,
	args []any,
	isKeyword bool,
) ([]searchResultOutput, error) {
	rows, err := pool.Query(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("query policy chunks: %w", err)
	}
	defer rows.Close()

	out := make([]searchResultOutput, 0)
	for rows.Next() {
		var (
			item         searchResultOutput
			rawDocMeta   []byte
			rawChunkMeta []byte
			score        float64
		)
		if err := rows.Scan(
			&item.DocumentID,
			&item.DocumentCode,
			&rawDocMeta,
			&item.ChunkID,
			&item.ChunkIndex,
			&item.Content,
			&rawChunkMeta,
			&score,
		); err != nil {
			return nil, fmt.Errorf("scan policy search result: %w", err)
		}

		item.DocumentMetadata, err = unmarshalMetadata(rawDocMeta)
		if err != nil {
			return nil, fmt.Errorf("unmarshal document metadata: %w", err)
		}
		item.Metadata, err = unmarshalMetadata(rawChunkMeta)
		if err != nil {
			return nil, fmt.Errorf("unmarshal chunk metadata: %w", err)
		}
		item.Title = stringFromMeta(item.Metadata, "title")
		item.PolicyCode = stringFromMeta(item.Metadata, "policy_code")
		if isKeyword {
			item.KeywordScore = score
		} else {
			item.Distance = score
		}

		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate policy search results: %w", err)
	}
	return out, nil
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

func mapSearchResults(results []searchmodels.PolicySearchResult) []searchResultOutput {
	out := make([]searchResultOutput, len(results))
	for i, res := range results {
		out[i] = searchResultOutput{
			DocumentID:       res.DocumentID,
			DocumentCode:     res.DocumentCode,
			DocumentMetadata: res.DocumentMetadata,
			ChunkID:          res.ChunkID,
			ChunkIndex:       res.ChunkIndex,
			Title:            stringFromMeta(res.Metadata, "title"),
			PolicyCode:       stringFromMeta(res.Metadata, "policy_code"),
			Content:          res.Content,
			Metadata:         res.Metadata,
			Distance:         res.Distance,
			RRFScore:         res.RRFScore,
		}
	}
	return out
}

func stringFromMeta(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	val, ok := meta[key].(string)
	if !ok {
		return ""
	}
	return val
}
