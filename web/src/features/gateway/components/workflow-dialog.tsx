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
import { Plus, X } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import {
  inputSourceOptions,
  mappingNodesToObject,
  OUTPUT_SOURCE_OPTIONS,
  parseMappingNodes,
  type MappingNode,
} from '../lib/mapping-visual'
import {
  DEFAULT_RESPONSE_FIELD_NAMES,
  joinStatusList,
  newLocalId,
  parseJsonObject,
  prettyJson,
  resolveResponseFieldNames,
  splitStatusList,
  toEditableFields,
  TYPE_OPTIONS,
  type EditableField,
} from '../lib/utils'
import type {
  GatewayBinding,
  GatewayConfig,
  GatewayInputField,
  GatewayLine,
  GatewayResponseFieldNames,
  GatewayResponseFields,
  GatewayResponseMode,
  GatewayType,
  GatewayWorkflow,
} from '../types'
import { Field, LabeledSelect } from './common'
import { InputSchemaEditor } from './input-schema-editor'
import { LineDialog } from './line-dialog'
import { MappingBuilder } from './mapping-builder'
import {
  WorkflowCanvas,
  type WorkflowSelection,
} from './workflow-canvas'

const RESPONSE_MODE_OPTIONS = [
  { value: 'sync', label: '同步直出' },
  { value: 'async', label: '异步轮询' },
  { value: 'auto', label: '自动识别' },
]

const RESPONSE_MODE_HINTS: Record<GatewayResponseMode, string> = {
  sync: '同步直出：提交后上游一次请求直接返回最终结果，不会进入轮询；请求等待上限由上游线路的「超时时间（秒）」控制。如上游仍返回等待中状态会提示改用异步轮询。',
  async: '异步轮询：上游先返回任务 ID 和状态，再按下面的轮询设置定时查询，直到成功或失败。',
  auto: '自动识别：返回成功结果时直接结束，只有拿到任务 ID 且尚未完成时才进入轮询。',
}

const RESPONSE_FIELD_ROWS: Array<{
  key: keyof GatewayResponseFieldNames
  pathKey: keyof GatewayResponseFields
  role: string
  placeholder: string
}> = [
  { key: 'code', pathKey: 'code', role: '业务码', placeholder: '如 code' },
  { key: 'id', pathKey: 'id', role: '任务 ID', placeholder: '如 task_id' },
  { key: 'status', pathKey: 'status', role: '状态', placeholder: '如 status' },
  {
    key: 'videoUrl',
    pathKey: 'videoUrl',
    role: '结果地址',
    placeholder: '如 data_url',
  },
  {
    key: 'ysData',
    pathKey: 'ysData',
    role: '原始数据',
    placeholder: '如 data（留空取整包）',
  },
]

type BindingDraft = {
  uid: string
  lineCode: string
  enabled: boolean
  priceQuota: string
  requestNodes: MappingNode[]
  rawMode: boolean
  rawText: string
  responseFields: GatewayResponseFields
  responseFieldNames: Required<GatewayResponseFieldNames>
  pendingText: string
  successText: string
  failedText: string
}

type WorkflowDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  workflow: GatewayWorkflow | null
  config: GatewayConfig
  onSave: (workflow: GatewayWorkflow) => void
  onCreateLine?: (line: GatewayLine) => void
}

function toBindingDraft(binding: GatewayBinding): BindingDraft {
  const requestMapping = binding.requestMapping ?? {}
  const parsed = parseMappingNodes(requestMapping)
  return {
    uid: newLocalId('bd_'),
    lineCode: binding.lineCode,
    enabled: binding.enabled,
    priceQuota:
      binding.priceQuota && binding.priceQuota > 0
        ? String(binding.priceQuota)
        : '',
    requestNodes: parsed ?? [],
    rawMode: parsed === null,
    rawText:
      parsed === null
        ? prettyJson(requestMapping) || JSON.stringify(requestMapping, null, 2)
        : '',
    responseFields: { ...binding.responseFields },
    responseFieldNames: resolveResponseFieldNames(binding.responseFieldNames),
    pendingText: joinStatusList(binding.statusMap?.pending),
    successText: joinStatusList(binding.statusMap?.success),
    failedText: joinStatusList(binding.statusMap?.failed),
  }
}

