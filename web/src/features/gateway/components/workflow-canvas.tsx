/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.
*/
import {
  ArrowRightLeft,
  Braces,
  GitBranch,
  Plus,
  Play,
  RotateCcw,
  Trash2,
  ZoomIn,
  ZoomOut,
} from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'

import { Button } from '@/components/ui/button'

import {
  flattenInputFields,
  mappingValueChip,
  type MappingNode,
} from '../lib/mapping-visual'
import type { EditableField } from '../lib/utils'

export type WorkflowSelection =
  | { kind: 'start' }
  | { kind: 'binding'; uid: string }
  | { kind: 'response' }

export type CanvasBinding = {
  uid: string
  lineCode: string
  enabled: boolean
  nodes: MappingNode[]
  responseNames?: string[]
}

type Point = { x: number; y: number }

type WorkflowCanvasProps = {
  storageKey: string
  inputFields: EditableField[]
  bindings: CanvasBinding[]
  outputNodes: MappingNode[]
  selected: WorkflowSelection
  onSelect: (selection: WorkflowSelection) => void
  onAddBinding: () => string | undefined
  onRemoveBinding: (uid: string) => void
  canAddBinding: boolean
  rightInset?: number
}

const START_W = 206
const START_H = 130
const COND_W = 208
const COND_H = 92
const MAP_W = 242
const MAP_H = 108
const RESP_W = 238
const RESP_H = 150
const ROW_PITCH = 154
const MIN_CANVAS_W = 1016
const MIN_CANVAS_H = 520
const EDGE_PAD = 12
const MIN_ZOOM = 0.5
const MAX_ZOOM = 1.5

function layoutKey(storageKey: string) {
  return `xiaocong-gateway-canvas-v1:${storageKey}`
}

function loadPositions(storageKey: string): Record<string, Point> {
  try {
    const raw = window.localStorage.getItem(layoutKey(storageKey))
    if (!raw) {
      return {}
    }
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {}
    }
    const out: Record<string, Point> = {}
    for (const [key, value] of Object.entries(
      parsed as Record<string, unknown>
    )) {
      if (
        value &&
        typeof value === 'object' &&
        typeof (value as Point).x === 'number' &&
        typeof (value as Point).y === 'number'
      ) {
        out[key] = {
          x: Math.max(EDGE_PAD, (value as Point).x),
          y: Math.max(EDGE_PAD, (value as Point).y),
        }
      }
    }
    return out
  } catch {
    return {}
  }
}

function defaultPositions(bindings: CanvasBinding[]): Record<string, Point> {
  const count = bindings.length
  const baseH = Math.max(MIN_CANVAS_H, count * ROW_PITCH + 140)
  const out: Record<string, Point> = {
    start: { x: 20, y: baseH / 2 - START_H / 2 },
    response: { x: 744, y: baseH / 2 - RESP_H / 2 },
  }
  const rowsTop = count > 0 ? (baseH - count * ROW_PITCH) / 2 : baseH / 2
  bindings.forEach((binding, index) => {
    const centerY = rowsTop + index * ROW_PITCH + ROW_PITCH / 2
    out[`cond:${binding.uid}`] = {
      x: 250,
      y: centerY - COND_H / 2,
    }
    out[`map:${binding.uid}`] = {
      x: 482,
      y: centerY - MAP_H / 2,
    }
  })
  return out
}

function NodeIcon(props: { tone: string; children: ReactNode }) {
  return (
    <span
      className={`flex size-6 shrink-0 items-center justify-center rounded-md text-white shadow-sm ${props.tone}`}
    >
      {props.children}
    </span>
  )
}

function Chip(props: { children: ReactNode }) {
  return (
    <span className='bg-muted/80 text-foreground/85 inline-block max-w-full truncate rounded px-1.5 py-0.5 font-mono text-[10px] leading-4'>
      {props.children}
    </span>
  )
}

function LineBadge(props: { code: string }) {
  return (
    <span className='max-w-24 truncate rounded border border-teal-500/25 bg-teal-500/10 px-1.5 py-0.5 font-mono text-[10px] leading-4 text-teal-600 dark:text-teal-400'>
      {props.code || '未选线路'}
    </span>
  )
}

