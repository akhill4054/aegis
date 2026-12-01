package tools

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"aegis/internal/search/models"
)

const (
	PolicySearchToolName = "search_policies"
	defaultPolicyTopK    = 5
)

// PolicySearcher performs semantic search over indexed banking policy chunks.
type PolicySearcher interface {
	SearchPolicies(ctx context.Context, query string, opts models.SearchOptions) ([]models.PolicySearchResult, error)
}

// SearchPoliciesArgs defines the input parameters for the search_policies tool.
type SearchPoliciesArgs struct {
	Query        string  `json:"query" jsonschema:"Natural language query describing the banking policy to retrieve."`
	DocumentCode *string `json:"document_code,omitempty" jsonschema:"Optional document code filter."`
	DocumentID   *int64  `json:"document_id,omitempty" jsonschema:"Optional document ID filter."`
}

// PolicySearchMetadata contains the minimal chunk metadata exposed to agents.
type PolicySearchMetadata struct {
	Headings any `json:"headings,omitempty"`
	Page     any `json:"page,omitempty"`
	Title    any `json:"title,omitempty"`
}

// PolicySearchResult defines the minimal policy search result returned by the search_policies tool.
type PolicySearchResult struct {
	Content      string               `json:"content"`
	Distance     float64              `json:"distance"`
	DocumentCode string               `json:"document_code"`
	Metadata     PolicySearchMetadata `json:"metadata"`
}

// SearchPoliciesOutput defines the structured output returned by the search_policies tool.
type SearchPoliciesOutput struct {
	Results []PolicySearchResult `json:"results"`
	Count   int                  `json:"count"`
}

// NewPolicySearchTool wraps searcher as an ADK function tool named "search_policies".
func NewPolicySearchTool(searcher PolicySearcher) (tool.Tool, error) {
	if searcher == nil {
		return nil, fmt.Errorf("policy searcher is required")
	}

	return functiontool.New(
		functiontool.Config{
			Name:        PolicySearchToolName,
			Description: "Search authoritative banking policies using semantic similarity. Optional document_code and document_id filters can be supplied independently. Each result includes content, distance, document_code, and minimal metadata (headings, page, title).",
		},
		func(ctx agent.Context, args SearchPoliciesArgs) (SearchPoliciesOutput, error) {
			var docCode string
			if args.DocumentCode != nil {
				docCode = *args.DocumentCode
			}

			slog.Debug(
				"Tool call",
				"tool", PolicySearchToolName,
				"query", args.Query,
				"document_code", args.DocumentCode,
				"document_id", args.DocumentID,
			)

			results, err := searcher.SearchPolicies(ctx, args.Query, models.SearchOptions{
				TopK:         defaultPolicyTopK,
				DocumentCode: docCode,
				DocumentID:   args.DocumentID,
			})
			if err != nil {
				return SearchPoliciesOutput{}, fmt.Errorf("search policies: %w", err)
			}

			minimal := make([]PolicySearchResult, len(results))
			for i, res := range results {
				minimal[i] = PolicySearchResult{
					Content:      res.Content,
					Distance:     res.Distance,
					DocumentCode: res.DocumentCode,
					Metadata: PolicySearchMetadata{
						Headings: res.Metadata["headings"],
						Page:     res.Metadata["page"],
						Title:    res.Metadata["title"],
					},
				}
			}

			return SearchPoliciesOutput{
				Results: minimal,
				Count:   len(minimal),
			}, nil
		},
	)
}