function cleanInputFields(fields: GatewayInputField[]): GatewayInputField[] {
  const out: GatewayInputField[] = []
  for (const field of fields) {
    const key = field.key.trim()
    if (!key) {
      continue
    }
    const children = cleanInputFields(field.children ?? [])
    const next: GatewayInputField = { key, type: field.type }
    if (field.required) {
      next.required = true
    }
    if (field.defaultValue !== undefined && field.defaultValue.trim() !== '') {
      next.defaultValue =
        field.type === 'string' ? field.defaultValue : field.defaultValue.trim()
    }
    if (children.length > 0) {
      next.children = children
    }
    out.push(next)
  }
  return out
}

const MAX_QUOTA = 2147483647

function parseQuotaInput(raw: string, label: string): number | null {
  const text = raw.trim()
  if (!text) {
    return 0
  }
  const value = Number(text)
  if (!Number.isFinite(value) || !Number.isInteger(value) || value < 0) {
    toast.error(`${label}必须是非负整数`)
    return null
  }
  if (value > MAX_QUOTA) {
    toast.error(`${label}不能超过 ${MAX_QUOTA}`)
    return null
  }
  return value
}

function RenderToggle(props: {
  rawMode: boolean
  onChange: (rawMode: boolean) => void
}) {
  return (
    <Button
      type='button'
      variant='outline'
      size='sm'
      onClick={() => props.onChange(!props.rawMode)}
    >
      {props.rawMode ? '切回可视化' : '高级 JSON'}
    </Button>
  )
}

