# /entregar — ciclo completo num comando

Colapsa `ship-pr` + `land-pr`: push → PR (cria/reaproveita) → espera CI → squash-merge → fecha issue (`Closes #N`) → sync `main` → move board para Done.

## Pré-requisitos

- Branch de feature (nunca `main`), tudo commitado.
- Título Conventional Commits (vira o commit final no squash).
- `xg auth status` OK.

## Uso

```bash
# abre e entrega
xg entregar "feat(scope): título" "Closes #N

## Summary
…"

# PR já aberto: só espera CI + merge + sync
xg entregar --pr N

# autorizado a forçar com checks falhos (só com ok humano)
xg entregar --pr N --admin
```

## Notas

- Roda no **clone local** (mexe na working tree: push/checkout/pull). Não use em container remoto.
- Bloqueia se houver `request_changes` aberto ou PR sem descrição.
- `--no-close` para não fechar a issue.

Skill: **entregar** · antigos: `/ship-pr` + `/land-pr` (stubs).
