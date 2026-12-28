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
import {
  ChevronLeft,
  ChevronRight,
  Loader2,
  RefreshCw,
  RotateCcw,
} from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { handleServerError } from '@/lib/handle-server-error'

import { listGatewayTasks, retryGatewayTask } from '../api'
import { formatUnix, TASK_STATUS_OPTIONS } from '../lib/utils'
import { LabeledSelect, TaskStatusBadge } from './common'
import { TaskDetailDialog } from './task-detail-dialog'

const PAGE_SIZE = 20

export function TasksPanel() {
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [apiCodeDraft, setApiCodeDraft] = useState('')
  const [apiCode, setApiCode] = useState('')
  const [status, setStatus] = useState('__all__')
  const [detailId, setDetailId] = useState<string | null>(null)

  const query = useQuery({
    queryKey: ['xiaocong-gateway-tasks', page, apiCode, status],
    queryFn: () =>
      listGatewayTasks({
        page,
        pageSize: PAGE_SIZE,
        apiCode,
        status: status === '__all__' ? '' : status,
      }),
    refetchInterval: 5000,
  })

  const retry = useMutation({
    mutationFn: retryGatewayTask,
    onSuccess: () => {
      toast.success('任务已重新提交执行')
      queryClient.invalidateQueries({ queryKey: ['xiaocong-gateway-tasks'] })
    },
    onError: (error) => handleServerError(error),
  })

  const applySearch = () => {
    setApiCode(apiCodeDraft.trim())
    setPage(1)
  }

  const data = query.data
  const total = data?.total ?? 0
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <Input
          className='h-8 w-56 font-mono'
          placeholder='按 api_code 筛选'
          value={apiCodeDraft}
          onChange={(event) => setApiCodeDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              applySearch()
            }
          }}
        />
        <div className='w-36'>
          <LabeledSelect
            value={status}
            options={TASK_STATUS_OPTIONS}
            onChange={(value) => {
              setStatus(value)
              setPage(1)
            }}
          />
        </div>
        <Button variant='outline' size='sm' onClick={applySearch}>
          查询
        </Button>
        <div className='ml-auto flex items-center gap-2'>
          <span className='text-muted-foreground text-xs'>
            每 5 秒自动刷新 · 共 {total} 条
          </span>
          <Button
            variant='outline'
            size='sm'
            onClick={() => query.refetch()}
            disabled={query.isFetching}
          >
            <RefreshCw className={query.isFetching ? 'animate-spin' : ''} />
            刷新
          </Button>
        </div>
      </div>

      {query.isError ? (
        <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border p-3 text-xs'>
          加载任务记录失败：
          {query.error instanceof Error ? query.error.message : '请稍后重试'}
        </div>
      ) : null}

      <div className='overflow-x-auto rounded-lg border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>任务 ID</TableHead>
              <TableHead>工作流</TableHead>
              <TableHead>线路</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>尝试</TableHead>
              <TableHead>创建时间</TableHead>
              <TableHead className='text-right'>操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {query.isLoading ? (
              <TableRow>
                <TableCell
                  colSpan={7}
                  className='text-muted-foreground h-24 text-center text-sm'
                >
                  <span className='inline-flex items-center gap-2'>
                    <Loader2 className='animate-spin' />
                    正在加载任务记录…
                  </span>
                </TableCell>
              </TableRow>
            ) : null}
            {!query.isLoading && (data?.items.length ?? 0) === 0 ? (
              <TableRow>
                <TableCell
                  colSpan={7}
                  className='text-muted-foreground h-24 text-center text-sm'
                >
                  暂无任务记录。下游通过 POST /v1/xiaocong/gateway/task
                  提交任务后会显示在这里。
                </TableCell>
              </TableRow>
            ) : null}
            {(data?.items ?? []).map((task) => {
              const lineText = task.xianlu
                ? `${task.line_code || '—'}（指定 ${task.xianlu}）`
                : task.line_code || '—'
              const retrying = retry.isPending && retry.variables === task.id
              return (
                <TableRow key={task.id}>
                  <TableCell className='max-w-44'>
                    <Button
                      variant='link'
                      size='sm'
                      className='h-auto max-w-40 justify-start truncate p-0 font-mono text-xs'
                      title={task.id}
                      onClick={() => setDetailId(task.id)}
                    >
                      {task.id}
                    </Button>
                  </TableCell>
                  <TableCell className='font-mono text-xs'>
                    {task.api_code}
                  </TableCell>
                  <TableCell className='text-xs'>{lineText}</TableCell>
                  <TableCell>
                    <TaskStatusBadge status={task.status} />
                  </TableCell>
                  <TableCell className='text-xs'>{task.attempts}</TableCell>
                  <TableCell className='text-muted-foreground text-xs whitespace-nowrap'>
                    {formatUnix(task.created_at)}
                  </TableCell>
                  <TableCell className='text-right'>
                    <div className='flex justify-end gap-1'>
                      <Button
                        variant='ghost'
                        size='sm'
                        onClick={() => setDetailId(task.id)}
                      >
                        详情
                      </Button>
                      {task.status === 'failed' ? (
                        <Button
                          variant='ghost'
                          size='sm'
                          disabled={retrying}
                          onClick={() => retry.mutate(task.id)}
                        >
                          {retrying ? (
                            <Loader2 className='animate-spin' />
                          ) : (
                            <RotateCcw />
                          )}
                          重试
                        </Button>
                      ) : null}
                    </div>
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </div>

      <div className='flex items-center justify-between gap-2'>
        <span className='text-muted-foreground text-xs'>
          第 {page} / {pageCount} 页
        </span>
        <div className='flex items-center gap-1.5'>
          <Button
            variant='outline'
            size='sm'
            disabled={page <= 1}
            onClick={() => setPage((prev) => Math.max(1, prev - 1))}
          >
            <ChevronLeft />
            上一页
          </Button>
          <Button
            variant='outline'
            size='sm'
            disabled={page >= pageCount}
            onClick={() => setPage((prev) => Math.min(pageCount, prev + 1))}
          >
            下一页
            <ChevronRight />
          </Button>
        </div>
      </div>

      <TaskDetailDialog
        taskId={detailId}
        onOpenChange={(open) => {
          if (!open) {
            setDetailId(null)
          }
        }}
      />
    </div>
  )
}
