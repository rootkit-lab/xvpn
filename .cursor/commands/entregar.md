# /entregar — ciclo completo num comando

Colapsa `ship-pr` + `land-pr`: push → PR (cria/reaproveita) → espera CI → squash-merge → posta **resultado** na issue → fecha issue (`Closes #N`) → sync `main` → move board para Done.

## Pré-requisitos

- Branch de feature (nunca `main`), tudo commitado.
- Título Conventional Commits (vira o commit final no squash).
- `xg auth status` OK.

## Uso

```bash
# abre e entrega (posta o resultado na issue antes de fechar)
xg entregar "feat(scope): título" "Closes #N

## Summary
…" --resultado-file /tmp/resultado.md

# PR já aberto: só espera CI + merge + sync
xg entregar --pr N --resultado-file /tmp/resultado.md

# autorizado a forçar com checks falhos (só com ok humano)
xg entregar --pr N --admin
```

## Notas

- Roda no **clone local** (mexe na working tree: push/checkout/pull). Não use em container remoto.
- Bloqueia se houver `request_changes` aberto ou PR sem descrição.
- `--resultado`/`--resultado-file` posta o resultado da tarefa na issue de `Closes #N` (mesmo com `--no-close`).
- `--no-close` para não fechar a issue.
- Release não sai daqui: milestone agrupa; a tag/release sai do `release-please` — ver `/publicar` e skill `release-status`.

Skill: **entregar** · antigos: `/ship-pr` + `/land-pr` (stubs).
