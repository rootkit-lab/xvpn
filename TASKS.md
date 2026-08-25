# TASKS — Actions graph + Annotations + PR commits + CLI xg

> Branch: `feat/actions-graph-annotations-pr-commits`
> Fase: paridade Actions / PR / CLI

## Checklist

- [x] Commits/Files após merge via `merge^1..merge^2`
- [x] ResolveWorkflowPath prefere YAML a `.xvpn-ci.sh`
- [x] Modelo `CiAnnotation` + persist no finish/log + GET annotations
- [x] Parse workflow graph (needs, matrix, concurrency) no JSON do job
- [x] UI Summary: workflow graph + Annotations
- [x] `xg`: merge `--squash`/`--delete-branch`/`--admin`, `actions --watch`, remotes XGIT, exit codes, `docs/cli/xg.md`
- [x] ship-pr / land-pr usam `xg` (sem `gh`)
- [ ] PR + land + deploy + reinstalar `xg` local
