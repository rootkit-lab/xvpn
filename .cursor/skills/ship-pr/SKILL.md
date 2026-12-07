---
name: ship-pr
description: Envia (push) a branch de trabalho atual, roda o checklist pré-PR do CONTRIBUTING.md como lembrete, e abre o Pull Request no XGIT via xg (ou gh só se o remoto ainda for GitHub). Use quando o trabalho de uma branch feat/fix/chore/security/docs estiver pronto para revisão/merge. Como o repositório só permite squash merge, o título do PR vira o commit final na main e precisa seguir Conventional Commits.
---

# Abrir o Pull Request (ship-pr)

Fecha o ciclo iniciado com a skill `start-task`: envia a branch, lembra do checklist do [`CONTRIBUTING.md`](../../../CONTRIBUTING.md#antes-de-abrir-pr--finalizar-uma-tarefa) e abre o PR.

**Forge canônico = XGIT** (`xg pr create`). Preferir `xg`; scripts legados com `gh` só se o remoto ainda for GitHub. Releases: GraphQL 69.4 **feito** (skill `xgit-github-graphql`); se `release-please` não abrir PR, checar runner + `GITHUB_GRAPHQL_URL`.

## Pré-requisito importante: título do PR = commit final

Este repositório só permite **squash merge**. Isso significa que **o título do PR, não os commits individuais da branch, é o que vira a mensagem do commit em `main`** — e é esse commit que o `release-please` analisa para a próxima versão. Portanto:

- O título do PR **precisa** seguir [Conventional Commits](https://www.conventionalcommits.org/): `<tipo>(<escopo opcional>): <descrição no imperativo>`.
- Use `!` depois do tipo/escopo (ex.: `feat(client)!: ...`) se a mudança for *breaking*.

## Uso

```bash
.cursor/skills/ship-pr/scripts/ship-pr.sh "<tipo>(<escopo>): <título Conventional Commits>" ["<corpo opcional do PR>"]
```

Exemplo:

```bash
.cursor/skills/ship-pr/scripts/ship-pr.sh "feat(server): adiciona endpoint de enrollment de dispositivos"
```

## O que o script faz

1. Confirma que você não está em `main`/`master` (se estiver, aborta — use `start-task` primeiro).
2. Confirma que não há mudanças não commitadas (se houver, aborta).
3. Imprime o checklist pré-PR do `CONTRIBUTING.md` na tela como lembrete manual — **o agente/você deve revisar item a item antes de continuar**, não é verificado automaticamente.
4. Dá `git push -u origin <branch-atual>`.
5. Abre o PR com `xg pr create` (remoto XGIT) ou `gh pr create` se o origin ainda for GitHub — título Conventional Commits obrigatório.

## Issue XGIT

O body do PR **deve** incluir `Closes #N` referenciando a issue activa:

```bash
ship-pr.sh "feat(client): …" "Closes #12\n\n## Summary\n\n…"
```

## Depois de aberto

- Revise o diff em `xgit.corp` (ou `xg pr view`) antes de mergear.
- Quando o usuário pedir para mergear / continuar: use a skill **`land-pr`**.
- Após merge: **`encerrar-task`** (`xg issue close N`).
- Se a PR mudou o painel/servidor, em seguida **`deploy-xvpn-server`**.
- Sincronize a `main` local: o `land-pr.sh` já faz `checkout main && pull --ff-only` e `git branch -D`.
