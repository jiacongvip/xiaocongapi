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
import { useMutation } from '@tanstack/react-query'
import { FlaskConical, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { handleServerError } from '@/lib/handle-server-error'

import { testRunGateway } from '../api'
import { buildSampleInput, parseJsonObject } from '../lib/utils'
import type { GatewayConfig, GatewayWorkflow } from '../types'
import { Field, JsonBlock, LabeledSelect } from './common'

type TestRunDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  config: GatewayConfig
  workflow: GatewayWorkflow | null
}

function outcomeLabel(outcome?: string): string {
  if (outcome === 'success') {
    return '成功'
  }
  if (outcome === 'failed') {
    return '失败'
  }
  if (outcome === 'pending') {
    return '处理中'
  }
  return outcome || '—'
}

export function TestRunDialog(props: TestRunDialogProps) {
  const initialWorkflow =
    props.workflow ??
    props.config.workflows.find((item) => item.enabled) ??
    null
  const [apiCode, setApiCode] = useState(initialWorkflow?.apiCode ?? '')
  const [xianlu, setXianlu] = useState('__auto__')
  const [send, setSend] = useState(false)
  const [inputText, setInputText] = useState(() =>
    JSON.stringify(
      buildSampleInput(initialWorkflow?.inputSchema ?? []),
      null,
      2
    )
  )
  const [inputError, setInputError] = useState('')

  const mutation = useMutation({
    mutationFn: testRunGateway,
    onError: (error) => handleServerError(error),
  })

  const workflow = props.config.workflows.find(
    (item) => item.apiCode === apiCode
  )

  const workflowOptions = props.config.workflows.map((item) => ({
    value: item.apiCode,
    label: `${item.apiCode} · ${item.name}${item.enabled ? '' : '（已停用）'}`,
  }))

  const lineOptions = [
    { value: '__auto__', label: '自动（不传 xianlu，按默认分组权重）' },
    ...props.config.lines.map((line) => ({
      value: line.code,
      label: `${line.code} · ${line.name}${line.enabled ? '' : '（已停用）'}`,
    })),
  ]

  const changeWorkflow = (value: string) => {
    setApiCode(value)
    mutation.reset()
    const next = props.config.workflows.find((item) => item.apiCode === value)
    setInputText(
      JSON.stringify(buildSampleInput(next?.inputSchema ?? []), null, 2)
    )
    setInputError('')
  }

  const fillSample = () => {
    setInputText(
      JSON.stringify(buildSampleInput(workflow?.inputSchema ?? []), null, 2)
    )
    setInputError('')
  }

  const run = () => {
    if (!apiCode) {
      toast.error('请选择工作流')
      return
    }
    let input: Record<string, unknown>
    try {
      input = parseJsonObject(inputText, '输入参数')
    } catch (error) {
      const message =
        error instanceof Error ? error.message : '输入参数格式错误'
      setInputError(message)
      toast.error(message)
      return
    }
    setInputError('')
    mutation.mutate({
      apiCode,
      xianlu: xianlu === '__auto__' ? '' : xianlu,
      input,
      send,
    })
  }

  const result = mutation.data
  const groupName = (groupId: string) =>
    props.config.groups.find((group) => group.id === groupId)?.name ?? groupId

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title='试运行'
      description='按当前已保存的配置预览候选线路和翻译后的上游请求；打开「真实发送」会向上游提交一次任务（不轮询）。草稿改动请先保存配置。'
      contentClassName='sm:max-w-3xl'
      contentHeight='70vh'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            关闭
          </Button>
          <Button onClick={run} disabled={mutation.isPending}>
            {mutation.isPending ? (
              <Loader2 className='animate-spin' />
            ) : (
              <FlaskConical />
            )}
            运行试运行
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <div className='grid gap-3 sm:grid-cols-2'>
          <Field label='工作流'>
            <LabeledSelect
              value={apiCode}
              options={workflowOptions}
              onChange={changeWorkflow}
            />
          </Field>
          <Field
            label='指定线路 xianlu'
            hint='指定后优先走该线路，失败再同组切换'
          >
            <LabeledSelect
              value={xianlu}
              options={lineOptions}
              onChange={setXianlu}
            />
          </Field>
        </div>

        <Field label='输入参数（JSON，下游提交的字段）'>
          <Textarea
            className='min-h-40 font-mono text-xs'
            placeholder='{ }'
            value={inputText}
            onChange={(event) => setInputText(event.target.value)}
          />
          {inputError ? (
            <div className='text-destructive text-xs'>{inputError}</div>
          ) : null}
        </Field>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={fillSample}
          >
            按输入字段生成示例
          </Button>
          <label className='flex items-center gap-2 text-sm'>
            <Switch checked={send} onCheckedChange={setSend} />
            真实发送给上游（只提交一次，不轮询）
          </label>
        </div>

        {mutation.isError ? (
          <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border p-3 text-xs'>
            试运行失败：
            {mutation.error instanceof Error
              ? mutation.error.message
              : '请查看错误提示'}
          </div>
        ) : null}

        {result ? (
          <div className='space-y-4 border-t pt-4'>
            <div className='space-y-2'>
              <div className='text-sm font-semibold'>候选线路顺序</div>
              {result.candidates.length === 0 ? (
                <div className='text-muted-foreground text-xs'>
                  未匹配到可用候选线路
                </div>
              ) : (
                <div className='flex flex-wrap gap-2'>
                  {result.candidates.map((candidate, index) => (
                    <Badge key={candidate.lineCode} variant='secondary'>
                      {index + 1}. {candidate.lineCode} · {candidate.name} ·
                      权重 {candidate.weight} · {groupName(candidate.groupId)}
                    </Badge>
                  ))}
                </div>
              )}
            </div>

            {result.error ? (
              <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border p-3 text-xs'>
                {result.error}
              </div>
            ) : null}

            {result.outcome ? (
              <div className='flex items-center gap-2 text-sm'>
                <span className='text-muted-foreground'>判定结果：</span>
                <Badge
                  variant={
                    result.outcome === 'failed' ? 'destructive' : 'secondary'
                  }
                >
                  {outcomeLabel(result.outcome)}
                </Badge>
              </div>
            ) : null}

            {result.requestUrl ? (
              <div className='space-y-1'>
                <div className='text-sm font-medium'>上游请求</div>
                <div className='bg-muted/50 rounded-lg border p-2 font-mono text-xs break-all'>
                  {result.requestMethod} {result.requestUrl}
                </div>
              </div>
            ) : null}
            <JsonBlock label='请求头（已脱敏）' value={result.requestHeaders} />
            <JsonBlock label='请求体' value={result.requestBody} />
            {result.upstreamHttpStatus ? (
              <div className='text-sm'>
                <span className='text-muted-foreground'>上游 HTTP 状态：</span>
                <span className='font-mono'>{result.upstreamHttpStatus}</span>
              </div>
            ) : null}
            <JsonBlock label='上游原始返回' value={result.upstreamResponse} />
            <JsonBlock label='抽取字段' value={result.extracted} />
            <JsonBlock label='最终返回下游结构' value={result.output} />
          </div>
        ) : null}
      </div>
    </Dialog>
  )
}
