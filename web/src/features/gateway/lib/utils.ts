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
import dayjs from 'dayjs'

import type {
  GatewayConfig,
  GatewayInputField,
  GatewayInputFieldType,
  GatewayResponseFieldNames,
  GatewayType,
} from '../types'

export const DEFAULT_RESPONSE_FIELD_NAMES = {
  code: 'code',
  id: 'id',
  status: 'status',
  videoUrl: 'video_url',
  ysData: 'ys_data',
} as const

export function resolveResponseFieldNames(
  names?: GatewayResponseFieldNames | null
): Required<GatewayResponseFieldNames> {
  return {
    code: names?.code?.trim() || DEFAULT_RESPONSE_FIELD_NAMES.code,
    id: names?.id?.trim() || DEFAULT_RESPONSE_FIELD_NAMES.id,
    status: names?.status?.trim() || DEFAULT_RESPONSE_FIELD_NAMES.status,
    videoUrl:
      names?.videoUrl?.trim() || DEFAULT_RESPONSE_FIELD_NAMES.videoUrl,
    ysData: names?.ysData?.trim() || DEFAULT_RESPONSE_FIELD_NAMES.ysData,
  }
}

export type EditableField = Omit<GatewayInputField, 'children'> & {
  uid: string
  children?: EditableField[]
}

export function toEditableFields(fields: GatewayInputField[]): EditableField[] {
  return fields.map((field) => ({
    ...field,
    uid: newLocalId('fld_'),
    children: field.children ? toEditableFields(field.children) : undefined,
  }))
}

export const EMPTY_CONFIG: GatewayConfig = {
  version: 1,
  updatedAt: 0,
  groups: [],
  lines: [],
  workflows: [],
}

// Go nil slices marshal to null; keep the admin UI tolerant of empty arrays.
export function normalizeGatewayConfig(
  config?: GatewayConfig | null
): GatewayConfig {
  const safe = config ?? EMPTY_CONFIG
  return {
    ...safe,
    version: safe.version || 1,
    updatedAt: safe.updatedAt || 0,
    groups: Array.isArray(safe.groups) ? safe.groups : [],
    lines: Array.isArray(safe.lines) ? safe.lines : [],
    workflows: Array.isArray(safe.workflows) ? safe.workflows : [],
  }
}

export const TYPE_OPTIONS: Array<{ value: GatewayType; label: string }> = [
  { value: 'video', label: '视频' },
  { value: 'audio', label: '音频' },
  { value: 'image', label: '图像' },
  { value: 'text', label: '文本' },
  { value: 'other', label: '其他' },
]

export const PROTOCOL_OPTIONS = [
  { value: 'http', label: '通用 HTTP' },
  { value: 'niwa', label: '拟娲' },
]

export const AUTH_MODE_OPTIONS = [
  { value: 'header', label: '请求头' },
  { value: 'query', label: '查询参数' },
]

export const INPUT_FIELD_TYPE_OPTIONS: Array<{
  value: GatewayInputFieldType
  label: string
}> = [
  { value: 'string', label: '字符串' },
  { value: 'number', label: '数字' },
  { value: 'boolean', label: '布尔' },
  { value: 'object', label: '对象' },
  { value: 'array', label: '数组' },
]

export const TASK_STATUS_OPTIONS = [
  { value: '__all__', label: '全部状态' },
  { value: 'pending', label: '等待中' },
  { value: 'running', label: '执行中' },
  { value: 'success', label: '成功' },
  { value: 'failed', label: '失败' },
]

const TYPE_LABELS: Record<string, string> = {
  video: '视频',
  audio: '音频',
  image: '图像',
  text: '文本',
  other: '其他',
}

const STATUS_LABELS: Record<string, string> = {
  pending: '等待中',
  running: '执行中',
  success: '成功',
  failed: '失败',
}

export function typeLabel(type: string): string {
  return TYPE_LABELS[type] ?? type ?? '其他'
}

export function protocolLabel(protocol?: string): string {
  return protocol === 'niwa' ? '拟娲' : '通用 HTTP'
}

export function taskStatusLabel(status: string): string {
  return STATUS_LABELS[status] ?? status
}

export function cloneConfig(config: GatewayConfig): GatewayConfig {
  return structuredClone(config)
}

export function newLocalId(prefix: string): string {
  return prefix + Math.random().toString(36).slice(2, 10)
}

export function parseJsonObject(
  text: string,
  label: string
): Record<string, unknown> {
  const trimmed = text.trim()
  if (!trimmed) {
    return {}
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(trimmed)
  } catch (error) {
    const reason = error instanceof Error ? error.message : '解析失败'
    throw new Error(`${label} 不是合法的 JSON：${reason}`)
  }
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error(`${label} 必须是 JSON 对象`)
  }
  return parsed as Record<string, unknown>
}

export function prettyJson(value: unknown): string {
  if (value === undefined || value === null) {
    return ''
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (!trimmed) {
      return ''
    }
    try {
      return JSON.stringify(JSON.parse(trimmed), null, 2)
    } catch {
      return value
    }
  }
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}

export function formatUnix(seconds?: number): string {
  if (!seconds) {
    return '—'
  }
  return dayjs.unix(seconds).format('YYYY-MM-DD HH:mm:ss')
}

export function splitStatusList(text: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const part of text.split(/[\s,，;；]+/)) {
    const value = part.trim()
    if (value && !seen.has(value)) {
      seen.add(value)
      out.push(value)
    }
  }
  return out
}

export function joinStatusList(list?: string[]): string {
  return (list ?? []).join(', ')
}

function sampleFieldValue(field: GatewayInputField): unknown {
  switch (field.type) {
    case 'number':
      return 0
    case 'boolean':
      return false
    case 'object': {
      const out: Record<string, unknown> = {}
      for (const child of field.children ?? []) {
        if (child.key) {
          out[child.key] = sampleFieldValue(child)
        }
      }
      return out
    }
    case 'array':
      return []
    default:
      return ''
  }
}

export function buildSampleInput(
  fields: GatewayInputField[]
): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const field of fields) {
    if (field.key) {
      out[field.key] = sampleFieldValue(field)
    }
  }
  return out
}