type DraggableNodeProps = {
  nodeKey: string
  pos: Point
  width: number
  height: number
  scale: number
  selected: boolean
  className?: string
  onSelect: () => void
  onMove: (key: string, pos: Point) => void
  children: ReactNode
}

function DraggableNode(props: DraggableNodeProps) {
  const dragRef = useRef<{
    pointerId: number
    startX: number
    startY: number
    originX: number
    originY: number
    moved: boolean
  } | null>(null)
  const [dragging, setDragging] = useState(false)

  const handlePointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) {
      return
    }
    const target = event.target as HTMLElement
    if (target.closest('button') || target.closest('[data-no-drag]')) {
      return
    }
    event.currentTarget.setPointerCapture(event.pointerId)
    dragRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      originX: props.pos.x,
      originY: props.pos.y,
      moved: false,
    }
    setDragging(true)
  }

  const handlePointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== event.pointerId) {
      return
    }
    const dx = (event.clientX - drag.startX) / props.scale
    const dy = (event.clientY - drag.startY) / props.scale
    if (!drag.moved && Math.abs(dx) + Math.abs(dy) > 4) {
      drag.moved = true
    }
    if (drag.moved) {
      props.onMove(props.nodeKey, {
        x: Math.max(EDGE_PAD, drag.originX + dx),
        y: Math.max(EDGE_PAD, drag.originY + dy),
      })
    }
  }

  const finishDrag = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== event.pointerId) {
      return
    }
    dragRef.current = null
    setDragging(false)
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
    if (!drag.moved) {
      props.onSelect()
    }
  }

  return (
    <div
      role='button'
      tabIndex={0}
      aria-label='工作流节点，可拖动调整位置，点击设置字段'
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={finishDrag}
      onPointerCancel={finishDrag}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          props.onSelect()
        }
      }}
      className={`bg-card absolute touch-none rounded-xl border p-2.5 text-left shadow-sm transition-[box-shadow,transform] select-none ${
        dragging
          ? 'z-20 cursor-grabbing shadow-xl'
          : 'cursor-grab hover:shadow-md'
      } ${
        props.selected
          ? 'ring-primary/80 shadow-lg ring-2'
          : 'border-border/70'
      } ${props.className ?? ''}`}
      style={{
        left: props.pos.x,
        top: props.pos.y,
        width: props.width,
        height: props.height,
      }}
    >
      {props.children}
    </div>
  )
}

function clampZoom(value: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, value))
}

