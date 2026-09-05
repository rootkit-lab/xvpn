---
name: entregar
description: Fecha o ciclo de entrega num comando (colapsa ship-pr + land-pr) via xg entregar — push, PR, espera CI, squash-merge, fecha a issue (Closes #N) e sincroniza a main. Use quando o trabalho da branch estiver pronto, ou quando o usuário disser entregar, mergear, land, ship, ou continuar depois do trabalho.
---

# entregar — ciclo completo num comando

Núcleo em Go (`xg entregar`); esta skill é só **julgamento**: título Conventional Commits, quando usar `--admin`, quando parar.

## Uso

```bash
xg entregar "feat(scope): título" "Closes #N

## Summary
…"

xg entregar --pr N            # PR já aberto: espera CI + merge + sync
xg entregar --pr N --admin    # forçar com checks falhos — só com ok humano explícito
```

## Garantias / bloqueios

- Roda no **clone local** (push/checkout/pull na working tree). Não em container remoto.
- Exige branch de feature, tudo commitado, título Conventional Commits.
- Bloqueia com `request_changes` aberto ou PR sem descrição.
- Ao mergear: fecha a issue de `Closes #N`, move o board para Done e apaga `.tarefa/`.

`--no-close` mantém a issue aberta. Não usar `--admin` sem autorização.

Antigos (stubs): `/ship-pr` + `/land-pr`.
