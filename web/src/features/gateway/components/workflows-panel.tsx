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
import { FlaskConical, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import type { GatewayConfig, GatewayWorkflow } from '../types'
import { TypeBadge } from './common'
import { TestRunDialog } from './test-run-dialog'
import { WorkflowDialog } from './workflow-dialog'

type WorkflowsPanelProps = {
  config: GatewayConfig
  update: (updater: (config: GatewayConfig) => GatewayConfig) => void
  saveNow?: (
    updater: (config: GatewayConfig) => GatewayConfig,
    successMessage?: string
  ) => void
}

function responseModeLabel(mode: GatewayWorkflow['responseMode']): string {
  if (mode === 'sync') {
    return '同步直出'
  }
  if (mode === 'async') {
    return '异步轮询'
  }
  return '自动识别'
}

export function WorkflowsPanel(props: WorkflowsPanelProps) {
  const [editing, setEditing] = useState<GatewayWorkflow | 'new' | null>(null)
  const [deleting, setDeleting] = useState<GatewayWorkflow | null>(null)
  const [testing, setTesting] = useState<GatewayWorkflow | null>(null)

  const saveWorkflow = (workflow: GatewayWorkflow) => {
    const apply = (config: GatewayConfig) => {
      const index = config.workflows.findIndex(
        (item) => item.id === workflow.id
      )
      if (index >= 0) {
        config.workflows[index] = workflow
      } else {
        config.workflows.push(workflow)
      }
      return config
    }
    if (props.saveNow) {
      props.saveNow(apply, '工作流已保存并生效')
      return
    }
    props.update(apply)
    toast.success('工作流已写入草稿，记得点右上角「保存配置」生效')
  }

  const confirmDelete = () => {
    if (!deleting) {
      return
    }
    const targetId = deleting.id
    props.update((config) => {
      config.workflows = config.workflows.filter((item) => item.id !== targetId)
      return config
    })
    setDeleting(null)
    toast.success('工作流已删除，保存配置后生效')
  }

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'>
          下游用 api_code 找到工作流，再按 xianlu
          找到线路的字段映射分支，把入参翻译成上游字段并请求上游，最后按返回模板输出统一结构。
        </p>
        <Button size='sm' onClick={() => setEditing('new')}>
          <Plus />
          新增工作流
        </Button>
      </div>

      {props.config.workflows.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-8 text-center text-sm'>
          还没有工作流。新建工作流后，下游就能用 api_code + xianlu
          调用统一入口了。
        </div>
      ) : (
        <div className='divide-y rounded-lg border'>
          {props.config.workflows.map((workflow) => {
            const defaultGroup = props.config.groups.find(
              (group) => group.id === workflow.defaultGroupId
            )
            return (
              <div
                key={workflow.id}
                className='flex flex-wrap items-start justify-between gap-3 p-3'
              >
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <span className='font-mono font-medium'>
                      {workflow.apiCode}
                    </span>
                    <span className='text-sm'>{workflow.name}</span>
                    <TypeBadge type={workflow.type} />
                    <Badge variant='outline'>
                      {responseModeLabel(workflow.responseMode)}
                    </Badge>
                    {workflow.enabled ? null : (
                      <Badge variant='outline'>已停用</Badge>
                    )}
                    <Badge variant='outline'>
                      {workflow.bindings.length} 条线路映射
                    </Badge>
                  </div>
                  <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-0.5 text-xs'>
                    <span>
                      默认分组：
                      {workflow.defaultGroupId
                        ? (defaultGroup?.name ??
                          `未知分组（${workflow.defaultGroupId}）`)
                        : '未指定'}
                    </span>
                    <span>
                      绑定线路：
                      {workflow.bindings.length > 0
                        ? workflow.bindings
                            .map(
                              (binding) =>
                                `${binding.lineCode}${binding.enabled ? '' : '(停用)'}`
                            )
                            .join('、')
                        : '无'}
                    </span>
                    <span>
                      {workflow.responseMode === 'sync'
                        ? '同步直出 · 不轮询'
                        : `轮询间隔 ${workflow.poll?.intervalSec || 3}s · 最长 ${
                            workflow.poll?.maxDurationSec || 1800
                          }s`}
                    </span>
                    <span>输入字段 {workflow.inputSchema.length} 个</span>
                  </div>
                </div>
                <div className='flex items-center gap-1.5'>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() => setTesting(workflow)}
                  >
                    <FlaskConical />
                    试运行
                  </Button>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() => setEditing(workflow)}
                  >
                    <Pencil />
                    编辑
                  </Button>
                  <Button
                    variant='ghost'
                    size='sm'
                    onClick={() => setDeleting(workflow)}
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
        <WorkflowDialog
          key={editing === 'new' ? 'new' : editing.id}
          open
          onOpenChange={(open) => {
            if (!open) {
              setEditing(null)
            }
          }}
          workflow={editing === 'new' ? null : editing}
          config={props.config}
          onSave={saveWorkflow}
          onCreateLine={(line) => {
            props.update((config) => {
              if (!config.lines.some((item) => item.id === line.id)) {
                config.lines.push(line)
              }
              return config
            })
          }}
        />
      ) : null}

      {testing !== null ? (
        <TestRunDialog
          key={testing.id}
          open
          onOpenChange={(open) => {
            if (!open) {
              setTesting(null)
            }
          }}
          config={props.config}
          workflow={testing}
        />
      ) : null}

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleting(null)
          }
        }}
        title='删除工作流'
        desc={`确定删除工作流「${deleting?.apiCode ?? ''}」吗？删除并保存后，下游再调用该 api_code 会返回工作流不存在。`}
        confirmText='删除'
        destructive
        handleConfirm={confirmDelete}
      />
    </div>
  )
}
