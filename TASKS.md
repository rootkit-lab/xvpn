# TASKS — Actions UI (graph + annotations + live logs)

> Branch: `feat/xgit-actions-ui`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/39
> Fase: XGIT Actions

## Objetivo

Workflow graph ReactFlow, annotations `##[…]`, logs realtime estilo GitHub.

## Checklist

- [x] annotations.go: ##[] + prefixo [job]
- [x] InferJobStatusesFromLog melhorado
- [x] WorkflowGraph (@xyflow + dagre)
- [x] Poll 2s + header + step live + highlights
- [x] SSE meta events
- [x] Testes ci + tsc
- [x] Merge main (#37/#38)

## Critério de saída

Run page shows DAG with edges; annotations list warnings; running step expands with live log.
