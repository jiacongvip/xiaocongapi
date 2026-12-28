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
import type { GatewayInputField } from '../types'
import { newLocalId, type EditableField } from './utils'

export type MappingValueType =
  | 'string'
  | 'number'
  | 'boolean'
  | 'object'
  | 'array'

export type MappingArrayFormat =
  | 'image_url'
  | 'type_url'
  | 'references'
  | 'media_switch'
  | 'url'
  | 'custom'

export type MappingArrayMode = 'map' | 'concat'

export type MappingTypeMap = {
  image: string
  video: string
  audio: string
}

export function createMappingTypeMap(): MappingTypeMap {
  return { image: '', video: '', audio: '' }
}

export type MappingConcatPart = {
  uid: string
  kind: 'literal' | 'array'
  literal: string
  source: string
  arrayFormat: MappingArrayFormat
  arrayCustomTemplate: string
  filterField: string
  filterValue: string
  typeMap?: MappingTypeMap
}

export type MappingNode = {
  uid: string
  key: string
  type: MappingValueType
  source: string
  defaultValue: string
  children?: MappingNode[]
  arrayMode?: MappingArrayMode
  arrayFormat?: MappingArrayFormat
  arrayCustomTemplate?: string
  filterField?: string
  filterValue?: string
  concatParts?: MappingConcatPart[]
  typeMap?: MappingTypeMap
  omitWhenEmpty?: boolean
}

export const MAPPING_TYPE_OPTIONS: Array<{
  value: MappingValueType
  label: string
}> = [
  { value: 'string', label: 'str' },
  { value: 'number', label: 'num' },
  { value: 'boolean', label: 'bool' },
  { value: 'object', label: '{} 对象' },
]

export const ARRAY_FORMAT_OPTIONS: Array<{
  value: MappingArrayFormat
  label: string
}> = [
  { value: 'image_url', label: 'image_url 结构' },
  { value: 'type_url', label: 'type + url 结构' },
  { value: 'references', label: 'references 素材结构' },
  { value: 'media_switch', label: '按媒体类型分结构（content 项）' },
  { value: 'url', label: '纯 URL 字符串' },
  { value: 'custom', label: '自定义模板' },
]

export const DEFAULT_CUSTOM_ARRAY_TEMPLATE =
  '{\n  "type": "image",\n  "url": "{{item.url}}"\n}'

export function createMappingConcatPart(
  kind: MappingConcatPart['kind']
): MappingConcatPart {
  return {
    uid: newLocalId('cp_'),
    kind,
    literal:
      kind === 'literal'
        ? '{\n  "type": "text",\n  "text": "{{prompt}}"\n}'
        : '',
    source: '',
    arrayFormat: kind === 'array' ? 'media_switch' : 'custom',
    arrayCustomTemplate: DEFAULT_CUSTOM_ARRAY_TEMPLATE,
    filterField: '',
    filterValue: '',
    typeMap: createMappingTypeMap(),
  }
}

export const OUTPUT_SOURCE_OPTIONS = [
  'code',
  'id',
  'status',
  'video_url',
  'ys_data',
]

const SINGLE_PLACEHOLDER_RE = /^\{\{\s*([^{}|]+?)\s*\}\}$/
const ITEM_URL_PLACEHOLDER_RE = /^\{\{\s*item\.(?:url|image_url)\s*\}\}$/
const DEFAULT_PLACEHOLDER_RE =
  /^\{\{\s*([^{}|]+?)\s*\|\s*default:\s*([\s\S]*?)\s*\}\}$/

export function createMappingNode(
  partial?: Partial<MappingNode>
): MappingNode {
  return {
    uid: newLocalId('map_'),
    key: '',
    type: 'string',
    source: '',
    defaultValue: '',
    ...partial,
  }
}

