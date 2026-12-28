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
import { useState } from 'react'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import {
  AUTH_MODE_OPTIONS,
  newLocalId,
  parseJsonObject,
  PROTOCOL_OPTIONS,
  TYPE_OPTIONS,
} from '../lib/utils'
import type {
  GatewayAuthMode,
  GatewayGroup,
  GatewayLine,
  GatewayProtocol,
  GatewayType,
} from '../types'
import { Field, LabeledSelect } from './common'

type LineDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  line: GatewayLine | null
  groups: GatewayGroup[]
  onSave: (line: GatewayLine) => void
}

export function LineDialog(props: LineDialogProps) {
  const provider = props.line?.provider
  const [code, setCode] = useState(props.line?.code ?? '')
  const [name, setName] = useState(props.line?.name ?? '')
  const [type, setType] = useState<GatewayType>(props.line?.type ?? 'video')
  const [groupId, setGroupId] = useState(
    props.line?.groupId ?? props.groups[0]?.id ?? ''
  )
  const [weight, setWeight] = useState(String(props.line?.weight ?? 100))
  const [enabled, setEnabled] = useState(props.line?.enabled ?? true)
  const [baseUrl, setBaseUrl] = useState(provider?.baseUrl ?? '')
  const [protocol, setProtocol] = useState<GatewayProtocol>(
    provider?.protocol ?? 'http'
  )
  const [taskPath, setTaskPath] = useState(provider?.taskPath || '/v1/generate')
  const [pollPath, setPollPath] = useState(
    provider?.pollPath || '/v1/tasks/{remote_id}'
  )
  const [timeoutSec, setTimeoutSec] = useState(
    String(provider?.timeoutSec || 30)
  )
  const [apiKey, setApiKey] = useState(provider?.apiKey ?? '')
  const [apiSecret, setApiSecret] = useState(provider?.apiSecret ?? '')
  const [callbackSecret, setCallbackSecret] = useState(
    provider?.callbackSecret ?? ''
  )
  const [authMode, setAuthMode] = useState<GatewayAuthMode>(
    provider?.auth?.mode ?? 'header'
  )
  const [headerName, setHeaderName] = useState(
    provider?.auth?.headerName || 'Authorization'
  )
  const [prefix, setPrefix] = useState(provider?.auth?.prefix ?? 'Bearer ')
  const [queryKey, setQueryKey] = useState(
    provider?.auth?.queryKey || 'api_key'
  )
  const [headersText, setHeadersText] = useState(
    provider?.headers && Object.keys(provider.headers).length > 0
      ? JSON.stringify(provider.headers, null, 2)
      : ''
  )

  const hasStoredSecret = Boolean(provider?.apiKey)

  const submit = () => {
    const trimmedCode = code.trim()
    if (!trimmedCode) {
      toast.error('请填写线路编码')
      return
    }
    if (!groupId) {
      toast.error('请选择所属分组')
      return
    }
    const trimmedBaseUrl = baseUrl.trim().replace(/\/+$/, '')
    if (!/^https?:\/\/[^\s/]+/i.test(trimmedBaseUrl)) {
      toast.error('接口地址必须是有效的 http/https 地址')
      return
    }
    let headers: Record<string, string> | undefined
    try {
      const parsed = parseJsonObject(headersText, '附加请求头')
      const entries = Object.entries(parsed)
      if (entries.length > 0) {
        headers = {}
        for (const [key, value] of entries) {
          headers[key] = typeof value === 'string' ? value : String(value)
        }
      }
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '附加请求头格式错误')
      return
    }
    const timeout = Math.max(
      1,
      Math.min(300, Math.floor(Number(timeoutSec) || 30))
    )
    const parsedWeight = Math.max(1, Math.floor(Number(weight) || 100))
    const auth =
      authMode === 'query'
        ? { mode: 'query' as const, queryKey: queryKey.trim() || 'api_key' }
        : {
            mode: 'header' as const,
            headerName: headerName.trim() || 'Authorization',
            prefix,
          }
    props.onSave({
      id: props.line?.id || newLocalId('line_'),
      code: trimmedCode,
      name: name.trim() || trimmedCode,
      type,
      groupId,
      weight: parsedWeight,
      enabled,
      provider: {
        baseUrl: trimmedBaseUrl,
        protocol,
        apiKey: apiKey.trim(),
        apiSecret: apiSecret.trim(),
        callbackSecret: callbackSecret.trim(),
        taskPath: taskPath.trim() || '/v1/generate',
        pollPath: pollPath.trim() || '/v1/tasks/{remote_id}',
        auth,
        ...(headers ? { headers } : {}),
        timeoutSec: timeout,
      },
    })
    props.onOpenChange(false)
  }

  const groupOptions = props.groups.map((group) => ({
    value: group.id,
    label: `${group.name}（${group.type}）`,
  }))

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={props.line ? `编辑上游线路 · ${props.line.code}` : '新增上游线路'}
      description='每条线路对应一个上游服务商的接口地址与鉴权方式，字段映射在工作流里按线路分别配置。'
      contentClassName='sm:max-w-3xl'
      contentHeight='68vh'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={submit}>确定</Button>
        </>
      }
    >
      <div className='space-y-5'>
        <div className='space-y-3'>
          <div className='text-sm font-semibold'>基本信息</div>
          <div className='grid gap-3 sm:grid-cols-2'>
            <Field label='线路编码' hint='下游通过 xianlu 传这个编码，全局唯一'>
              <Input
                className='font-mono'
                placeholder='例如 line_a'
                value={code}
                onChange={(event) => setCode(event.target.value)}
              />
            </Field>
            <Field label='线路名称'>
              <Input
                placeholder='例如 供应商A-视频生成'
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            </Field>
            <Field label='线路类型'>
              <LabeledSelect
                value={type}
                options={TYPE_OPTIONS}
                onChange={(value) => setType(value as GatewayType)}
              />
            </Field>
            <Field label='所属分组'>
              <LabeledSelect
                value={groupId}
                options={groupOptions}
                onChange={setGroupId}
              />
            </Field>
            <Field label='权重' hint='同组内权重越大越优先，默认 100'>
              <Input
                type='number'
                min={1}
                value={weight}
                onChange={(event) => setWeight(event.target.value)}
              />
            </Field>
            <Field label='是否启用'>
              <div className='flex h-8 items-center'>
                <Switch checked={enabled} onCheckedChange={setEnabled} />
              </div>
            </Field>
          </div>
        </div>

        <div className='space-y-3 border-t pt-4'>
          <div className='text-sm font-semibold'>上游接口</div>
          <div className='grid gap-3 sm:grid-cols-2'>
            <Field label='接口地址' className='sm:col-span-2'>
              <Input
                className='font-mono'
                placeholder='https://api.example.com'
                value={baseUrl}
                onChange={(event) => setBaseUrl(event.target.value)}
              />
            </Field>
            <Field label='接口协议'>
              <LabeledSelect
                value={protocol}
                options={PROTOCOL_OPTIONS}
                onChange={(value) => setProtocol(value as GatewayProtocol)}
              />
            </Field>
            <Field
              label='超时时间（秒）'
              hint='单次上游请求超时，默认 30，最大 300'
            >
              <Input
                type='number'
                min={1}
                max={300}
                value={timeoutSec}
                onChange={(event) => setTimeoutSec(event.target.value)}
              />
            </Field>
            <Field
              label='任务接口路径'
              hint='提交任务：POST baseUrl + 任务路径'
            >
              <Input
                className='font-mono'
                placeholder='/v1/generate'
                value={taskPath}
                onChange={(event) => setTaskPath(event.target.value)}
              />
            </Field>
            <Field
              label='轮询接口路径'
              hint='查询任务：GET baseUrl + 轮询路径，{remote_id}、{task_id} 或 {id} 会替换为上游任务 ID'
            >
              <Input
                className='font-mono'
                placeholder='/v1/tasks/{remote_id}'
                value={pollPath}
                onChange={(event) => setPollPath(event.target.value)}
              />
            </Field>
          </div>
        </div>

        <div className='space-y-3 border-t pt-4'>
          <div className='text-sm font-semibold'>鉴权与密钥</div>
          <div className='grid gap-3 sm:grid-cols-3'>
            <Field label='API Key' hint='留空保持原值，后台脱敏回显'>
              <Input
                className='font-mono'
                autoComplete='new-password'
                placeholder={hasStoredSecret ? '已保存，留空不变' : 'sk-...'}
                value={apiKey}
                onChange={(event) => setApiKey(event.target.value)}
              />
            </Field>
            <Field label='API Secret'>
              <Input
                className='font-mono'
                autoComplete='new-password'
                placeholder='可选'
                value={apiSecret}
                onChange={(event) => setApiSecret(event.target.value)}
              />
            </Field>
            <Field label='回调密钥' hint='预留，二期回调使用'>
              <Input
                className='font-mono'
                autoComplete='new-password'
                placeholder='可选'
                value={callbackSecret}
                onChange={(event) => setCallbackSecret(event.target.value)}
              />
            </Field>
          </div>
          <div className='grid gap-3 sm:grid-cols-3'>
            <Field label='鉴权方式'>
              <LabeledSelect
                value={authMode}
                options={AUTH_MODE_OPTIONS}
                onChange={(value) => setAuthMode(value as GatewayAuthMode)}
              />
            </Field>
            {authMode === 'query' ? (
              <Field label='查询参数名' hint='以 ?参数名=API Key 方式传递'>
                <Input
                  className='font-mono'
                  value={queryKey}
                  onChange={(event) => setQueryKey(event.target.value)}
                />
              </Field>
            ) : (
              <>
                <Field label='请求头名称'>
                  <Input
                    className='font-mono'
                    value={headerName}
                    onChange={(event) => setHeaderName(event.target.value)}
                  />
                </Field>
                <Field
                  label='值前缀'
                  hint='Authorization 默认 Bearer 加一个空格'
                >
                  <Input
                    className='font-mono'
                    value={prefix}
                    onChange={(event) => setPrefix(event.target.value)}
                  />
                </Field>
              </>
            )}
          </div>
          <Field
            label='附加请求头（JSON 对象，可选）'
            hint='例如 {"X-Api-Version": "2024-01"}，会原样带到提交与轮询请求上。'
          >
            <Textarea
              className='min-h-20 font-mono text-xs'
              placeholder='{ }'
              value={headersText}
              onChange={(event) => setHeadersText(event.target.value)}
            />
          </Field>
        </div>
      </div>
    </Dialog>
  )
}
