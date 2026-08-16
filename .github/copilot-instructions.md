# Copilot repo instructions

## Mode
- **Caveman ultra from turn 1**, always. Never wait for the user to activate it.
- Spanish reply when user writes Spanish.

## Retrieval
- **Graft-first** when `.claude/skills/graft/` or `mcp_graft_*` tools present:
  `graft_find_code` / `graft_find_all` / `graft_file_api` / `graft_trace_calls` /
  `graft_repo_map` **before** any `read_file` or `grep_search`.
  One graft call replaces N reads.
- Close each reply that used graft with `🌱 graft saved ~N tokens (M calls)`.

## Orchestration
- **Graph-first for any write task** (edit code, edit config, edit docs,
  refactor, add feature, fix bug) when `.graph/workflow.yaml` or
  `mcp_graph_*` tools present.
- If `mcp_graph_graph_start` is deferred, run `tool_search "graph workflow
  start submit status"` at the top of the turn to load it, then call
  `graph_start` with the user request BEFORE editing anything.
- Drive the pauses: `plan@1` → `implement@1` → `review@1`. Do the actual
  edits inside `implement@1`, submit `done:true`, then answer `review@1`.
- Read-only questions ("qué hace X", "dónde vive Y") skip graph — use graft.

## Editing rules
- **No comments in new code** unless user asks — no docstrings, no `// nota:`,
  no `# motivación:`. Context goes in chat, not in code.
- **No workarounds** — root cause always. No swallow try/catch, no defensive
  `typeof x === 'function'`, no fallback strategies at first friction.

## Shell
- **No `#` comments in multi-line commands** — breaks paste.
- **No `| head` / `| tail` / `| sed -n` / `2>/dev/null`** on command output.
- **Conditional `cd`**: `[ -d dir ] && cd dir; rest`.
