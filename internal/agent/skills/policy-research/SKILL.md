---
name: policy-research
description: Research and verify banking policies, regulations, customer rights, and institutional procedures using policy search evidence with strict citations.
---

# Policy Research

Use this workflow when answering questions about banking policies, regulations, customer rights, or institutional procedures.

## Workflow

1. Understand the user's question and identify the policy information needed.
2. Use the existing policy search capability to retrieve relevant chunks.
3. Examine the retrieved content and its source metadata.
4. Determine whether the retrieved evidence sufficiently answers the question.
5. If evidence is incomplete, refine the search query and retrieve additional evidence where appropriate.
6. Base the answer strictly on retrieved policy content.
7. Cite relevant source documents and page numbers.
8. If evidence is insufficient, ambiguous, or conflicting, explicitly communicate the limitation rather than inventing an answer.

## Response guidelines

- Answer the specific question rather than dumping retrieved chunks.
- Preserve important conditions, exceptions, and qualifications from the source.
- Do not infer policy provisions that are not supported by retrieved evidence.
- Include document identifiers and page references for traceability.
- Distinguish between what the source explicitly states and what remains unclear.

### 2. ADK integration

- Inspect the existing agent initialization and current ADK Go version.
- Use ADK Go's `skilltoolset` package and filesystem skill source.
- Register the SkillToolset with the existing agent.
- Preserve all existing agent tools, sub-agents, instructions, and orchestration.
- Keep the existing policy search implementation unchanged.
- Ensure the skill directory is accessible in both local execution and deployed environments. Avoid fragile working-directory assumptions.

### 3. Constraints

- Do not create additional Skills yet.
- Do not move existing instructions wholesale into the Skill.
- Do not change the existing multi-agent workflow.
- Do not modify search, embedding, database, API, or evaluation implementations.
- Do not introduce unnecessary abstractions or dependencies.
- Do not add or run tests.
- Do not commit changes.

Report the files created or modified and explain how the agent discovers and loads the Skill.
