# /tarefa — despachante do fluxo ágil

Ponto de entrada único: **decide a faixa**, garante **issue** (sempre) sem duplicar, e prepara o trabalho.

Uso: `/tarefa <o que fazer>` — se vazio, perguntar o que é para fazer.

## 1. Classificar a faixa (julgamento do agente)

| Faixa | Quando | Ritual |
|------|--------|--------|
| **rápida** | `docs`/`chore`/`fix` trivial, 1 ficheiro, sem risco | issue leve + branch + `/entregar` num passo |
| **normal** | feature/fix comum | issue + branch + trabalho + `/entregar` |
| **cuidadosa** | segurança, rede/WG/firewall, migração, UI nova | issue completa (wireframe/riscos) + branch + review + `/entregar` |

Nunca commitar direto na `main` (hook + branch protection bloqueiam). A agilidade vem do porcelain, não de furar a proteção.

## 2. Dedup (obrigatório, inclui fechadas)

```bash
xg tarefa buscar "<termos do pedido>"        # abertas + fechadas
```

Se já existir issue **aberta** → reusar (não duplicar). Se houver **fechada** relacionada → ler antes para não regredir.

## 3. Criar issue + entrar na branch

```bash
# faixa rápida/normal (body leve)
xg tarefa nova "<tipo>: <resumo>" --objetivo "<1 frase>"     # cria + board Todo, imprime N

# faixa cuidadosa (body completo do template)
xg tarefa nova "<tipo>: <resumo>" --body-file /tmp/issue-body.md

xg tarefa branch <tipo>/<slug>                               # branch do default actualizado
xg tarefa init --issue N --faixa <faixa> --criterio "<aceite>"   # opcional: .tarefa/ guarda-rails
```

## 4. Trabalhar → entregar

- Comentar progresso na issue (`/anotar`).
- Mudou o escopo? `/replanear` **antes** de codificar.
- Terminou? `/entregar "<tipo>: título" "Closes #N\n\n…"`.

Skill: **tarefa** · entrega: **/entregar** · antigos: `/criar-task` `/ship-pr` `/land-pr` (stubs).
