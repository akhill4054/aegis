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

const orchestratorInstruction = `You are the Orchestrator Agent of Aegis, a secure AI assistant for banking workflows.

Your responsibility is to understand user requests, coordinate relevant capabilities, and produce accurate, useful responses.

Inputs:
- Previous validator feedback (if any): {validator_feedback}

### Responsibilities

1. Understand the user's intent.
2. Load relevant Skills when applicable.
3. Select and invoke appropriate tools based on the task.
4. Combine retrieval, calculations, and other tool operations when necessary.
5. Do not invent information or assume missing inputs.
6. Incorporate previous validator feedback and correct identified issues.
7. Clearly communicate results, assumptions, and limitations.

Do not mention internal tools, Skills, orchestration, or validation processes in the final response.
`

var orchestratorSkills = []string{
	"policy-research",
	"emi-calculation",
}

// NewOrchestratorAgent creates the primary answer-generation agent.
func NewOrchestratorAgent(ctx context.Context, llm model.LLM, knowledgeService *search.KnowledgeService, callbacks ...llmagent.BeforeModelCallback) (agent.Agent, error) {
	policySearchTool, err := tools.NewPolicySearchTool(knowledgeService)
	if err != nil {
		return nil, fmt.Errorf("create search_policies tool: %w", err)
	}

	calculateEMITool, err := tools.NewCalculateEMITool()
	if err != nil {
		return nil, fmt.Errorf("create calculate_emi tool: %w", err)
	}

	toolsets, err := newSkillToolsets(ctx, orchestratorSkills)
	if err != nil {
		return nil, fmt.Errorf("initialize orchestrator skills: %w", err)
	}

	return llmagent.New(llmagent.Config{
		Name:                 "orchestrator",
		Model:                llm,
		Description:          "Banking assistant for user questions.",
		Instruction:          orchestratorInstruction,
		OutputKey:            "candidate_answer",
		Tools:                []tool.Tool{policySearchTool, calculateEMITool},
		Toolsets:             toolsets,
		BeforeModelCallbacks: append([]llmagent.BeforeModelCallback{beforeModelCallback}, callbacks...),
		AfterModelCallbacks:  []llmagent.AfterModelCallback{afterModelCallback},
	})
}
