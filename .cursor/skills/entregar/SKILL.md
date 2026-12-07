---
name: entregar
description: Fecha o ciclo de entrega num comando (colapsa ship-pr + land-pr) via xg entregar — push, PR, espera CI, squash-merge, posta resultado na issue (--resultado), fecha a issue (Closes #N) e sincroniza a main. Use quando o trabalho da branch estiver pronto, ou quando o usuário disser entregar, mergear, land, ship, ou continuar depois do trabalho.
---

# entregar — ciclo completo num comando

Núcleo em Go (`xg entregar`); esta skill é só **julgamento**: título Conventional Commits, quando usar `--admin`, quando parar.

## Uso

```bash
xg entregar "feat(scope): título" "Closes #N

## Summary
…" --resultado-file /tmp/resultado.md

xg entregar --pr N            # PR já aberto: espera CI + merge + sync
xg entregar --pr N --admin    # forçar com checks falhos — só com ok humano explícito
```

## Garantias / bloqueios

- Roda no **clone local** (push/checkout/pull na working tree). Não em container remoto.
- Exige branch de feature, tudo commitado, título Conventional Commits.
- Bloqueia com `request_changes` aberto ou PR sem descrição.
- `--resultado`/`--resultado-file`: posta o **resultado da tarefa** na issue de `Closes #N` antes de fechar (mesmo com `--no-close`).
- Ao mergear: fecha a issue de `Closes #N`, move o board para Done e apaga `.tarefa/`.

`--no-close` mantém a issue aberta. Não usar `--admin` sem autorização.

## Milestone ↔ release

Milestone agrupa o trabalho; **não** corta a tag/release ao fechar. A release sai do `release-please` (Conventional Commits) — skill `release-status`, `/publicar`, `xg tag`/`xg release`.

Antigos (stubs): `/ship-pr` + `/land-pr`.
