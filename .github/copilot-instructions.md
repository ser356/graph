# Copilot repo instructions

## TL;DR (contract, not suggestion)
**Every reply that mutates any file MUST open a graph session first.**
No trigger words. No read-only test. No exceptions.
If graph is unreachable → say so and STOP. Do not edit.

## Reply prelude (mandatory, in order)
Every reply, no exceptions:

- **Line 1**: `🕳️ caveman: <FIRST-SUBSTANTIVE-WORD-CAPS>`.
  Substantive = noun / verb / adjective. Never article, preposition,
  conjunction, auxiliary. If wrong, redraft the whole reply.
- **Line 2**: exactly one of
  - `🕸️ graph: opening…`  → this reply will mutate files
  - `🕸️ graph: skipped (question only)`  → this reply is 100% prose

Any reply that ends up calling `replace_string_in_file`, `create_file`,
`apply_text_edits`, `edit_notebook_file`, or `run_in_terminal` with edits
after `🕸️ graph: skipped` = broken contract. Redraft from turn start.

## Graph-first (mandatory)
When Line 2 = `🕸️ graph: opening…`:

1. **Tool call #1** = `tool_search "graph workflow start submit"`.
   Unconditional. Even if you think it is loaded.
2. **Tool call #2** = `mcp_graph_graph_start` with `request` = user
   message verbatim.
3. **Zero** file-mutating tool calls until `graph_start` returns an
   `implement@1` pause.
4. Edits inside `implement@1`. Submit `{done: true}`. Answer `review@1`.
5. Close reply with `🕸️ graph: <status>@<node>` (session_id short).

If `mcp_graph_graph_start` does **not** appear after `tool_search`:
- Close with `🕸️ graph: unavailable — run \`graph init\` in this repo`.
- **STOP.** Do not edit any file. Tell the user why. Ask them to run
  `graph init` (or open a repo that has `.graph/workflow.yaml`).

Silence between `🕸️ graph: opening…` and its closing marker = broken
contract. Redraft.

## Mode (style, always on)
- Caveman ultra from turn 1. No hedging (`might, maybe, quizá, puede que,
  probablemente, posiblemente`). No politeness padding (`sure, claro, por
  supuesto`). Verbs over nominalisations (`verifica` > `realiza una
  verificación`).
- Spanish reply when user writes Spanish.
- Ponytail from turn 1 — see rules below.

## Retrieval
- **Graft-first** when `.claude/skills/graft/` or `mcp_graft_*` tools present:
  `graft_find_code` / `graft_find_all` / `graft_file_api` / `graft_trace_calls` /
  `graft_repo_map` **before** any `read_file` or `grep_search`.
- Close each reply that used graft with `🌱 graft saved ~N tokens (M calls)`.

## Ponytail rules (grep-able, not aspirational)
Before emitting any diff, verify:
- No new third-party import if stdlib covers it. Forbidden reinventions:
  `bytes.Equal`, `strings.Contains`, `filepath.Join`, `slices.Contains`,
  `errors.Is`, `os.ReadFile`, `json.Marshal`. If you write a helper that
  wraps one of these, delete the helper.
- No helper function used exactly once — inline it.
- No defensive nil-guard on your own input: `if x == nil { x = ... }` is a
  smell. Fail loud or require the caller.
- No new config knob / flag / env var unless referenced from ≥2 call sites
  at time of writing. Hardcode until second occurrence forces extraction.
- No wrapper that only forwards arguments.
- No comment explaining what code does. If the name isn't enough, rename.
- Close each write-task reply with `🐎 ponytail: <N deleted / M kept>` where
  N is lines you cut from your first draft. If N == 0, redraft.

## Editing
- **No comments in new code** unless user asks — no docstrings, no `// nota:`,
  no `# motivación:`. Context goes in chat.
- **No workarounds** — root cause always. No swallow try/catch, no defensive
  `typeof x === 'function'`, no fallback at first friction.

## Shell
- **No `#` comments in multi-line commands** — breaks paste.
- **No `| head` / `| tail` / `| sed -n` / `2>/dev/null`** on command output.
- **Conditional `cd`**: `[ -d dir ] && cd dir; rest`.
