# TASKS — Actions graph + Annotations + PR commits pós-merge

> Branch: `feat/actions-graph-annotations-pr-commits`
> Fase: paridade Actions / PR

## Checklist

- [x] Commits/Files após merge via `merge^1..merge^2`
- [x] ResolveWorkflowPath prefere YAML a `.xvpn-ci.sh`
- [x] Modelo `CiAnnotation` + persist no finish/log + GET annotations
- [x] Parse workflow graph (needs, matrix, concurrency) no JSON do job
- [x] UI Summary: workflow graph + Annotations
- [ ] PR + deploy