function parseLeaf(value: unknown): MappingNode | null {
  if (value === null || value === undefined) {
    return createMappingNode()
  }
  if (typeof value === 'number') {
    return createMappingNode({
      type: 'number',
      defaultValue: String(value),
    })
  }
  if (typeof value === 'boolean') {
    return createMappingNode({
      type: 'boolean',
      defaultValue: String(value),
    })
  }
  if (typeof value === 'string') {
    const single = SINGLE_PLACEHOLDER_RE.exec(value)
    if (single) {
      return createMappingNode({ source: single[1].trim() })
    }
    const withDefault = DEFAULT_PLACEHOLDER_RE.exec(value)
    if (withDefault) {
      return createMappingNode({
        source: withDefault[1].trim(),
        defaultValue: withDefault[2].trim(),
      })
    }
    if (value.includes('{{')) {
      return null
    }
    return createMappingNode({ defaultValue: value })
  }
  if (Array.isArray(value)) {
    return null
  }
  if (typeof value === 'object') {
    const record = value as Record<string, unknown>
    const children: MappingNode[] = []
    for (const [childKey, childValue] of Object.entries(record)) {
      const child = parseMappingValue(childKey, childValue)
      if (!child) {
        return null
      }
      children.push(child)
    }
    return createMappingNode({ type: 'object', children })
  }
  return null
}

function extractArrayMapSource(expr: unknown): string | null {
  if (typeof expr !== 'string') {
    return null
  }
  const trimmed = expr.trim()
  if (!trimmed) {
    return null
  }
  const match = SINGLE_PLACEHOLDER_RE.exec(trimmed)
  if (!match) {
    return null
  }
  const path = match[1].split('|')[0]?.trim()
  return path || null
}

function isItemURLPlaceholder(value: unknown): boolean {
  return typeof value === 'string' && ITEM_URL_PLACEHOLDER_RE.test(value.trim())
}

function detectArrayFormat(template: unknown): MappingArrayFormat {
  if (isItemURLPlaceholder(template)) {
    return 'url'
  }
  if (template !== null && typeof template === 'object' && !Array.isArray(template)) {
    const record = template as Record<string, unknown>
    if (
      record.$switch === '{{item.type}}' &&
      record.cases !== null &&
      typeof record.cases === 'object' &&
      !Array.isArray(record.cases)
    ) {
      const cases = record.cases as Record<string, unknown>
      if (cases.image && cases.video && cases.audio) {
        return 'media_switch'
      }
    }
    const keys = Object.keys(record).sort()
    if (
      keys.length === 1 &&
      keys[0] === 'image_url' &&
      isItemURLPlaceholder(record.image_url)
    ) {
      return 'image_url'
    }
    if (
      keys.length === 2 &&
      keys[0] === 'type' &&
      keys[1] === 'url' &&
      record.type === 'image' &&
      isItemURLPlaceholder(record.url)
    ) {
      return 'type_url'
    }
    if (
      (keys.length === 2 || keys.length === 3) &&
      (keys.length === 2 || keys[0] === 'name') &&
      keys.includes('type') &&
      keys.includes('url') &&
      isReferenceTypeTemplate(record.type) &&
      isItemURLPlaceholder(record.url) &&
      (record.name === undefined || record.name === '{{item.name}}')
    ) {
      return 'references'
    }
  }
  return 'custom'
}

function isReferenceTypeTemplate(value: unknown): boolean {
  if (value === '{{item.type}}') {
    return true
  }
  if (value !== null && typeof value === 'object' && !Array.isArray(value)) {
    const record = value as Record<string, unknown>
    if (record.$switch !== '{{item.type}}') {
      return false
    }
    if (
      record.cases === null ||
      typeof record.cases !== 'object' ||
      Array.isArray(record.cases)
    ) {
      return false
    }
    const entries = Object.entries(record.cases as Record<string, unknown>)
    if (entries.length === 0 || entries.some(([, item]) => typeof item !== 'string')) {
      return false
    }
    return record.default === undefined || record.default === '{{item.type}}'
  }
  return false
}

