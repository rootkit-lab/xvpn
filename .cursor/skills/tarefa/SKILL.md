---
name: tarefa
description: Despachante do fluxo ágil pt-BR. Decide a faixa (rápida/normal/cuidadosa), garante issue XGIT sem duplicar (dedup em abertas+fechadas) e prepara branch, chamando o porcelain xg tarefa. Use ao iniciar qualquer trabalho não-trivial, quando o usuário pedir /tarefa, nova tarefa, ou disser o que fazer.
---

# tarefa — despachante do fluxo ágil

Núcleo em Go (`xg tarefa`); esta skill é só **julgamento**: qual faixa, dedup, quando parar para wireframe.

## Faixas (decisão do agente)

| Faixa | Quando | Ritual |
|------|--------|--------|
| **rápida** | `docs`/`chore`/`fix` trivial, 1 ficheiro | issue leve + branch + `/entregar` |
| **normal** | feature/fix comum | issue + branch + trabalho + `/entregar` |
| **cuidadosa** | segurança, WG/firewall/rede, migração, UI nova | issue completa (wireframe/riscos) + review + `/entregar` |

Issue é **sempre** obrigatória. Nunca commitar direto na `main` (hook + branch protection). A agilidade vem do porcelain.

## Passos

```bash
xg tarefa buscar "<termos>"                    # dedup abertas+fechadas (ler fechadas p/ não regredir)
xg tarefa nova "<tipo>: <resumo>" --objetivo "…"   # leve; ou --body-file /tmp/issue-body.md (cuidadosa)
xg tarefa branch <tipo>/<slug>                 # branch do default actualizado
xg tarefa init --issue N --faixa <faixa> --criterio "…"   # opcional: .tarefa/ guarda-rails
```

Faixa **cuidadosa** com UI: wireframe no body e **aguardar aprovação** antes de implementar (regra `xgit-issues`).

## Depois

`/anotar` (progresso) · `/replanear` (mudou escopo) · `/entregar` (fecha o ciclo).

Antigos (stubs): `/criar-task`, `xvpn-branch-task`, `start-task`.
