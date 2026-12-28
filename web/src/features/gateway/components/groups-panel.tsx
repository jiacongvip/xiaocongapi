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

import type { GatewayConfig, GatewayGroup } from '../types'
import { TypeBadge } from './common'
import { GroupDialog } from './group-dialog'

type GroupsPanelProps = {
  config: GatewayConfig
  update: (updater: (config: GatewayConfig) => GatewayConfig) => void
}

export function GroupsPanel(props: GroupsPanelProps) {
  const [editing, setEditing] = useState<GatewayGroup | 'new' | null>(null)
  const [deleting, setDeleting] = useState<GatewayGroup | null>(null)

  const requestDelete = (group: GatewayGroup) => {
    const lineCount = props.config.lines.filter(
      (line) => line.groupId === group.id
    ).length
    if (lineCount > 0) {
      toast.error(
        `分组「${group.name}」下还有 ${lineCount} 条线路，请先移除或改归属`
      )
      return
    }
    const workflows = props.config.workflows.filter(
      (workflow) => workflow.defaultGroupId === group.id
    )
    if (workflows.length > 0) {
      toast.error(
        `分组正被工作流 ${workflows.map((item) => item.apiCode).join('、')} 作为默认分组`
      )
      return
    }
    setDeleting(group)
  }

  const saveGroup = (group: GatewayGroup) => {
    props.update((config) => {
      const index = config.groups.findIndex((item) => item.id === group.id)
      if (index >= 0) {
        config.groups[index] = group
      } else {
        config.groups.push(group)
      }
      return config
    })
    toast.success('分组已写入草稿，记得点右上角「保存配置」生效')
  }

  const confirmDelete = () => {
    if (!deleting) {
      return
    }
    const targetId = deleting.id
    props.update((config) => {
      config.groups = config.groups.filter((item) => item.id !== targetId)
      return config
    })
    setDeleting(null)
    toast.success('分组已删除，保存配置后生效')
  }

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'>
          按业务类型给上游线路分组。下游传了
          xianlu（线路编码）时优先走该线路，失败后在同组内按权重切换。
        </p>
        <Button size='sm' onClick={() => setEditing('new')}>
          <Plus />
          新增分组
        </Button>
      </div>

      {props.config.groups.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-8 text-center text-sm'>
          还没有线路分组，先新增一个分组，再往里添加上游线路。
        </div>
      ) : (
        <div className='divide-y rounded-lg border'>
          {props.config.groups.map((group) => {
            const lines = props.config.lines.filter(
              (line) => line.groupId === group.id
            )
            const workflows = props.config.workflows.filter(
              (workflow) => workflow.defaultGroupId === group.id
            )
            return (
              <div
                key={group.id}
                className='flex flex-wrap items-start justify-between gap-3 p-3'
              >
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <span className='font-medium'>{group.name}</span>
                    <TypeBadge type={group.type} />
                    {group.enabled ? null : (
                      <Badge variant='outline'>已停用</Badge>
                    )}
                    {group.pollingEnabled ? (
                      <Badge variant='secondary'>
                        失败切换 · 最多 {group.maxAttempts} 次
                      </Badge>
                    ) : (
                      <Badge variant='outline'>不切换</Badge>
                    )}
                  </div>
                  <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-0.5 text-xs'>
                    <span className='font-mono'>{group.id}</span>
                    <span>
                      线路 {lines.length} 条
                      {lines.length > 0
                        ? `：${lines.map((line) => line.code).join('、')}`
                        : ''}
                    </span>
                    {workflows.length > 0 ? (
                      <span>
                        默认分组：
                        {workflows.map((item) => item.apiCode).join('、')}
                      </span>
                    ) : null}
                  </div>
                </div>
                <div className='flex items-center gap-1.5'>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() => setEditing(group)}
                  >
                    <Pencil />
                    编辑
                  </Button>
                  <Button
                    variant='ghost'
                    size='sm'
                    onClick={() => requestDelete(group)}
                  >
                    <Trash2 />
                    删除
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {editing !== null ? (
        <GroupDialog
          key={editing === 'new' ? 'new' : editing.id}
          open
          onOpenChange={(open) => {
            if (!open) {
              setEditing(null)
            }
          }}
          group={editing === 'new' ? null : editing}
          onSave={saveGroup}
        />
      ) : null}

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleting(null)
          }
        }}
        title='删除线路分组'
        desc={`确定删除分组「${deleting?.name ?? ''}」吗？删除后需保存配置才会生效。`}
        confirmText='删除'
        destructive
        handleConfirm={confirmDelete}
      />
    </div>
  )
}
