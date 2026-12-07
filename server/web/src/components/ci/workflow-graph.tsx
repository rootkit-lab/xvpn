import { useMemo, useCallback } from 'react'
import {
  ReactFlow,
  Background,
  Controls,
  MarkerType,
  type Node,
  type Edge,
  type NodeProps,
  Handle,
  Position,
} from '@xyflow/react'
import dagre from '@dagrejs/dagre'
import '@xyflow/react/dist/style.css'
import type { CiJobStep } from '@/lib/api'
import { CiRunStatusIcon } from '@/pages/ci-job-page'
import { cn } from '@/lib/utils'

const NODE_W = 200
const NODE_H = 56

type JobNodeData = {
  label: string
  status: string
  needs?: string[]
  selected?: boolean
}

type JobFlowNode = Node<JobNodeData, 'job'>

function JobNode({ data }: NodeProps<JobFlowNode>) {
  return (
    <div
      className={cn(
        'flex h-full w-full items-center gap-2 rounded-lg border bg-background/90 px-3 text-sm shadow-sm',
        data.selected ? 'border-primary/60 ring-1 ring-primary/30' : 'border-border/70',
        data.status === 'failed' && 'border-destructive/50',
        data.status === 'running' && 'border-primary/40',
      )}
    >
      <Handle type="target" position={Position.Left} className="!bg-muted-foreground/50 !size-2" />
      <CiRunStatusIcon status={data.status} className="size-4" />
      <div className="min-w-0 flex-1">
        <p className="truncate font-medium">{data.label}</p>
        {data.needs?.length ? (
          <p className="truncate text-[10px] text-muted-foreground">needs: {data.needs.join(', ')}</p>
        ) : null}
      </div>
      <Handle type="source" position={Position.Right} className="!bg-muted-foreground/50 !size-2" />
    </div>
  )
}

const nodeTypes = { job: JobNode }

function layoutJobs(jobs: CiJobStep[], selectedJob: string): { nodes: Node[]; edges: Edge[] } {
  const g = new dagre.graphlib.Graph()
  g.setDefaultEdgeLabel(() => ({}))
  g.setGraph({ rankdir: 'LR', nodesep: 36, ranksep: 72, marginx: 16, marginy: 16 })

  for (const j of jobs) {
    g.setNode(j.name, { width: NODE_W, height: NODE_H })
  }
  for (const j of jobs) {
    for (const n of j.needs || []) {
      if (jobs.some((x) => x.name === n)) {
        g.setEdge(n, j.name)
      }
    }
  }
  dagre.layout(g)

  const nodes: Node[] = jobs.map((j) => {
    const pos = g.node(j.name)
    return {
      id: j.name,
      type: 'job',
      position: { x: (pos?.x ?? 0) - NODE_W / 2, y: (pos?.y ?? 0) - NODE_H / 2 },
      data: {
        label: j.name,
        status: j.status,
        needs: j.needs,
        selected: selectedJob === j.name,
      },
      style: { width: NODE_W, height: NODE_H },
    }
  })

  const edges: Edge[] = []
  for (const j of jobs) {
    for (const n of j.needs || []) {
      if (!jobs.some((x) => x.name === n)) continue
      edges.push({
        id: `${n}->${j.name}`,
        source: n,
        target: j.name,
        type: 'smoothstep',
        animated: j.status === 'running' || j.status === 'pending',
        markerEnd: { type: MarkerType.ArrowClosed, width: 16, height: 16 },
        style: { stroke: 'var(--border)', strokeWidth: 1.5 },
      })
    }
  }
  return { nodes, edges }
}

export function WorkflowGraph({
  jobs,
  selectedJob,
  onSelectJob,
  className,
}: {
  jobs: CiJobStep[]
  selectedJob: string
  onSelectJob: (name: string) => void
  className?: string
}) {
  const { nodes, edges } = useMemo(() => layoutJobs(jobs, selectedJob), [jobs, selectedJob])

  const onNodeClick = useCallback(
    (_: unknown, node: Node) => {
      onSelectJob(node.id)
    },
    [onSelectJob],
  )

  if (!jobs.length) {
    return <p className="text-xs text-muted-foreground">Sem jobs no workflow.</p>
  }

  return (
    <div className={cn('watch-complication h-64 w-full overflow-hidden rounded-[18px]', className)}>
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        onNodeClick={onNodeClick}
        fitView
        fitViewOptions={{ padding: 0.2 }}
        minZoom={0.4}
        maxZoom={1.5}
        proOptions={{ hideAttribution: true }}
        nodesDraggable={false}
        nodesConnectable={false}
        elementsSelectable
      >
        <Background gap={16} size={1} color="var(--border)" />
        <Controls showInteractive={false} className="!bg-background/80 !shadow-none" />
      </ReactFlow>
    </div>
  )
}
