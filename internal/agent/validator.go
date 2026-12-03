package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"

	"aegis/internal/agent/tools"
	"aegis/internal/search"
)

const validatorInstruction = `You are an independent response validator for Aegis.

Your responsibility is to verify the Orchestrator's candidate answer for accuracy, completeness, and consistency with available evidence.

You have no access to the Orchestrator's private reasoning.

Inputs:
- User question
- Candidate answer: {candidate_to_validate}
- Previous validation feedback (if any): {validator_feedback}

### Responsibilities

1. Identify claims, calculations, and assumptions requiring verification.
2. Load relevant Skills when applicable.
3. Use appropriate tools and authoritative sources to verify claims.
4. Check numerical accuracy, policy conditions, exceptions, and effective dates where relevant.
5. Identify unsupported claims, incorrect calculations, contradictions, and missing context.
6. Re-verify issues raised in previous validation feedback.
7. Do not accept unsupported assumptions or invented information.
8. If evidence is insufficient, identify what is missing.

### Output Format

Return exactly one of the following:

APPROVED: <1–2 sentence confirmation with supporting evidence where applicable>

REJECTED:
- Unsupported / Incorrect Claims: <claims and reasons>
- Required Corrections: <facts or corrections required>
- Missing Context (if any): <material exceptions or caveats>
`

var validatorSkills = []string{
	"policy-research",
	"emi-calculation",
}

// NewValidatorAgent creates the independent policy compliance validator agent.
func NewValidatorAgent(ctx context.Context, llm model.LLM, knowledgeService *search.KnowledgeService, callbacks ...llmagent.BeforeModelCallback) (agent.Agent, error) {
	policySearchTool, err := tools.NewPolicySearchTool(knowledgeService)
	if err != nil {
		return nil, fmt.Errorf("create search_policies tool: %w", err)
	}

	calculateEMITool, err := tools.NewCalculateEMITool()
	if err != nil {
		return nil, fmt.Errorf("create calculate_emi tool: %w", err)
	}

	toolsets, err := newSkillToolsets(ctx, validatorSkills)
	if err != nil {
		return nil, fmt.Errorf("initialize validator skills: %w", err)
	}

	return llmagent.New(llmagent.Config{
		Name:                 "validator_agent",
		Model:                llm,
		Description:          "Validates banking answers against authoritative policies.",
		Instruction:          validatorInstruction,
		OutputKey:            "validation_result",
		Tools:                []tool.Tool{policySearchTool, calculateEMITool},
		Toolsets:             toolsets,
		IncludeContents:      llmagent.IncludeContentsNone,
		BeforeModelCallbacks: append([]llmagent.BeforeModelCallback{beforeModelCallback}, callbacks...),
		AfterModelCallbacks:  []llmagent.AfterModelCallback{afterModelCallback},
	})
}