export function WorkflowDialog(props: WorkflowDialogProps) {
  const workflow = props.workflow
  const [apiCode, setApiCode] = useState(workflow?.apiCode ?? '')
  const [name, setName] = useState(workflow?.name ?? '')
  const [type, setType] = useState<GatewayType>(workflow?.type ?? 'video')
  const [enabled, setEnabled] = useState(workflow?.enabled ?? true)
  const [responseMode, setResponseMode] = useState<GatewayResponseMode>(
    workflow?.responseMode ?? 'auto'
  )
  const [defaultGroupId, setDefaultGroupId] = useState(
    workflow?.defaultGroupId || '__none__'
  )
  const [priceQuota, setPriceQuota] = useState(
    workflow?.priceQuota && workflow.priceQuota > 0
      ? String(workflow.priceQuota)
      : ''
  )
  const [inputSchema, setInputSchema] = useState<EditableField[]>(() =>
    toEditableFields(workflow?.inputSchema ?? [])
  )
  const [bindings, setBindings] = useState<BindingDraft[]>(() =>
    (workflow?.bindings ?? []).map(toBindingDraft)
  )
  const [pollInterval, setPollInterval] = useState(
    String(workflow?.poll?.intervalSec || 3)
  )
  const [pollMax, setPollMax] = useState(
    String(workflow?.poll?.maxDurationSec || 1800)
  )
  const outputInit = parseMappingNodes(workflow?.outputTemplate ?? {})
  const [outputNodes, setOutputNodes] = useState<MappingNode[]>(
    outputInit ?? []
  )
  const [outputRawMode, setOutputRawMode] = useState(outputInit === null)
  const [outputRawText, setOutputRawText] = useState(
    outputInit === null
      ? JSON.stringify(workflow?.outputTemplate ?? {}, null, 2)
      : ''
  )
  const [panelOpen, setPanelOpen] = useState(true)
  const [lineDialogOpen, setLineDialogOpen] = useState(false)
  const [selected, setSelected] = useState<WorkflowSelection>(() =>
    workflow?.bindings?.length
      ? { kind: 'response' }
      : { kind: 'start' }
  )
  const [errors, setErrors] = useState<Record<string, string>>({})

  const groupOptions = [
    { value: '__none__', label: '不指定（按下游 xianlu 或线路分组）' },
    ...props.config.groups.map((group) => ({
      value: group.id,
      label: `${group.name}（${group.type}）`,
    })),
  ]

  const updateBinding = (uid: string, patch: Partial<BindingDraft>) => {
    setBindings((prev) =>
      prev.map((item) =>
        item.uid === uid ? { ...item, ...patch } : item
      )
    )
  }

  const appendBinding = (lineCode: string): string => {
    const draft: BindingDraft = {
      uid: newLocalId('bd_'),
      lineCode,
      enabled: true,
      priceQuota: '',
      requestNodes: [],
      rawMode: false,
      rawText: '',
      responseFields: {},
      responseFieldNames: resolveResponseFieldNames(),
      pendingText: '',
      successText: '',
      failedText: '',
    }
    setBindings((prev) => [...prev, draft])
    setSelected({ kind: 'binding', uid: draft.uid })
    setPanelOpen(true)
    return draft.uid
  }

  const addBinding = (): string | undefined => {
    const used = new Set(bindings.map((item) => item.lineCode))
    const nextLine = props.config.lines.find((line) => !used.has(line.code))
    if (nextLine) {
      return appendBinding(nextLine.code)
    }
    if (props.config.groups.length === 0) {
      toast.error('还没有线路分组，请先到「线路分组」新建分组，再新增上游线路')
      return undefined
    }
    setLineDialogOpen(true)
    return undefined
  }

  const handleCreateLine = (line: GatewayLine) => {
    props.onCreateLine?.(line)
    setLineDialogOpen(false)
    appendBinding(line.code)
    toast.success(`已新增上游线路 ${line.code}，并自动添加到新分支`)
  }

  const removeBinding = (uid: string) => {
    setBindings((prev) => prev.filter((item) => item.uid !== uid))
    setSelected({ kind: 'response' })
    setErrors({})
  }

  const lineOptionsFor = (currentCode: string) => {
    const usedElsewhere = new Set(
      bindings
        .filter((item) => item.lineCode !== currentCode)
        .map((item) => item.lineCode)
    )
    const options = [
      { value: '__none__', label: '请选择线路' },
      ...props.config.lines
        .filter((line) => !usedElsewhere.has(line.code))
        .map((line) => ({
          value: line.code,
          label: `${line.code} · ${line.name}`,
        })),
    ]
    if (currentCode && !options.some((item) => item.value === currentCode)) {
      options.push({
        value: currentCode,
        label: `${currentCode}（已删除）`,
      })
    }
    return options
  }

  const toggleBindingRaw = (binding: BindingDraft) => {
    if (binding.rawMode) {
      try {
        const parsedObj = parseJsonObject(
          binding.rawText,
          `线路 ${binding.lineCode || ''} 的请求映射`
        )
        const nodes = parseMappingNodes(parsedObj)
        if (nodes === null) {
          toast.error(
            '当前 JSON 里有数组或混合文本，可视化模式暂不支持，请继续用高级 JSON 编辑'
          )
          return
        }
        updateBinding(binding.uid, { rawMode: false, requestNodes: nodes })
      } catch (error) {
        toast.error(error instanceof Error ? error.message : 'JSON 格式错误')
      }
      return
    }
    try {
      const rawText = JSON.stringify(
        mappingNodesToObject(binding.requestNodes),
        null,
        2
      )
      updateBinding(binding.uid, { rawMode: true, rawText })
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : '请求映射格式错误'
      )
    }
  }

  const toggleOutputRaw = () => {
    if (outputRawMode) {
      try {
        const parsedObj = parseJsonObject(outputRawText, '返回模板')
        const nodes = parseMappingNodes(parsedObj)
        if (nodes === null) {
          toast.error(
            '当前 JSON 里有数组或混合文本，可视化模式暂不支持，请继续用高级 JSON 编辑'
          )
          return
        }
        setOutputRawMode(false)
        setOutputNodes(nodes)
      } catch (error) {
        toast.error(error instanceof Error ? error.message : 'JSON 格式错误')
      }
      return
    }
    setOutputRawMode(true)
    setOutputRawText(
      JSON.stringify(mappingNodesToObject(outputNodes), null, 2)
    )
  }

  const submit = () => {
    const trimmedApiCode = apiCode.trim()
    if (!trimmedApiCode) {
      toast.error('请填写工作流编码 api_code')
      return
    }
    const nextErrors: Record<string, string> = {}
    const workflowPriceQuota = parseQuotaInput(priceQuota, '默认扣费额度')
    if (workflowPriceQuota === null) {
      return
    }
    let outputTemplate: Record<string, unknown>
    try {
      outputTemplate = outputRawMode
        ? parseJsonObject(outputRawText, '返回模板')
        : mappingNodesToObject(outputNodes)
    } catch (error) {
      const message =
        error instanceof Error ? error.message : '返回模板格式错误'
      nextErrors.output = message
      setErrors(nextErrors)
      toast.error(message)
      return
    }
    const nextBindings: GatewayBinding[] = []
    const seenLines = new Set<string>()
    for (let index = 0; index < bindings.length; index += 1) {
      const binding = bindings[index]
      if (!binding.lineCode) {
        toast.error(`第 ${index + 1} 个字段分支还没选择线路`)
        return
      }
      if (seenLines.has(binding.lineCode)) {
        toast.error(`线路 ${binding.lineCode} 重复绑定`)
        return
      }
      seenLines.add(binding.lineCode)
      let requestMapping: Record<string, unknown>
      try {
        requestMapping = binding.rawMode
          ? parseJsonObject(
              binding.rawText,
              `线路 ${binding.lineCode} 的请求映射`
            )
          : mappingNodesToObject(binding.requestNodes)
      } catch (error) {
        const message =
          error instanceof Error ? error.message : '请求映射格式错误'
        nextErrors[`req-${binding.uid}`] = message
        setErrors(nextErrors)
        toast.error(message)
        return
      }
      const bindingPriceQuota = parseQuotaInput(
        binding.priceQuota,
        `线路 ${binding.lineCode} 的扣费额度`
      )
      if (bindingPriceQuota === null) {
        return
      }
      const fields = binding.responseFields
      const responseFieldNames = resolveResponseFieldNames(
        binding.responseFieldNames
      )
      const nameValues = Object.values(responseFieldNames)
      if (new Set(nameValues).size !== nameValues.length) {
        toast.error(`线路 ${binding.lineCode} 的返回变量名不能重复`)
        return
      }
      nextBindings.push({
        lineCode: binding.lineCode,
        enabled: binding.enabled,
        priceQuota: bindingPriceQuota > 0 ? bindingPriceQuota : undefined,
        requestMapping,
        responseFields: {
          code: (fields.code ?? '').trim(),
          id: (fields.id ?? '').trim(),
          status: (fields.status ?? '').trim(),
          videoUrl: (fields.videoUrl ?? '').trim(),
          ysData: (fields.ysData ?? '').trim(),
        },
        responseFieldNames,
        statusMap: {
          pending: splitStatusList(binding.pendingText),
          success: splitStatusList(binding.successText),
          failed: splitStatusList(binding.failedText),
        },
      })
    }
    const intervalSec = Math.max(
      1,
      Math.min(300, Math.floor(Number(pollInterval) || 3))
    )
    const maxDurationSec = Math.max(
      1,
      Math.min(86400, Math.floor(Number(pollMax) || 1800))
    )
    props.onSave({
      id: workflow?.id || newLocalId('wf_'),
      apiCode: trimmedApiCode,
      name: name.trim() || trimmedApiCode,
      type,
      enabled,
      defaultGroupId: defaultGroupId === '__none__' ? '' : defaultGroupId,
      responseMode,
      priceQuota: workflowPriceQuota > 0 ? workflowPriceQuota : undefined,
      inputSchema: cleanInputFields(inputSchema),
      bindings: nextBindings,
      outputTemplate,
      poll: { intervalSec, maxDurationSec },
    })
    props.onOpenChange(false)
  }

  const canAddBinding = props.config.groups.length > 0

  const renderStartPanel = () => (
    <div className='space-y-3'>
      <div>
        <div className='text-sm font-semibold'>开始 · 下游输入字段</div>
        <p className='text-muted-foreground mt-1 text-xs'>
          下游提交任务时可以带的字段，提交时按「必填」校验。字段路径会出现在请求映射的下拉选项里，例如
          qt_data.qt_A。
        </p>
      </div>
      <InputSchemaEditor fields={inputSchema} onChange={setInputSchema} />
    </div>
  )

  const renderBindingPanel = (binding: BindingDraft) => {
    const sourceOptions = inputSourceOptions(inputSchema)
    const idx = bindings.findIndex((item) => item.uid === binding.uid)
    let mappingPreviewText = ''
    if (!binding.rawMode) {
      try {
        mappingPreviewText = JSON.stringify(
          mappingNodesToObject(binding.requestNodes),
          null,
          2
        )
      } catch (error) {
        mappingPreviewText =
          error instanceof Error ? error.message : '请求映射格式错误'
      }
    }
    return (
      <div className='space-y-4'>
        <div>
          <div className='text-sm font-semibold'>线路判断与字段整理</div>
          <p className='text-muted-foreground mt-1 text-xs'>
            下游传的 xianlu 等于线路编码时走这个分支，再把下游字段整理成上游请求需要的字段。
          </p>
        </div>

        <Field label='所属上游线路'>
          <LabeledSelect
            value={binding.lineCode || '__none__'}
            options={lineOptionsFor(binding.lineCode)}
            onChange={(value) => {
              updateBinding(binding.uid, {
                lineCode: value === '__none__' ? '' : value,
              })
            }}
          />
        </Field>
        <label className='flex items-center gap-2 text-xs'>
          <Switch
            checked={binding.enabled}
            onCheckedChange={(checked) =>
              updateBinding(binding.uid, { enabled: checked })
            }
          />
          启用该分支
        </label>

        <Field
          label='线路扣费额度（额度/次）'
          hint='留空或填 0 时使用工作流默认扣费额度；该线路成本不同时可单独设置覆盖值'
        >
          <Input
            type='number'
            min={0}
            step={1}
            placeholder='留空使用工作流默认'
            value={binding.priceQuota}
            onChange={(event) =>
              updateBinding(binding.uid, { priceQuota: event.target.value })
            }
          />
        </Field>

        <div className='border-t pt-3'>
          <div className='flex items-start justify-between gap-2'>
            <div>
              <div className='text-sm font-semibold'>输出变量（请求字段）</div>
              <p className='text-muted-foreground mt-1 text-xs'>
                变量名就是发给上游的字段名；「引用下游字段」可带默认值，类型为对象时可以添加子节点。
              </p>
            </div>
            <RenderToggle
              rawMode={binding.rawMode}
              onChange={() => toggleBindingRaw(binding)}
            />
          </div>
          <div className='mt-3'>
            {binding.rawMode ? (
              <div className='space-y-2'>
                <Textarea
                  className='min-h-72 font-mono text-xs'
                  placeholder={REQUEST_PLACEHOLDER}
                  value={binding.rawText}
                  onChange={(event) =>
                    updateBinding(binding.uid, { rawText: event.target.value })
                  }
                />
                {errors[`req-${binding.uid}`] ? (
                  <div className='text-destructive text-xs'>
                    {errors[`req-${binding.uid}`]}
                  </div>
                ) : null}
              </div>
            ) : (
              <MappingBuilder
                mode='request'
                nodes={binding.requestNodes}
                sourceOptions={sourceOptions}
                onChange={(nodes) =>
                  updateBinding(binding.uid, { requestNodes: nodes })
                }
              />
            )}
          </div>
          {!binding.rawMode && mappingPreviewText ? (
            <div className='bg-muted/40 mt-3 rounded-lg border p-2.5'>
              <div className='text-muted-foreground mb-1 text-[11px]'>
                最终发给上游的结构预览
              </div>
              <pre className='max-h-48 overflow-auto font-mono text-[11px] leading-relaxed whitespace-pre-wrap'>
                {mappingPreviewText}
              </pre>
            </div>
          ) : null}
          <div className='text-muted-foreground mt-2 text-[11px]'>
            第 {idx + 1} 个分支
          </div>
        </div>
      </div>
    )
  }

  const renderResponsePanel = () => (
    <div className='space-y-4'>
      <div>
        <div className='text-sm font-semibold'>请求上游返回Json处理</div>
        <p className='text-muted-foreground mt-1 text-xs'>
          {responseMode === 'sync'
            ? '抽取上游最终返回的字段，整理成下游统一收到的结构；同步直出不需要配置任务状态和轮询。'
            : '抽取每条线路返回 JSON 里的关键字段，归类等待中 / 成功 / 失败，再按输出变量整理成下游统一收到的结构。'}
        </p>
      </div>

      <div className='bg-muted/40 text-muted-foreground rounded-lg border p-2.5 text-xs leading-relaxed'>
        {RESPONSE_MODE_HINTS[responseMode]}
      </div>

      <div className='space-y-3 border-t pt-3'>
        <div className='text-sm font-medium'>
          上游返回抽取（按线路，JSON 点路径）
        </div>
        {bindings.length === 0 ? (
          <div className='text-muted-foreground rounded-lg border border-dashed p-3 text-xs'>
            还没有线路分支，先在画布上添加线路分支再配置返回抽取。
          </div>
        ) : null}
        {bindings.map((binding, index) => (
          <div key={binding.uid} className='space-y-2 rounded-lg border p-2.5'>
            <div className='text-xs font-medium'>
              线路 {binding.lineCode || `#${index + 1}`}
            </div>
            <div className='space-y-1.5'>
              <div className='text-muted-foreground grid grid-cols-[48px_minmax(0,110px)_minmax(0,1fr)] items-center gap-1.5 text-[11px]'>
                <span>角色</span>
                <span>变量名（可改）</span>
                <span>上游 JSON 路径</span>
              </div>
              {RESPONSE_FIELD_ROWS.map((row) => (
                <div
                  key={row.key}
                  className='grid grid-cols-[48px_minmax(0,110px)_minmax(0,1fr)] items-center gap-1.5'
                >
                  <span className='text-muted-foreground truncate text-[11px]'>
                    {row.role}
                  </span>
                  <Input
                    aria-label={`${row.role}变量名`}
                    className='h-8 font-mono text-xs'
                    placeholder={DEFAULT_RESPONSE_FIELD_NAMES[row.key]}
                    value={binding.responseFieldNames[row.key] ?? ''}
                    onChange={(event) =>
                      updateBinding(binding.uid, {
                        responseFieldNames: {
                          ...binding.responseFieldNames,
                          [row.key]: event.target.value,
                        },
                      })
                    }
                  />
                  <Input
                    aria-label={`${row.role}上游路径`}
                    className='h-8 font-mono text-xs'
                    placeholder={row.placeholder}
                    value={binding.responseFields[row.pathKey] ?? ''}
                    onChange={(event) =>
                      updateBinding(binding.uid, {
                        responseFields: {
                          ...binding.responseFields,
                          [row.pathKey]: event.target.value,
                        },
                      })
                    }
                  />
                </div>
              ))}
              <div className='text-muted-foreground text-[11px]'>
                左边变量名用于返回模板里引用，例如把 video_url 改成 image_url 后写 {'{{image_url}}'}；留空恢复默认名，变量名不能重复。返回模板是工作流共用的，多条线路的自定义名请保持一致。
              </div>
            </div>
            <div className='grid gap-2'>
              <Field label='等待中状态（逗号分隔）'>
                <Input
                  className='h-8 font-mono text-xs'
                  placeholder='QUEUED, RUNNING'
                  value={binding.pendingText}
                  onChange={(event) =>
                    updateBinding(binding.uid, {
                      pendingText: event.target.value,
                    })
                  }
                />
              </Field>
              <Field label='成功状态（逗号分隔）'>
                <Input
                  className='h-8 font-mono text-xs'
                  placeholder='SUCCESS, SUCCEEDED'
                  value={binding.successText}
                  onChange={(event) =>
                    updateBinding(binding.uid, {
                      successText: event.target.value,
                    })
                  }
                />
              </Field>
              <Field label='失败状态（逗号分隔）'>
                <Input
                  className='h-8 font-mono text-xs'
                  placeholder='FAILED, ERROR'
                  value={binding.failedText}
                  onChange={(event) =>
                    updateBinding(binding.uid, {
                      failedText: event.target.value,
                    })
                  }
                />
              </Field>
            </div>
          </div>
        ))}
      </div>

      <div className='space-y-3 border-t pt-3'>
        <div className='flex items-start justify-between gap-2'>
          <div>
            <div className='text-sm font-medium'>输出变量（统一返回结构）</div>
            <p className='text-muted-foreground mt-1 text-xs'>
              可引用上游抽取变量 {'{{code}}'}、{'{{id}}'}、{'{{status}}'}、{'{{video_url}}'}、{'{{ys_data}}'}；线路里自定义了变量名时，也可以直接用自定义名（如 {'{{image_url}}'}）。ys_data 下可写子路径，如 ys_data.data.video_url。留空返回默认结构。
            </p>
          </div>
          <RenderToggle rawMode={outputRawMode} onChange={toggleOutputRaw} />
        </div>
        {outputRawMode ? (
          <div className='space-y-2'>
            <Textarea
              className='min-h-40 font-mono text-xs'
              placeholder={OUTPUT_PLACEHOLDER}
              value={outputRawText}
              onChange={(event) => setOutputRawText(event.target.value)}
            />
            {errors.output ? (
              <div className='text-destructive text-xs'>{errors.output}</div>
            ) : null}
          </div>
        ) : (
          <MappingBuilder
            mode='output'
            nodes={outputNodes}
            outputSourceOptions={outputSourceNames}
            onChange={setOutputNodes}
          />
        )}
      </div>

      {responseMode === 'sync' ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-3 text-xs'>
          同步直出无需轮询设置：上游一次请求直接返回最终结果，等待上限由上游线路的「超时时间（秒）」控制。
        </div>
      ) : (
        <div className='space-y-2 border-t pt-3'>
          <div className='text-sm font-medium'>轮询设置</div>
          <div className='grid gap-2 sm:grid-cols-2'>
            <Field label='轮询间隔（秒）' hint='默认 3 秒，任务提交后每隔多久查一次状态'>
              <Input
                type='number'
                min={1}
                max={300}
                value={pollInterval}
                onChange={(event) => setPollInterval(event.target.value)}
              />
            </Field>
            <Field label='最长轮询时长（秒）' hint='默认 1800'>
              <Input
                type='number'
                min={1}
                max={86400}
                value={pollMax}
                onChange={(event) => setPollMax(event.target.value)}
              />
            </Field>
          </div>
        </div>
      )}
    </div>
  )

  const selectedBinding =
    selected.kind === 'binding'
      ? bindings.find((item) => item.uid === selected.uid)
      : undefined

  const outputSourceNames = [
    ...new Set([
      ...OUTPUT_SOURCE_OPTIONS,
      ...bindings.flatMap((binding) =>
        Object.values(resolveResponseFieldNames(binding.responseFieldNames))
      ),
    ]),
  ]

  return (
    <>
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={workflow ? `编辑工作流 · ${workflow.apiCode}` : '新增工作流'}
      description='点击画布节点，在右侧配置输入字段、线路字段整理和返回处理。'
      contentClassName='sm:max-w-[1500px]'
      contentHeight='calc(88vh - 8rem)'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={submit}>确定</Button>
        </>
      }
    >
      <div className='flex h-full min-h-0 flex-col gap-3'>
        <div className='grid gap-2 sm:grid-cols-3 lg:grid-cols-7'>
          <Field label='工作流编码 api_code'>
            <Input
              className='h-8 font-mono'
              placeholder='video_generate'
              value={apiCode}
              onChange={(event) => setApiCode(event.target.value)}
            />
          </Field>
          <Field label='工作流名称'>
            <Input
              className='h-8'
              placeholder='音频驱动视频生成'
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </Field>
          <Field label='业务类型'>
            <LabeledSelect
              className='h-8'
              value={type}
              options={TYPE_OPTIONS}
              onChange={(value) => setType(value as GatewayType)}
            />
          </Field>
          <Field label='响应模式'>
            <LabeledSelect
              className='h-8'
              value={responseMode}
              options={RESPONSE_MODE_OPTIONS}
              onChange={(value) =>
                setResponseMode(value as GatewayResponseMode)
              }
            />
          </Field>
          <Field
            label='默认扣费额度（额度/次）'
            hint='每次成功任务扣除的额度，0 或留空表示不扣费；线路分支可单独覆盖'
          >
            <Input
              className='h-8'
              type='number'
              min={0}
              step={1}
              placeholder='0 或留空不扣费'
              value={priceQuota}
              onChange={(event) => setPriceQuota(event.target.value)}
            />
          </Field>
          <Field label='默认分组'>
            <LabeledSelect
              className='h-8'
              value={defaultGroupId}
              options={groupOptions}
              onChange={setDefaultGroupId}
            />
          </Field>
          <Field label='是否启用'>
            <div className='flex h-8 items-center'>
              <Switch checked={enabled} onCheckedChange={setEnabled} />
            </div>
          </Field>
        </div>

        <div className='flex min-h-0 flex-1 flex-col gap-2'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <div className='text-muted-foreground text-xs'>
              工作流画布 · 拖动节点自由摆放，点击节点在右侧浮层设置字段
            </div>
            <div className='flex items-center gap-2'>
              {!panelOpen ? (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  onClick={() => setPanelOpen(true)}
                >
                  显示属性面板
                </Button>
              ) : null}
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={!canAddBinding}
                onClick={() => addBinding()}
              >
                <Plus />
                添加线路分支
              </Button>
            </div>
          </div>
          <div className='relative flex min-h-0 flex-1'>
            <WorkflowCanvas
              storageKey={workflow?.id ?? 'new'}
              inputFields={inputSchema}
              bindings={bindings.map((binding) => ({
                uid: binding.uid,
                lineCode: binding.lineCode,
                enabled: binding.enabled,
                nodes: binding.requestNodes,
                responseNames: Object.values(
                  resolveResponseFieldNames(binding.responseFieldNames)
                ),
              }))}
              outputNodes={outputNodes}
              selected={selected}
              onSelect={(selection) => {
                setSelected(selection)
                setPanelOpen(true)
              }}
              onAddBinding={addBinding}
              onRemoveBinding={removeBinding}
              canAddBinding={canAddBinding}
              rightInset={panelOpen ? 424 : 0}
            />
            {panelOpen ? (
              <aside className='bg-background/95 absolute top-3 right-3 bottom-3 z-30 flex w-[400px] max-w-[calc(100%-24px)] flex-col overflow-hidden rounded-2xl border shadow-2xl backdrop-blur-md'>
                <div className='bg-muted/40 flex shrink-0 items-center justify-between border-b px-4 py-2'>
                  <span className='text-muted-foreground text-xs font-medium tracking-wide'>
                    节点属性
                  </span>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    aria-label='收起属性面板'
                    className='-mr-1.5 size-7'
                    onClick={() => setPanelOpen(false)}
                  >
                    <X />
                  </Button>
                </div>
                <div className='min-h-0 flex-1 overflow-y-auto p-4'>
                  {selected.kind === 'start' ? renderStartPanel() : null}
                  {selected.kind === 'binding' && selectedBinding
                    ? renderBindingPanel(selectedBinding)
                    : null}
                  {selected.kind === 'response' ||
                  (selected.kind === 'binding' && !selectedBinding)
                    ? renderResponsePanel()
                    : null}
                </div>
              </aside>
            ) : null}
          </div>
        </div>
      </div>
    </Dialog>
    {lineDialogOpen ? (
      <LineDialog
        open
        onOpenChange={(open) => {
          if (!open) {
            setLineDialogOpen(false)
          }
        }}
        line={null}
        groups={props.config.groups}
        onSave={handleCreateLine}
      />
    ) : null}
    </>
  )
}

const REQUEST_PLACEHOLDER = `{
  "model": "{{model}}",
  "audio_url": "{{audio_url}}",
  "prompt": "{{prompt | default: 默认提示词}}",
  "seconds": "{{seconds | default: 5}}",
  "qt_data": {
    "cesA": "{{qt_data.qt_A}}",
    "cesB": "{{qt_data.qt_b}}"
  }
}`

const OUTPUT_PLACEHOLDER = `{
  "code": "{{code}}",
  "id": "{{id}}",
  "status": "{{status}}",
  "video_url": "{{video_url}}",
  "ys_data": "{{ys_data}}"
}`