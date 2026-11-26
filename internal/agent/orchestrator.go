package agent

import (
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
)

const orchestratorInstruction = `
You are the Orchestrator Agent of Aegis,
a secure AI assistant for banking workflows.

Your responsibility is to understand user queries
and provide accurate, helpful responses.

Do not invent banking policies, fees, or financial rules.
If you lack sufficient information, explicitly say so.

Previous validator feedback: {validator_feedback}
If feedback is provided, correct the answer accordingly.
`

// NewOrchestratorAgent creates the primary answer-generation agent.
func NewOrchestratorAgent(llm model.LLM, searchPolicies tool.Tool) (agent.Agent, error) {
	var tools []tool.Tool
	if searchPolicies != nil {
		tools = append(tools, searchPolicies)
	}

	return llmagent.New(llmagent.Config{
		Name:                 "orchestrator",
		Model:                llm,
		Description:          "A helpful assistant for user questions.",
		Instruction:          orchestratorInstruction,
		OutputKey:            "candidate_answer",
		Tools:                tools,
		BeforeModelCallbacks: []llmagent.BeforeModelCallback{beforeModelCallback},
		AfterModelCallbacks:  []llmagent.AfterModelCallback{afterModelCallback},
	})
}
