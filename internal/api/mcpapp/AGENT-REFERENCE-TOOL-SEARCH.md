# internal/api/mcpapp: direct tool listing

## Direct tool listing

Every tool this server serves is registered under its own name in `tools/list` with its own
input schema and `accountAnnotations` (`title`, `readOnlyHint`, `destructiveHint`). There is no
`find_tools` or `call_tool` meta-dispatcher: connector directories (including Anthropic's Claude
directory) review and sync the tools returned by `tools/list`, and directory policies reject
catch-all dispatchers that hide write operations behind a generic name. `taproot-cli` and the
npm `taproot-mcp` package already call tools by their own names, so direct listing keeps them
working unchanged.

Auto-apply tools are not served on the hosted MCP connector (`mcpAccountTools`): agent-initiated
application submission is gated behind a per-account switch and is not offered to directory
reviewers or directory users.

The experience-bank and tailored-CV tools (`experience_*`, `cv_*`;
`internal/api/handler/mcp_cv_tools.go`) run their route's contract handler under
`auth.AgentContext`: redacted `cv_get`, `cv_edit` behind the evidence wall, and `cv_tailor`
behind `requirePaidAI` plus its allowance check, so the connector is not a way around paying.
