# Abrir PR (ship-pr)

> **Preferir `/entregar`** (push+PR+CI+merge+close+sync). Este stub abre só o PR, sem merge.


Push da branch actual e criar PR no XGIT.

## Pré-requisitos

- Branch de feature (nunca `main`)
- Issue `#N` no XGIT
- Working tree limpa
- `xg auth status` OK

## Passos

```bash
git branch --show-current
# checklist CONTRIBUTING.md
.cursor/skills/ship-pr/scripts/ship-pr.sh "feat(scope): título Conventional Commits" "Closes #N\n\n## Summary\n\n…"
```

Ou manualmente:

```bash
git push -u origin HEAD
xg pr create --title "feat(scope): …" --body "Closes #N"
```

Skill: **ship-pr**

## Depois

1. Review + CI verde
2. `/land-pr`