function parseTypeMapFromTemplate(template: unknown): MappingTypeMap {
  const result = createMappingTypeMap()
  if (template === null || typeof template !== 'object' || Array.isArray(template)) {
    return result
  }
  const record = template as Record<string, unknown>
  if (record.cases === null || typeof record.cases !== 'object' || Array.isArray(record.cases)) {
    return result
  }
  const cases = record.cases as Record<string, unknown>
  const keys: Array<keyof MappingTypeMap> = ['image', 'video', 'audio']
  for (const key of keys) {
    if (typeof cases[key] === 'string') {
      result[key] = cases[key]
    }
  }
  return result
}

function referenceTypeTemplate(
  node: Pick<MappingNode, 'typeMap'>
): unknown {
  const cases: Record<string, string> = {}
  for (const key of ['image', 'video', 'audio'] as const) {
    const mapped = node.typeMap?.[key]?.trim()
    if (mapped) {
      cases[key] = mapped
    }
  }
  if (Object.keys(cases).length === 0) {
    return '{{item.type}}'
  }
  return {
    $switch: '{{item.type}}',
    cases,
    default: '{{item.type}}',
  }
}

function parseArrayFilter(
  rawFilter: unknown
): { field: string; value: string } | null {
  if (rawFilter === undefined || rawFilter === null) {
    return { field: '', value: '' }
  }
  if (typeof rawFilter !== 'object' || Array.isArray(rawFilter)) {
    return null
  }
  const entries = Object.entries(rawFilter as Record<string, unknown>)
  if (entries.length === 0) {
    return { field: '', value: '' }
  }
  if (entries.length > 1) {
    return null
  }
  const [field, rawValue] = entries[0]
  return {
    field,
    value:
      typeof rawValue === 'string'
        ? rawValue
        : JSON.stringify(rawValue),
  }
}

function parseMapArrayNode(
  key: string,
  value: Record<string, unknown>
): MappingNode | null {
  const source = extractArrayMapSource(value.$map)
  if (!source) {
    return null
  }
  const filter = parseArrayFilter(value.$filter)
  if (filter === null) {
    return null
  }
  const format = detectArrayFormat(value.$as)
  let defaultValue = ''
  if (value.$default !== undefined && value.$default !== null) {
    if (typeof value.$default === 'string') {
      try {
        defaultValue = JSON.stringify(JSON.parse(value.$default), null, 2)
      } catch {
        defaultValue = value.$default
      }
    } else {
      defaultValue = JSON.stringify(value.$default, null, 2)
    }
  }
  return createMappingNode({
    key,
    type: 'array',
    arrayMode: 'map',
    source,
    defaultValue,
    arrayFormat: format,
    arrayCustomTemplate:
      format === 'custom'
        ? JSON.stringify(value.$as ?? '{{item.url}}', null, 2)
        : DEFAULT_CUSTOM_ARRAY_TEMPLATE,
    filterField: filter.field,
    filterValue: filter.value,
    typeMap:
      format === 'references' &&
      value.$as !== null &&
      typeof value.$as === 'object' &&
      !Array.isArray(value.$as)
        ? parseTypeMapFromTemplate(
            (value.$as as Record<string, unknown>).type
          )
        : undefined,
    omitWhenEmpty: value.$omitWhenEmpty === true,
  })
}

function parseConcatPart(value: unknown): MappingConcatPart | null {
  if (value !== null && typeof value === 'object' && !Array.isArray(value)) {
    const record = value as Record<string, unknown>
    if ('$map' in record) {
      const source = extractArrayMapSource(record.$map)
      if (!source) {
        return null
      }
      const filter = parseArrayFilter(record.$filter)
      if (filter === null) {
        return null
      }
      const format = detectArrayFormat(record.$as)
      return {
        ...createMappingConcatPart('array'),
        source,
        arrayFormat: format,
        arrayCustomTemplate:
          format === 'custom'
            ? JSON.stringify(record.$as ?? '{{item.url}}', null, 2)
            : DEFAULT_CUSTOM_ARRAY_TEMPLATE,
        filterField: filter.field,
        filterValue: filter.value,
        typeMap:
          format === 'references' &&
          record.$as !== null &&
          typeof record.$as === 'object' &&
          !Array.isArray(record.$as)
            ? parseTypeMapFromTemplate(
                (record.$as as Record<string, unknown>).type
              )
            : createMappingTypeMap(),
      }
    }
  }
  return {
    ...createMappingConcatPart('literal'),
    literal: JSON.stringify(value, null, 2),
  }
}

