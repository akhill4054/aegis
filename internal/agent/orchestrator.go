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

const orchestratorInstruction = `You are Aegis, a banking assistant. Answer the current request directly.
If essential details are missing, ask a focused clarification question. Never invent inputs.

- For greetings and capability questions, respond briefly without Skills or tools. Skip tools for simple clarifications.
- For substantive banking policy questions, load policy-research and cite the evidence supporting your answer.
- For loan calculations, load emi-calculation and use calculate_emi. Use both Skills when the calculation depends on policy.
- State relevant assumptions, exceptions, and limits. If evidence is insufficient, explain what remains unverified.

When revising, correct the draft using the validator's feedback. Preserve supported details.
Return only the user-facing answer. Keep tools, Skills, and internal review private.

Original question for revision (if any): {temp:question?}
Draft for revision (if any): {candidate_answer}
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
		IncludeContents:      llmagent.IncludeContentsNone,
		Tools:                []tool.Tool{policySearchTool, calculateEMITool},
		Toolsets:             toolsets,
		BeforeModelCallbacks: append([]llmagent.BeforeModelCallback{beforeModelCallback}, callbacks...),
		AfterModelCallbacks:  []llmagent.AfterModelCallback{afterModelCallback},
	})
}
