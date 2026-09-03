---
name: mcp
description: Servidores MCP do codespace (think, memory, docs). Use list_mcp e call_mcp.
---

# MCP no XCODESPACES

1. `list_mcp`
2. `call_mcp` — `think` / `memory` / `docs` (stdio no container).

`docs.fetch_docs` só https allowlisted. Extra: `.cursor/mcp.json` + `python3` + `.cursor/mcp/*.py` (`call_mcp` pede Aplicar). Sem Mongo MCP.

MCP/`x-cli` (ex-`xc`) em erro ou sem a tool necessária: regra **`mcp-gap`** — issue em
`xcorp/xvpn` sem duplicar e esperar deploy. Não contornar.