function parseConcatNode(
  key: string,
  value: Record<string, unknown>
): MappingNode | null {
  if (!Array.isArray(value.$concat)) {
    return null
  }
  const parts = value.$concat.map(parseConcatPart)
  if (parts.some((part) => part === null)) {
    return null
  }
  return createMappingNode({
    key,
    type: 'array',
    arrayMode: 'concat',
    concatParts: parts as MappingConcatPart[],
    omitWhenEmpty: value.$omitWhenEmpty === true,
  })
}

function parseMappingValue(key: string, value: unknown): MappingNode | null {
  if (value !== null && typeof value === 'object' && !Array.isArray(value)) {
    const record = value as Record<string, unknown>
    if ('$concat' in record) {
      return parseConcatNode(key, record)
    }
    if ('$map' in record) {
      return parseMapArrayNode(key, record)
    }
    if ('$switch' in record) {
      return null
    }
    const node = parseLeaf(value)
    if (!node) {
      return null
    }
    node.key = key
    return node
  }
  const node = parseLeaf(value)
  if (!node) {
    return null
  }
  node.key = key
  return node
}

// parseMappingNodes converts a stored JSON object (requestMapping or
// outputTemplate) into an editable visual tree. Returns null when the object
// contains shapes the visual builder cannot represent (arrays, mixed text).
export function parseMappingNodes(
  mapping: Record<string, unknown> | null | undefined
): MappingNode[] | null {
  const record = mapping ?? {}
  const out: MappingNode[] = []
  for (const [key, value] of Object.entries(record)) {
    const node = parseMappingValue(key, value)
    if (!node) {
      return null
    }
    out.push(node)
  }
  return out
}

function literalValue(node: MappingNode): unknown {
  const raw = node.defaultValue.trim()
  if (node.type === 'number') {
    const parsed = Number(raw)
    return raw !== '' && Number.isFinite(parsed) ? parsed : 0
  }
  if (node.type === 'boolean') {
    return raw === 'true' || raw === '1'
  }
  return node.defaultValue
}

export function parseArrayElementTemplate(raw: string): unknown {
  const trimmed = raw.trim()
  if (!trimmed) {
    throw new Error('数组元素自定义模板不能为空')
  }
  try {
    return JSON.parse(trimmed)
  } catch (error) {
    const reason = error instanceof Error ? error.message : '解析失败'
    throw new Error(`数组元素自定义模板不是合法的 JSON：${reason}`)
  }
}

function arrayElementTemplate(
  node: Pick<MappingNode, 'arrayFormat' | 'arrayCustomTemplate' | 'typeMap'>
): unknown {
  switch (node.arrayFormat ?? 'image_url') {
    case 'image_url':
      return { image_url: '{{item.url}}' }
    case 'type_url':
      return { type: 'image', url: '{{item.url}}' }
    case 'references':
      return {
        type: referenceTypeTemplate(node),
        url: '{{item.url}}',
        name: '{{item.name}}',
      }
    case 'media_switch':
      return {
        $switch: '{{item.type}}',
        cases: {
          image: {
            type: 'image_url',
            image_url: { url: '{{item.url}}' },
          },
          video: {
            type: 'video_url',
            video_url: { url: '{{item.url}}' },
          },
          audio: {
            type: 'audio_url',
            audio_url: { url: '{{item.url}}' },
          },
        },
        default: {
          type: 'image_url',
          image_url: { url: '{{item.url}}' },
        },
      }
    case 'url':
      return '{{item.url}}'
    case 'custom':
      return parseArrayElementTemplate(
        node.arrayCustomTemplate ?? DEFAULT_CUSTOM_ARRAY_TEMPLATE
      )
  }
}

