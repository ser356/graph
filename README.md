# graph

Motor de workflow por grafos sobre ADK Go, expuesto por MCP.

Binario único, instalable con `go install github.com/ser356/graph/cmd/graph@latest`.

## CLI

```
graph init [dir] [--dry-run] [--force]
                        genera .graph/workflow.yaml, .github/skills/graph-workflow/SKILL.md,
                        fusiona la entrada `servers.graph` en .vscode/mcp.json y añade
                        .graph/sessions.db a .gitignore. --dry-run lista sin escribir;
                        --force sobreescribe workflow.yaml existente.
graph check [dir]       sale con código 1 si el grafo derivó del repo
graph mcp [dir]         arranca el servidor MCP stdio sobre ese repo
graph validate [dir]    compila .graph/workflow.yaml e imprime nodes/edges/attempts
graph --version         (también: graph -v, graph version)
```

## Formato del grafo

Ver `assets/workflow.default.yaml`. El fichero se ubica en `.graph/workflow.yaml`
del repo destino.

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
