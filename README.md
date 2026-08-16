# graph

Motor de workflow por grafos sobre ADK Go, expuesto por MCP.

Binario único, instalable con `go install github.com/ser356/graph/cmd/graph@latest`.

## CLI

```
graph init [dir]        genera workflow.yaml + SKILL.md + entrada MCP
graph init --dry-run    lista los ficheros que tocaría, sin escribir
graph check [dir]       sale con código 1 si el grafo derivó del repo
graph mcp [dir]         arranca el servidor MCP sobre ese repo
graph validate [dir]    valida el YAML y dibuja el grafo en texto
graph --version
```

## Formato del grafo

Ver `assets/workflow.default.yaml`.

## Diseño

- `internal/compile/` — YAML → `*workflow.Workflow` (ADK Go).
- `internal/nodes/`   — implementaciones de cada tipo de nodo.
- `internal/engine/`  — Start/Submit sobre el Workflow, persistencia SQLite.
- `internal/mcpsrv/`  — servidor MCP stdio.
- `internal/detect/`  — inspección determinista del repo (test cmd, CI).
- `internal/initcmd/` — escritura idempotente de ficheros.
- `internal/check/`   — informe de deriva.

## Persistencia

`.graph/workflow.yaml` se commitea. `.graph/sessions.db` no (va en `.gitignore`).