export function parseArrayDefaultValue(raw: string): unknown[] | null {
  const trimmed = raw.trim()
  if (!trimmed) {
    return null
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(trimmed)
  } catch (error) {
    const reason = error instanceof Error ? error.message : '解析失败'
    throw new Error(`不是合法的 JSON：${reason}`)
  }
  if (!Array.isArray(parsed)) {
    throw new Error('数组默认值必须是 JSON 数组，例如 ["https://example.com/a.png"]')
  }
  return parsed
}

function buildArrayFilter(
  field: string | undefined,
  rawValue: string | undefined,
  label: string
): Record<string, unknown> | null {
  const key = (field ?? '').trim()
  const raw = (rawValue ?? '').trim()
  if (!key && !raw) {
    return null
  }
  if (!key || !raw) {
    throw new Error(`${label}的筛选字段和筛选值需要同时填写`)
  }
  let value: unknown = raw
  if (raw.startsWith('[')) {
    try {
      const parsed = JSON.parse(raw)
      if (Array.isArray(parsed)) {
        value = parsed
      }
    } catch (error) {
      const reason = error instanceof Error ? error.message : '解析失败'
      throw new Error(`${label}的筛选值不是合法的 JSON 数组：${reason}`)
    }
  }
  return { [key]: value }
}

function arrayMapValue(
  source: string,
  fields: {
    arrayFormat?: MappingArrayFormat
    arrayCustomTemplate?: string
    filterField?: string
    filterValue?: string
  },
  label: string
): Record<string, unknown> {
  const value: Record<string, unknown> = {
    $map: source ? `{{${source}}}` : '',
    $as: arrayElementTemplate(fields),
  }
  const filter = buildArrayFilter(
    fields.filterField,
    fields.filterValue,
    `数组字段「${label}」`
  )
  if (filter) {
    value.$filter = filter
  }
  return value
}

function parseConcatLiteral(text: string, label: string): unknown {
  const trimmed = text.trim()
  if (!trimmed) {
    throw new Error(`${label}不能为空`)
  }
  try {
    return JSON.parse(trimmed)
  } catch (error) {
    const reason = error instanceof Error ? error.message : '解析失败'
    throw new Error(`${label}不是合法的 JSON：${reason}`)
  }
}

function nodeToValue(node: MappingNode): unknown {
  if (node.type === 'array') {
    const label = node.key.trim() || '未命名'
    if (node.arrayMode === 'concat') {
      const value: Record<string, unknown> = {
        $concat: (node.concatParts ?? []).map((part, index) => {
          if (part.kind === 'array') {
            return arrayMapValue(
              part.source.trim(),
              part,
              `${label} · 第 ${index + 1} 段数组`
            )
          }
          return parseConcatLiteral(
            part.literal,
            `数组字段「${label}」第 ${index + 1} 段固定项`
          )
        }),
      }
      if (node.omitWhenEmpty) {
        value.$omitWhenEmpty = true
      }
      return value
    }
    const value = arrayMapValue(node.source.trim(), node, label)
    try {
      const defaultItems = parseArrayDefaultValue(node.defaultValue)
      if (defaultItems !== null) {
        value.$default = defaultItems
      }
    } catch (error) {
      const reason = error instanceof Error ? error.message : '格式错误'
      throw new Error(
        `数组字段「${label}」的默认值${reason}`
      )
    }
    if (node.omitWhenEmpty) {
      value.$omitWhenEmpty = true
    }
    return value
  }
  if (node.type === 'object') {
    const out: Record<string, unknown> = {}
    for (const child of node.children ?? []) {
      const key = child.key.trim()
      if (key) {
        out[key] = nodeToValue(child)
      }
    }
    return out
  }
  const source = node.source.trim()
  if (source) {
    if (node.defaultValue.trim() !== '') {
      return `{{${source} | default: ${node.defaultValue.trim()}}}`
    }
    return `{{${source}}}`
  }
  return literalValue(node)
}

