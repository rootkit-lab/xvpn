---
name: tasks
description: >-
  Cria, consulta ou sincroniza issue XGIT da tarefa actual (objectivo, escopo,
  riscos, wireframe, como melhorar). Use ao iniciar tarefa, quando o usuário
  pedir alteração de escopo/refinar/mudar plano, actualizar task, ou checklist
  da branch. Sempre actualizar a issue quando o pedido mudar o trabalho.
---

# Issues XGIT (tarefa ↔ PR)

Toda tarefa não-trivial tem **issue no XGIT** (`xcorp/xvpn`). A issue é o contrato vivo do PR.

Template canónico: [`docs/templates/issue-body.md`](../../../docs/templates/issue-body.md) · fluxo: [`docs/XGIT-WORKFLOW.md`](../../../docs/XGIT-WORKFLOW.md).

## Regra de ouro — sincronizar sempre

| Situação do usuário | Acção do agente (antes de codificar) |
|---------------------|--------------------------------------|
| "muda", "altera", "refina", "adiciona", "remove do escopo" | `xg issue edit N --body-file` com body actualizado |
| **Início de implementação** | `update-issue.sh start N --assign <user>` → board **In Progress** |
| Progresso / commit entregue | **PR comment** (`xg pr comment`) com detalhe; na issue so checklist/`- [x]` + nota curta (#206) |
| Pedido vago — "como melhorar?" | `update-issue.sh melhorar N "…" "…"` com 1–3 quick wins |
| **Tarefa concluída (resultado)** | `/entregar --resultado-file` (ou `xg issue comment N`) posta o **resultado** na issue |
| Merge / critérios cumpridos | `update-issue.sh done N --close` → board **Done** + `xg issue close` |
| Nova tarefa | `xg issue create` com template completo + `--assignee` |

**Nunca** implemente sem sincronizar a issue (checklist/nota curta). Evite walls de Progress na issue — detalhe no PR (#206). **Nunca** deixe board desalinhado (Todo enquanto trabalha; Done só após aceite).

### Commits pequenos + travou → sub-issue

- **1 commit por item do checklist** da issue/PR — mantém o PR focado, evita scope creep.
- Travou muito num item? Pedir review, e avaliar **sub-issue/sub-branch** a partir da branch actual:

```bash
xg issue create --title "fix: <sub-item>" --parent N --labels fix   # sub-issue de #N
xg tarefa branch fix/<sub-slug>                                      # sub-branch
```

Fechado o sub-item, `push` e continuar a tarefa principal.

### Wiki (documentação)

Se a entrega afectar documentação de área/uso, actualizar a wiki na mesma tarefa:

```bash
xg wiki edit "<Página>" --body-file /tmp/wiki.md --message "wiki: <resumo>"
```

### Threat-intel (intel-feed)

Ao pedir **melhorias** / refinar escopo / catalogar vulns: consultar MCP
`intel-feed` (`https://intel-feed.container.ihuull.com/mcp`) via skill
`intel-feed` — `search_news` / `related_vulns` — **antes** de propor.
Resultados vazios: seguir sem inventar CVEs. **Erro/timeout persistente**
(após 1 retry): regra `mcp-gap` — issue em `xcorp/xvpn`, não fail-soft.

### Board Backlog (#1)

| Momento | Comando |
|---------|---------|
| Criar task | `xg project item add 1 --issue N --column Todo` |
| Começar trabalho | `update-issue.sh start N --assign rootkit` |
| Fechar entrega | `update-issue.sh done N --close` |

Colunas exactas: `Todo` · `In Progress` · `Done` (case-sensitive).

## Quando usar

1. Depois de `start-task` / `xvpn-branch-task`.
2. Quando o usuário pedir criar task, actualizar task, refinar escopo, ou checklist da PR.
3. **Imediatamente** quando o pedido alterar objectivo, escopo, riscos ou UI.
4. Antes de `ship-pr` — body da issue alinhado com o diff.

## O que o agente faz

1. Confirma branch ≠ `main`/`master`.
2. Identifica issue `#N` (branch, conversa, ou `xg issue list`).
3. Cria ou edita issue com **todas** as secções do template (wireframe = N/A se backend).
4. Secção **Como melhorar?** — **sempre** 1–3 bullets accionáveis para o utilizador continuar depressa.
5. PR com `Closes #N` · merge → `xg issue close N`.

## Template (resumo)

Ver ficheiro completo em `docs/templates/issue-body.md`. Secções obrigatórias:

| Secção | Quando |
|--------|--------|
| Objetivo | sempre |
| Contexto | sempre |
| Detalhes | ficheiros, decisões, comandos teste |
| Wireframe | UI/UX — layout funcional (header/sidebar/main/summary); senão `_N/A — sem UI_` |
| Validação do wireframe | UI — checkbox `[ ] Wireframe aprovado pelo utilizador` |
| Estados | tela (vazio/loading/erro/preenchido) |
| Rotas | UI/redesign — paths afectados |
| Escopo | checkboxes executáveis |
| Fora de escopo | evitar scope creep |
| Riscos | tabela impacto/mitigação (mín. 1 linha) |
| Critério de aceite | mensurável |
| Como melhorar? | **sempre** 1–3 quick wins |

### UI / redesign / console — padrão obrigatório

Ao criar ou refinar issues de **layout, console, wizard ou redesign**:

1. **Wireframe funcional** — ASCII box-drawing (preferido) ou mermaid mostrando regiões reais (não um rectângulo vazio).
2. **Estados** — tabela vazio / loading / erro / preenchido.
3. **Rotas** — tabela path → papel nesta issue.
4. **Como melhorar?** — 1–3 quick wins.
5. **Validação** — checkbox `Wireframe aprovado pelo utilizador`. O agente **não** implementa a etapa até ok no checkbox, chat ou comentário. Excepção: 1.ª etapa (P0) de épico com pedido explícito implementar+deploy — publicar wireframe, comentar pedindo review em paralelo, e seguir. Em P1+, wireframe da etapa tem de estar na issue antes do código.

Exemplo mínimo de chrome console:

```
┌─ Global header ─────────────────────────────────────────┐
│ [Logo] Services ▾  [Search]              Account ▾     │
├─ Service bar ───────────────────────────────────────────┤
│ ☰  Serviço > Secção                                     │
├────────────┬────────────────────────────┬───────────────┤
│ Service nav│ Main                       │ Summary       │
└────────────┴────────────────────────────┴───────────────┘
```

## Scripts

```bash
# Início (board In Progress + comment)
.cursor/skills/tasks/scripts/update-issue.sh start 12 --assign rootkit

# Progresso rápido (obrigatório durante implementação)
.cursor/skills/tasks/scripts/update-issue.sh comment 12 "## Feito\n- …"

# Reescrever body (mudança de escopo)
cp docs/templates/issue-body.md /tmp/issue-body.md  # editar
.cursor/skills/tasks/scripts/update-issue.sh body 12 /tmp/issue-body.md

# Fecho (board Done + close)
.cursor/skills/tasks/scripts/update-issue.sh done 12 --close

# Board manual
.cursor/skills/tasks/scripts/update-issue.sh board 12 "In Progress"
.cursor/skills/tasks/scripts/update-issue.sh assign 12 rootkit
```

## Discussions vs Issues (agente Cursor)

| Canal | Quando |
|-------|--------|
| `xg issue comment` (humano / tasks) | Progresso de **implementação** ligada à issue |
| `xg issue comment --cursor` | **Opinião/análise** Cursor na issue — skill `xgit-issues` |
| `xg discussion comment N --cursor` | Debate / opinião Cursor no fórum |

Antes de comentar numa discussion: `xg discussion view N`, ler participantes, responder de forma produtiva (ver `.cursor/rules/xgit-discussions.mdc` e skill `xgit-discussions`). Em issues: skill `xgit-issues`.

## Relação com outros arquivos

| Recurso | Papel |
|---|---|
| Issue XGIT | Trabalho **desta branch/PR** (fonte da verdade operacional) |
| Discussion XGIT | Debate / opinião Cursor (`--cursor`) |
| `ROADMAP.md` | Fases longo prazo |
| `PLAN.md` | Arquitectura |
| `docs/templates/issue-body.md` | Template copy-paste |
