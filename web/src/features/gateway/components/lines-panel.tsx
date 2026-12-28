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
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import { protocolLabel } from '../lib/utils'
import type { GatewayConfig, GatewayLine } from '../types'
import { TypeBadge } from './common'
import { LineDialog } from './line-dialog'

type LinesPanelProps = {
  config: GatewayConfig
  update: (updater: (config: GatewayConfig) => GatewayConfig) => void
}

export function LinesPanel(props: LinesPanelProps) {
  const [editing, setEditing] = useState<GatewayLine | 'new' | null>(null)
  const [deleting, setDeleting] = useState<GatewayLine | null>(null)

  const requestDelete = (line: GatewayLine) => {
    const boundWorkflows = props.config.workflows.filter((workflow) =>
      workflow.bindings.some((binding) => binding.lineCode === line.code)
    )
    if (boundWorkflows.length > 0) {
      toast.error(
        `线路正被工作流 ${boundWorkflows.map((item) => item.apiCode).join('、')} 绑定，请先解绑`
      )
      return
    }
    setDeleting(line)
  }

  const saveLine = (line: GatewayLine) => {
    props.update((config) => {
      const index = config.lines.findIndex((item) => item.id === line.id)
      if (index >= 0) {
        config.lines[index] = line
      } else {
        config.lines.push(line)
      }
      return config
    })
    toast.success('线路已写入草稿，记得点右上角「保存配置」生效')
  }

  const confirmDelete = () => {
    if (!deleting) {
      return
    }
    const targetId = deleting.id
    props.update((config) => {
      config.lines = config.lines.filter((item) => item.id !== targetId)
      return config
    })
    setDeleting(null)
    toast.success('线路已删除，保存配置后生效')
  }

  const groups = props.config.groups

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'>
          上游线路就是具体服务商：接口地址、鉴权方式、任务与轮询路径都在这里配置。密钥保存后脱敏显示。
        </p>
        <Button
          size='sm'
          disabled={groups.length === 0}
          onClick={() => setEditing('new')}
        >
          <Plus />
          新增线路
        </Button>
      </div>

      {groups.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-6 text-center text-xs'>
          请先在「线路分组」里建一个分组，再新增上游线路。
        </div>
      ) : null}

      {groups.length > 0 && props.config.lines.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-8 text-center text-sm'>
          还没有上游线路，点右上角「新增线路」接入第一个上游。
        </div>
      ) : null}

      {props.config.lines.length > 0 ? (
        <div className='divide-y rounded-lg border'>
          {props.config.lines.map((line) => {
            const group = groups.find((item) => item.id === line.groupId)
            const boundCount = props.config.workflows.filter((workflow) =>
              workflow.bindings.some(
                (binding) => binding.lineCode === line.code
              )
            ).length
            return (
              <div
                key={line.id}
                className='flex flex-wrap items-start justify-between gap-3 p-3'
              >
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <span className='font-mono font-medium'>{line.code}</span>
                    <span className='text-sm'>{line.name}</span>
                    <TypeBadge type={line.type} />
                    <Badge variant='outline'>权重 {line.weight}</Badge>
                    {line.enabled ? null : (
                      <Badge variant='outline'>已停用</Badge>
                    )}
                    <Badge variant='secondary'>
                      {protocolLabel(line.provider.protocol)}
                    </Badge>
                  </div>
                  <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-0.5 text-xs'>
                    <span>
                      分组：{group ? group.name : `未知分组（${line.groupId}）`}
                    </span>
                    <span className='font-mono'>{line.provider.baseUrl}</span>
                    <span>
                      提交 {line.provider.taskPath} · 轮询{' '}
                      {line.provider.pollPath}
                    </span>
                    <span>被 {boundCount} 个工作流绑定</span>
                  </div>
                </div>
                <div className='flex items-center gap-1.5'>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() => setEditing(line)}
                  >
                    <Pencil />
                    编辑
                  </Button>
                  <Button
                    variant='ghost'
                    size='sm'
                    onClick={() => requestDelete(line)}
                  >
                    <Trash2 />
                    删除
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
      ) : null}

      {editing !== null ? (
        <LineDialog
          key={editing === 'new' ? 'new' : editing.id}
          open
          onOpenChange={(open) => {
            if (!open) {
              setEditing(null)
            }
          }}
          line={editing === 'new' ? null : editing}
          groups={groups}
          onSave={saveLine}
        />
      ) : null}

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleting(null)
          }
        }}
        title='删除上游线路'
        desc={`确定删除线路「${deleting?.code ?? ''}」吗？删除后需保存配置才会生效。`}
        confirmText='删除'
        destructive
        handleConfirm={confirmDelete}
      />
    </div>
  )
}