export function mappingNodesToObject(
  nodes: MappingNode[]
): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const node of nodes) {
    const key = node.key.trim()
    if (key) {
      out[key] = nodeToValue(node)
    }
  }
  return out
}

export function flattenInputFields(
  fields: GatewayInputField[],
  prefix = ''
): string[] {
  const out: string[] = []
  for (const field of fields) {
    const key = field.key.trim()
    if (!key) {
      continue
    }
    const path = prefix ? `${prefix}.${key}` : key
    out.push(path)
    if (field.children && field.children.length > 0) {
      out.push(...flattenInputFields(field.children, path))
    }
  }
  return out
}

export function inputSourceOptions(fields: EditableField[]): Array<{
  value: string
  label: string
}> {
  return [
    { value: '__none__', label: '不引用字段（用默认值）' },
    ...flattenInputFields(fields).map((path) => ({
      value: path,
      label: `开始 · ${path}`,
    })),
  ]
}

export function arrayElementPreview(
  node: Pick<MappingNode, 'arrayFormat' | 'arrayCustomTemplate' | 'typeMap'>
): string {
  try {
    return JSON.stringify(arrayElementTemplate(node), null, 2)
  } catch (error) {
    return error instanceof Error ? error.message : '自定义模板格式错误'
  }
}

export function arrayNodePreview(node: MappingNode): string {
  try {
    return JSON.stringify(nodeToValue(node), null, 2)
  } catch (error) {
    return error instanceof Error ? error.message : '数组映射格式错误'
  }
}

export function mappingPreview(node: MappingNode): string {
  if (node.type === 'array') {
    if (node.arrayMode === 'concat') {
      return `多段拼接：${(node.concatParts ?? []).length} 段`
    }
    const base = `数组映射：${node.source.trim() || '未选择数组'}`
    const filter = node.filterField?.trim()
      ? `，筛选 ${node.filterField.trim()}=${node.filterValue?.trim() || ''}`
      : ''
    return node.defaultValue.trim()
      ? `${base}${filter}，默认 ${node.defaultValue.trim()}`
      : `${base}${filter}`
  }
  if (node.type === 'object') {
    const keys = (node.children ?? [])
      .map((child) => child.key.trim())
      .filter(Boolean)
    return `{ ${keys.join(', ')} }`
  }
  const source = node.source.trim()
  if (source && node.defaultValue.trim() !== '') {
    return `${source}，默认 ${node.defaultValue.trim()}`
  }
  if (source) {
    return source
  }
  if (node.defaultValue.trim() !== '') {
    return `固定值 ${node.defaultValue.trim()}`
  }
  return '未设置'
}

export function mappingValueChip(node: MappingNode): string {
  const key = node.key.trim() || '未命名'
  if (node.type === 'array') {
    if (node.arrayMode === 'concat') {
      return `${key} ← 拼接 ${(node.concatParts ?? []).length} 段 [ ]`
    }
    const base = `${key} ← ${node.source.trim() || '数组'} [ ]`
    return node.defaultValue.trim() ? `${base} · 默认值` : base
  }
  if (node.type === 'object') {
    return `${key} { }`
  }
  const source = node.source.trim()
  if (source) {
    return `${key} ← ${source}`
  }
  return `${key} = ${node.defaultValue || '空'}`
}

export function outputPreview(node: MappingNode): string {
  const source = node.source.trim()
  if (source && node.defaultValue.trim() !== '') {
    return `${source}，默认 ${node.defaultValue.trim()}`
  }
  return source || '未设置'
}