export function WorkflowCanvas(props: WorkflowCanvasProps) {
  const [positions, setPositions] = useState<Record<string, Point>>(() =>
    loadPositions(props.storageKey)
  )
  const [manualZoom, setManualZoom] = useState<number | null>(null)
  const [containerWidth, setContainerWidth] = useState(1000)
  const [branchDrag, setBranchDrag] = useState<Point | null>(null)
  const containerRef = useRef<HTMLDivElement>(null)
  const contentRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setPositions(loadPositions(props.storageKey))
    setManualZoom(null)
  }, [props.storageKey])

  useEffect(() => {
    try {
      window.localStorage.setItem(
        layoutKey(props.storageKey),
        JSON.stringify(positions)
      )
    } catch {
      // Ignore storage quota or privacy mode errors; layout falls back to state.
    }
  }, [positions, props.storageKey])

  useEffect(() => {
    const el = containerRef.current
    if (!el) {
      return
    }
    const update = () => {
      setContainerWidth(el.clientWidth || 1000)
    }
    update()
    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', update)
      return () => window.removeEventListener('resize', update)
    }
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const defaults = defaultPositions(props.bindings)
  const getPos = (key: string): Point => positions[key] ?? defaults[key]

  const moveNode = (key: string, pos: Point) => {
    setPositions((prev) => ({ ...prev, [key]: pos }))
  }

  const resetLayout = () => {
    setPositions({})
    setManualZoom(null)
    try {
      window.localStorage.removeItem(layoutKey(props.storageKey))
    } catch {
      // Ignore storage errors.
    }
  }

  const startPos = getPos('start')
  const respPos = getPos('response')

  const startBranchDrag = (event: React.PointerEvent<HTMLButtonElement>) => {
    if (!props.canAddBinding || event.button !== 0) {
      return
    }
    const content = contentRef.current
    if (!content) {
      return
    }
    event.stopPropagation()
    event.preventDefault()
    const origin = { x: startPos.x + START_W, y: startPos.y + START_H / 2 }
    const toCanvas = (clientX: number, clientY: number): Point => {
      const rect = content.getBoundingClientRect()
      return {
        x: Math.max(EDGE_PAD, (clientX - rect.left) / scale),
        y: Math.max(EDGE_PAD, (clientY - rect.top) / scale),
      }
    }
    setBranchDrag(toCanvas(event.clientX, event.clientY))
    let moved = false
    const handleMove = (moveEvent: PointerEvent) => {
      const point = toCanvas(moveEvent.clientX, moveEvent.clientY)
      if (Math.hypot(point.x - origin.x, point.y - origin.y) > 24) {
        moved = true
      }
      setBranchDrag(point)
    }
    const finish = (upEvent: PointerEvent) => {
      window.removeEventListener('pointermove', handleMove)
      window.removeEventListener('pointerup', finish)
      window.removeEventListener('pointercancel', finish)
      setBranchDrag(null)
      if (!moved) {
        props.onAddBinding()
        return
      }
      const drop = toCanvas(upEvent.clientX, upEvent.clientY)
      const uid = props.onAddBinding()
      if (!uid) {
        return
      }
      const condX = Math.max(startPos.x + START_W + 24, 250)
      const condY = Math.max(EDGE_PAD, drop.y - COND_H / 2)
      const mapY = Math.max(EDGE_PAD, drop.y - MAP_H / 2)
      setPositions((prev) => ({
        ...prev,
        [`cond:${uid}`]: { x: condX, y: condY },
        [`map:${uid}`]: { x: condX + COND_W + 24, y: mapY },
      }))
    }
    window.addEventListener('pointermove', handleMove)
    window.addEventListener('pointerup', finish)
    window.addEventListener('pointercancel', finish)
  }

  let canvasW = MIN_CANVAS_W
  let canvasH = MIN_CANVAS_H
  const includeBounds = (pos: Point, w: number, h: number) => {
    canvasW = Math.max(canvasW, pos.x + w + 36)
    canvasH = Math.max(canvasH, pos.y + h + 36)
  }
  includeBounds(startPos, START_W, START_H)
  includeBounds(respPos, RESP_W, RESP_H)
  const nodePositions = props.bindings.map((binding) => {
    const condPos = getPos(`cond:${binding.uid}`)
    const mapPos = getPos(`map:${binding.uid}`)
    includeBounds(condPos, COND_W, COND_H)
    includeBounds(mapPos, MAP_W, MAP_H)
    return { binding, condPos, mapPos }
  })

  const inset = props.rightInset ?? 0
  const fitScale = Math.min(
    1,
    Math.max(MIN_ZOOM, (containerWidth - inset - 8) / canvasW)
  )
  const scale = manualZoom ?? fitScale

  const paths: Array<{
    key: string
    from: Point
    to: Point
    dashed?: boolean
  }> = []
  if (nodePositions.length === 0) {
    paths.push({
      key: 'empty',
      from: { x: startPos.x + START_W, y: startPos.y + START_H / 2 },
      to: { x: respPos.x, y: respPos.y + RESP_H / 2 },
      dashed: true,
    })
  }
  for (const { binding, condPos, mapPos } of nodePositions) {
    paths.push({
      key: `${binding.uid}-in`,
      from: { x: startPos.x + START_W, y: startPos.y + START_H / 2 },
      to: { x: condPos.x, y: condPos.y + COND_H / 2 },
    })
    paths.push({
      key: `${binding.uid}-mid`,
      from: { x: condPos.x + COND_W, y: condPos.y + COND_H / 2 },
      to: { x: mapPos.x, y: mapPos.y + MAP_H / 2 },
    })
    paths.push({
      key: `${binding.uid}-out`,
      from: { x: mapPos.x + MAP_W, y: mapPos.y + MAP_H / 2 },
      to: { x: respPos.x, y: respPos.y + RESP_H / 2 },
    })
  }

  const inputPaths = flattenInputFields(props.inputFields)
  const responseFieldChips = [
    ...new Set(
      props.bindings.flatMap((binding) => binding.responseNames ?? [])
    ),
  ].filter(Boolean)
  const outputKeys = props.outputNodes
    .map((node) => node.key.trim())
    .filter(Boolean)
  const zoomPercent = Math.round(scale * 100)

  return (
    <div className='relative flex min-h-0 flex-1 flex-col'>
      <div
        className='bg-background/92 absolute top-2 z-30 flex items-center gap-0.5 rounded-lg border p-0.5 shadow-sm backdrop-blur transition-[right]'
        style={{ right: inset + 12 }}
      >
        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          aria-label='缩小画布'
          onClick={() =>
            setManualZoom(clampZoom(Math.round((scale - 0.1) * 10) / 10))
          }
        >
          <ZoomOut />
        </Button>
        <span className='text-muted-foreground w-10 text-center font-mono text-[11px]'>
          {zoomPercent}%
        </span>
        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          aria-label='放大画布'
          onClick={() =>
            setManualZoom(clampZoom(Math.round((scale + 0.1) * 10) / 10))
          }
        >
          <ZoomIn />
        </Button>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='h-7 px-2 text-xs'
          onClick={() => setManualZoom(null)}
        >
          适应
        </Button>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='h-7 px-2 text-xs'
          onClick={resetLayout}
        >
          <RotateCcw />
          重置
        </Button>
      </div>

      <div
        ref={containerRef}
        className='relative min-h-0 flex-1 overflow-auto rounded-xl border bg-muted/10'
        style={{
          backgroundImage:
            'radial-gradient(circle, rgba(148,163,184,0.26) 1px, transparent 1px)',
          backgroundSize: '16px 16px',
        }}
      >
        <div
          style={{ width: canvasW * scale, height: canvasH * scale }}
          className='relative'
        >
          <div
            ref={contentRef}
            className='relative'
            style={{
              width: canvasW,
              height: canvasH,
              transform: `scale(${scale})`,
              transformOrigin: 'top left',
            }}
          >
            <svg
              className='pointer-events-none absolute inset-0'
              width={canvasW}
              height={canvasH}
              aria-hidden='true'
            >
              {paths.map((path) => {
                const bend = Math.max(
                  32,
                  Math.abs(path.to.x - path.from.x) * 0.42
                )
                const d = `M ${path.from.x} ${path.from.y} C ${path.from.x + bend} ${path.from.y}, ${path.to.x - bend} ${path.to.y}, ${path.to.x} ${path.to.y}`
                return (
                  <g key={path.key}>
                    <path
                      d={d}
                      fill='none'
                      stroke='#6366f1'
                      strokeWidth={1.6}
                      strokeOpacity={0.85}
                      strokeDasharray={path.dashed ? '4 4' : undefined}
                    />
                    <circle
                      cx={path.from.x}
                      cy={path.from.y}
                      r={3.5}
                      fill='#6366f1'
                    />
                    <circle
                      cx={path.to.x}
                      cy={path.to.y}
                      r={3.5}
                      fill='#6366f1'
                    />
                  </g>
                )
              })}
              {branchDrag ? (
                <g>
                  <path
                    d={`M ${startPos.x + START_W} ${startPos.y + START_H / 2} C ${startPos.x + START_W + 60} ${startPos.y + START_H / 2}, ${branchDrag.x - 60} ${branchDrag.y}, ${branchDrag.x} ${branchDrag.y}`}
                    fill='none'
                    stroke='#6366f1'
                    strokeWidth={1.8}
                    strokeDasharray='5 4'
                  />
                  <circle
                    cx={branchDrag.x}
                    cy={branchDrag.y}
                    r={5}
                    fill='#6366f1'
                    fillOpacity={0.25}
                    stroke='#6366f1'
                    strokeWidth={1.5}
                  />
                </g>
              ) : null}
            </svg>

            <DraggableNode
              nodeKey='start'
              pos={startPos}
              width={START_W}
              height={START_H}
              scale={scale}
              selected={props.selected.kind === 'start'}
              onSelect={() => props.onSelect({ kind: 'start' })}
              onMove={moveNode}
            >
              <div className='flex items-center gap-2'>
                <NodeIcon tone='bg-emerald-500'>
                  <Play className='size-3.5' />
                </NodeIcon>
                <span className='text-sm font-medium'>开始</span>
              </div>
              <div className='text-muted-foreground mt-2 text-[10px] tracking-wide uppercase'>
                输入字段
              </div>
              <div className='mt-1 flex max-h-9 flex-wrap gap-1 overflow-hidden'>
                {inputPaths.length === 0 ? (
                  <span className='text-muted-foreground text-[10px]'>
                    未声明输入字段
                  </span>
                ) : null}
                {inputPaths.slice(0, 5).map((path) => (
                  <Chip key={path}>{path}</Chip>
                ))}
                {inputPaths.length > 5 ? (
                  <Chip>{`+${inputPaths.length - 5}`}</Chip>
                ) : null}
              </div>
            </DraggableNode>

            <button
              type='button'
              title={
                props.canAddBinding
                  ? '拖到画布空白处新增线路判断，或直接点击新增'
                  : '请先到「线路分组」新建分组，再新增上游线路'
              }
              aria-label='新增线路判断分支'
              disabled={!props.canAddBinding}
              onPointerDown={startBranchDrag}
              className='bg-primary text-primary-foreground border-background hover:bg-primary/90 absolute z-20 flex size-6 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border-2 shadow-md transition-transform hover:scale-110 disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:scale-100'
              style={{
                left: startPos.x + START_W,
                top: startPos.y + START_H / 2,
              }}
            >
              <Plus className='size-3.5' />
            </button>

            {nodePositions.length === 0 ? (
              <div
                className='bg-background/85 absolute flex flex-col items-center gap-2 rounded-xl border border-dashed p-4 text-center'
                style={{
                  left: 340,
                  top: Math.max(100, canvasH / 2 - 138),
                  width: 300,
                }}
              >
                <div className='text-sm font-medium'>还没有线路分支</div>
                <div className='text-muted-foreground text-xs'>
                  每条上游线路一个分支，按 xianlu 判断走哪条
                </div>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={!props.canAddBinding}
                  onClick={() => props.onAddBinding()}
                >
                  <Plus />
                  添加线路分支
                </Button>
              </div>
            ) : null}

            {nodePositions.map(({ binding, condPos, mapPos }, index) => {
              const line = binding.lineCode || '未选线路'
              const selected =
                props.selected.kind === 'binding' &&
                props.selected.uid === binding.uid
              return (
                <div key={binding.uid}>
                  <DraggableNode
                    nodeKey={`cond:${binding.uid}`}
                    pos={condPos}
                    width={COND_W}
                    height={COND_H}
                    scale={scale}
                    selected={selected}
                    className='border-l-4 border-l-teal-500'
                    onSelect={() =>
                      props.onSelect({ kind: 'binding', uid: binding.uid })
                    }
                    onMove={moveNode}
                  >
                    <div className='flex items-center gap-2 pr-5'>
                      <NodeIcon tone='bg-teal-500'>
                        <GitBranch className='size-3.5' />
                      </NodeIcon>
                      <span className='truncate text-sm font-medium'>
                        线路判断
                      </span>
                      <LineBadge code={line} />
                    </div>
                    <div className='mt-2 flex flex-nowrap items-center gap-1 overflow-hidden text-[10px]'>
                      <span className='text-muted-foreground shrink-0'>
                        如果
                      </span>
                      <Chip>开始 · xianlu</Chip>
                      <span className='text-muted-foreground'>＝</span>
                      <Chip>{line}</Chip>
                    </div>
                    <div className='text-muted-foreground mt-1.5 flex items-center gap-1.5 truncate text-[10px]'>
                      <span
                        className={`inline-block size-1.5 rounded-full ${
                          binding.enabled
                            ? 'bg-emerald-500'
                            : 'bg-muted-foreground/40'
                        }`}
                      />
                      {binding.enabled ? '已启用' : '已停用'} · 第 {index + 1}{' '}
                      个分支
                    </div>
                  </DraggableNode>

                  <DraggableNode
                    nodeKey={`map:${binding.uid}`}
                    pos={mapPos}
                    width={MAP_W}
                    height={MAP_H}
                    scale={scale}
                    selected={selected}
                    className='border-l-4 border-l-indigo-500'
                    onSelect={() =>
                      props.onSelect({ kind: 'binding', uid: binding.uid })
                    }
                    onMove={moveNode}
                  >
                    <div className='flex items-center gap-2'>
                      <NodeIcon tone='bg-indigo-500'>
                        <ArrowRightLeft className='size-3.5' />
                      </NodeIcon>
                      <span className='truncate text-sm font-medium'>
                        字段整理
                      </span>
                      <LineBadge code={line} />
                    </div>
                    <div className='text-muted-foreground mt-1.5 text-[10px] tracking-wide uppercase'>
                      输出变量 · {binding.nodes.length}
                    </div>
                    <div className='mt-1 flex max-h-9 flex-wrap gap-1 overflow-hidden'>
                      {binding.nodes.length === 0 ? (
                        <span className='text-muted-foreground text-[10px]'>
                          未配置字段映射
                        </span>
                      ) : null}
                      {binding.nodes.slice(0, 4).map((node) => (
                        <Chip key={node.uid}>{mappingValueChip(node)}</Chip>
                      ))}
                      {binding.nodes.length > 4 ? (
                        <Chip>{`+${binding.nodes.length - 4}`}</Chip>
                      ) : null}
                    </div>
                  </DraggableNode>

                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    aria-label='移除线路分支'
                    className='bg-background/90 hover:text-destructive absolute z-10 size-6 rounded-full border p-0 shadow-sm'
                    style={{
                      left: condPos.x + COND_W - 10,
                      top: condPos.y - 10,
                    }}
                    onPointerDown={(event) => event.stopPropagation()}
                    onClick={(event) => {
                      event.stopPropagation()
                      props.onRemoveBinding(binding.uid)
                    }}
                  >
                    <Trash2 className='size-3' />
                  </Button>
                </div>
              )
            })}

            <DraggableNode
              nodeKey='response'
              pos={respPos}
              width={RESP_W}
              height={RESP_H}
              scale={scale}
              selected={props.selected.kind === 'response'}
              className='border-l-4 border-l-sky-500'
              onSelect={() => props.onSelect({ kind: 'response' })}
              onMove={moveNode}
            >
              <div className='flex items-center gap-2'>
                <NodeIcon tone='bg-sky-500'>
                  <Braces className='size-3.5' />
                </NodeIcon>
                <span className='truncate text-sm font-medium'>
                  请求上游返回Json处理
                </span>
              </div>
              <div className='text-muted-foreground mt-2 text-[10px] tracking-wide uppercase'>
                输入
              </div>
              <div className='mt-1 flex flex-wrap gap-1'>
                {(responseFieldChips.length > 0
                  ? responseFieldChips
                  : ['code', 'id', 'status', 'video_url', 'ys_data']
                )
                  .slice(0, 6)
                  .map((name) => (
                    <Chip key={name}>{name}</Chip>
                  ))}
              </div>
              <div className='text-muted-foreground mt-2 text-[10px] tracking-wide uppercase'>
                输出
              </div>
              <div className='mt-1 flex max-h-9 flex-wrap gap-1 overflow-hidden'>
                {(outputKeys.length > 0
                  ? outputKeys
                  : ['code', 'id', 'status']
                )
                  .slice(0, 6)
                  .map((key) => (
                    <Chip key={key}>{key}</Chip>
                  ))}
              </div>
            </DraggableNode>
          </div>
        </div>
      </div>
      <div className='text-muted-foreground pointer-events-none absolute bottom-2.5 left-3 z-20 rounded-md bg-background/80 px-2 py-1 text-[11px] backdrop-blur'>
        拖动「开始」右侧的 + 到画布空白处，可直接新增线路判断分支
      </div>
    </div>
  )
}