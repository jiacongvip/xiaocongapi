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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, RotateCcw } from 'lucide-react'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { handleServerError } from '@/lib/handle-server-error'

import { getGatewayTaskDetail, retryGatewayTask } from '../api'
import { formatUnix } from '../lib/utils'
import type { GatewayAttemptLog } from '../types'
import { JsonBlock, TaskStatusBadge } from './common'

const BILLING_STATUS_LABELS: Record<string, string> = {
  '': '未计费',
  free: '不扣费',
  precharged: '已预扣',
  settled: '已结算',
  refunded: '已退回',
}

type TaskDetailDialogProps = {
  taskId: string | null
  onOpenChange: (open: boolean) => void
}

function parseAttempts(raw: string): GatewayAttemptLog[] {
  if (!raw) {
    return []
  }
  try {
    const parsed: unknown = JSON.parse(raw)
    return Array.isArray(parsed) ? (parsed as GatewayAttemptLog[]) : []
  } catch {
    return []
  }
}

export function TaskDetailDialog(props: TaskDetailDialogProps) {
  const queryClient = useQueryClient()
  const taskId = props.taskId
  const query = useQuery({
    queryKey: ['xiaocong-gateway-task', taskId],
    queryFn: () => getGatewayTaskDetail(taskId ?? ''),
    enabled: taskId !== null,
  })
  const retry = useMutation({
    mutationFn: retryGatewayTask,
    onSuccess: () => {
      toast.success('任务已重新提交执行')
      queryClient.invalidateQueries({
        queryKey: ['xiaocong-gateway-task', taskId],
      })
      queryClient.invalidateQueries({ queryKey: ['xiaocong-gateway-tasks'] })
    },
    onError: (error) => handleServerError(error),
  })

  const task = query.data
  const attempts = parseAttempts(task?.attempts_log ?? '')
  const infoRows: Array<{ label: string; value: string }> = task
    ? [
        { label: '任务 ID', value: task.id },
        { label: '工作流 api_code', value: task.api_code },
        { label: '下游请求线路 xianlu', value: task.xianlu || '（未指定）' },
        { label: '实际执行线路', value: task.line_code || '—' },
        { label: '上游任务 ID', value: task.remote_task_id || '—' },
        { label: '已尝试次数', value: String(task.attempts) },
        {
          label: '计费状态',
          value:
            BILLING_STATUS_LABELS[task.billing_status ?? ''] ??
            task.billing_status ??
            '未计费',
        },
        { label: '预扣额度', value: String(task.pre_consumed_quota ?? 0) },
        { label: '实际扣费额度', value: String(task.quota ?? 0) },
        {
          label: '调用用户 ID / 令牌 ID',
          value: `${task.user_id} / ${task.token_id}`,
        },
        { label: '创建时间', value: formatUnix(task.created_at) },
        { label: '更新时间', value: formatUnix(task.updated_at) },
        { label: '结束时间', value: formatUnix(task.finished_at) },
      ]
    : []

  return (
    <Dialog
      open={taskId !== null}
      onOpenChange={props.onOpenChange}
      title={`任务详情 · ${taskId ?? ''}`}
      description='排查一次下游请求经过了哪些线路、发了什么请求、上游返回了什么。'
      contentClassName='sm:max-w-3xl'
      contentHeight='72vh'
      footer={
        <>
          {task?.status === 'failed' ? (
            <Button
              variant='outline'
              disabled={retry.isPending}
              onClick={() => {
                if (taskId) {
                  retry.mutate(taskId)
                }
              }}
            >
              {retry.isPending ? (
                <Loader2 className='animate-spin' />
              ) : (
                <RotateCcw />
              )}
              重试该任务
            </Button>
          ) : null}
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            关闭
          </Button>
        </>
      }
    >
      {query.isLoading ? (
        <div className='text-muted-foreground flex items-center gap-2 py-8 text-sm'>
          <Loader2 className='animate-spin' />
          正在加载任务详情…
        </div>
      ) : null}
      {query.isError ? (
        <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border p-3 text-xs'>
          加载任务详情失败：
          {query.error instanceof Error ? query.error.message : '请稍后重试'}
        </div>
      ) : null}
      {task ? (
        <div className='space-y-4'>
          <div className='flex items-center gap-2 text-sm'>
            <span className='text-muted-foreground'>状态：</span>
            <TaskStatusBadge status={task.status} />
          </div>
          <div className='grid gap-x-4 gap-y-2 rounded-lg border p-3 text-xs sm:grid-cols-2'>
            {infoRows.map((row) => (
              <div key={row.label} className='flex justify-between gap-3'>
                <span className='text-muted-foreground shrink-0'>
                  {row.label}
                </span>
                <span className='truncate font-mono' title={row.value}>
                  {row.value}
                </span>
              </div>
            ))}
          </div>

          {task.error ? (
            <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border p-3 text-xs break-all whitespace-pre-wrap'>
              {task.error}
            </div>
          ) : null}

          {attempts.length > 0 ? (
            <div className='space-y-1.5'>
              <div className='text-sm font-medium'>线路尝试日志</div>
              <div className='divide-y rounded-lg border text-xs'>
                {attempts.map((attempt, index) => (
                  <div
                    key={`${attempt.lineCode}-${attempt.startedAt}-${attempt.finishedAt}`}
                    className='flex flex-wrap items-center justify-between gap-2 p-2.5'
                  >
                    <div className='flex flex-wrap items-center gap-2'>
                      <span className='font-mono font-medium'>
                        {index + 1}. {attempt.lineCode}
                      </span>
                      <TaskStatusBadge status={attempt.status} />
                      {attempt.error ? (
                        <span className='text-destructive break-all'>
                          {attempt.error}
                        </span>
                      ) : null}
                    </div>
                    <span className='text-muted-foreground font-mono'>
                      {formatUnix(attempt.startedAt)} →{' '}
                      {formatUnix(attempt.finishedAt)}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          ) : null}

          <JsonBlock label='下游输入参数' value={task.input_data} />
          <JsonBlock label='上游请求体' value={task.upstream_request} />
          <JsonBlock label='上游原始返回' value={task.upstream_response} />
          <JsonBlock label='最终返回结果' value={task.result} />
        </div>
      ) : null}
    </Dialog>
  )
}
