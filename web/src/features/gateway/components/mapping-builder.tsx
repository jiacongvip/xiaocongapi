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
import { Plus, Trash2 } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import {
  ARRAY_FORMAT_OPTIONS,
  arrayElementPreview,
  arrayNodePreview,
  createMappingConcatPart,
  createMappingNode,
  createMappingTypeMap,
  DEFAULT_CUSTOM_ARRAY_TEMPLATE,
  MAPPING_TYPE_OPTIONS,
  OUTPUT_SOURCE_OPTIONS,
  parseArrayDefaultValue,
  type MappingArrayFormat,
  type MappingConcatPart,
  type MappingNode,
  type MappingTypeMap,
  type MappingValueType,
} from '../lib/mapping-visual'
import { Field, LabeledSelect, type SelectOption } from './common'

type MappingBuilderProps = {
  nodes: MappingNode[]
  onChange: (nodes: MappingNode[]) => void
  mode: 'request' | 'output'
  sourceOptions?: SelectOption[]
  outputSourceOptions?: string[]
  depth?: number
}

const OUTPUT_DATALIST_ID = 'gateway-output-source-options'

function updateNode(
  nodes: MappingNode[],
  uid: string,
  updater: (node: MappingNode) => MappingNode
): MappingNode[] {
  return nodes.map((node) => {
    if (node.uid === uid) {
      return updater(node)
    }
    if (node.children) {
      return { ...node, children: updateNode(node.children, uid, updater) }
    }
    return node
  })
}

function removeNode(nodes: MappingNode[], uid: string): MappingNode[] {
  return nodes
    .filter((node) => node.uid !== uid)
    .map((node) =>
      node.children
        ? { ...node, children: removeNode(node.children, uid) }
        : node
    )
}

function addChildNode(nodes: MappingNode[], uid: string): MappingNode[] {
  return nodes.map((node) => {
    if (node.uid === uid) {
      return {
        ...node,
        children: [...(node.children ?? []), createMappingNode()],
      }
    }
    if (node.children) {
      return { ...node, children: addChildNode(node.children, uid) }
    }
    return node
  })
}

function defaultPlaceholder(type: MappingValueType): string {
  if (type === 'number') {
    return '如 5'
  }
  if (type === 'boolean') {
    return 'true / false'
  }
  return '如 默认提示词'
}

function concatLiteralError(text: string): string | undefined {
  if (!text.trim()) {
    return '固定项不能为空'
  }
  try {
    JSON.parse(text)
    return undefined
  } catch (error) {
    return error instanceof Error ? error.message : 'JSON 格式错误'
  }
}

function addButtonLabel(depth: number, mode: 'request' | 'output'): string {
  if (depth > 0) {
    return '添加子节点'
  }
  return mode === 'request' ? '添加请求字段' : '添加输出变量'
}

export function MappingBuilder(props: MappingBuilderProps) {
  const depth = props.depth ?? 0
  const sourceOptions = props.sourceOptions ?? []

  const updateAt = (uid: string, updater: (node: MappingNode) => MappingNode) => {
    props.onChange(updateNode(props.nodes, uid, updater))
  }

  const removeAt = (uid: string) => {
    props.onChange(removeNode(props.nodes, uid))
  }

  const addChild = (uid: string) => {
    props.onChange(addChildNode(props.nodes, uid))
  }

  const addNode = () => {
    props.onChange([...props.nodes, createMappingNode()])
  }

  const addConcatPart = (uid: string, kind: MappingConcatPart['kind']) => {
    updateAt(uid, (item) => ({
      ...item,
      concatParts: [
        ...(item.concatParts ?? []),
        createMappingConcatPart(kind),
      ],
    }))
  }

  const removeConcatPart = (uid: string, partUid: string) => {
    updateAt(uid, (item) => ({
      ...item,
      concatParts: (item.concatParts ?? []).filter(
        (part) => part.uid !== partUid
      ),
    }))
  }

  const updateConcatPart = (
    uid: string,
    partUid: string,
    updater: (part: MappingConcatPart) => MappingConcatPart
  ) => {
    updateAt(uid, (item) => ({
      ...item,
      concatParts: (item.concatParts ?? []).map((part) =>
        part.uid === partUid ? updater(part) : part
      ),
    }))
  }

  const renderArraySourceSelect = (
    currentSource: string,
    onChange: (value: string) => void
  ) => {
    const current = currentSource.trim()
    const options = [...sourceOptions]
    if (current && !options.some((option) => option.value === current)) {
      options.push({
        value: current,
        label: `开始 · ${current}（未声明字段）`,
      })
    }
    return (
      <LabeledSelect
        value={current || '__none__'}
        options={options}
        onChange={(value) => onChange(value === '__none__' ? '' : value)}
      />
    )
  }

  const renderArrayTemplateFields = (
    format: MappingArrayFormat,
    customTemplate: string,
    typeMap: MappingTypeMap | undefined,
    onChangeFormat: (value: MappingArrayFormat) => void,
    onChangeCustom: (value: string) => void,
    onChangeTypeMap: (value: MappingTypeMap) => void
  ) => {
    const currentTypeMap = typeMap ?? createMappingTypeMap()
    const renderTypeMapInput = (
      key: keyof MappingTypeMap,
      label: string,
      placeholder: string
    ) => (
      <Field label={label}>
        <Input
          className='h-8 font-mono text-xs'
          placeholder={placeholder}
          value={currentTypeMap[key]}
          onChange={(event) =>
            onChangeTypeMap({
              ...currentTypeMap,
              [key]: event.target.value,
            })
          }
        />
      </Field>
    )
    return (
      <>
        <Field
          label='数组元素结构'
          hint='按这条上游线路的要求选择，下游请求格式不用改；特殊结构可选用自定义模板'
        >
          <LabeledSelect
            value={format}
            options={ARRAY_FORMAT_OPTIONS}
            onChange={(value) => onChangeFormat(value as MappingArrayFormat)}
          />
        </Field>
        {format === 'references' ? (
          <div className='space-y-1.5 rounded-md border border-dashed p-2'>
            <div className='text-xs font-medium'>
              type 字段值映射（可选）
            </div>
            <div className='text-muted-foreground text-[11px]'>
              不同上游对同一媒体类型的叫法不同时填写，比如图片 A 上游要 img、B 上游要 images；留空直接传下游的 type 值
            </div>
            <div className='grid gap-2 sm:grid-cols-3'>
              {renderTypeMapInput('image', '图片 image 映射为', '如 img')}
              {renderTypeMapInput('video', '视频 video 映射为', '如 video')}
              {renderTypeMapInput('audio', '音频 audio 映射为', '如 audio')}
            </div>
          </div>
        ) : null}
        {format === 'custom' ? (
          <Field
            label='元素模板 JSON'
            hint={
              <>
                可用 <code>{'{{item.url}}'}</code>、
                <code>{'{{item.type}}'}</code>、
                <code>{'{{item.role}}'}</code>、
                <code>{'{{index}}'}</code>；值映射也可用 <code>{'$switch'}</code>，输出对象或字符串
              </>
            }
          >
            <Textarea
              className='min-h-28 font-mono text-xs'
              value={customTemplate}
              onChange={(event) => onChangeCustom(event.target.value)}
            />
          </Field>
        ) : null}
      </>
    )
  }

  const renderArrayFilterFields = (
    field: string,
    value: string,
    onChangeField: (value: string) => void,
    onChangeValue: (value: string) => void
  ) => (
    <div className='grid gap-2 sm:grid-cols-2'>
      <Field label='筛选字段（可选）' hint='按元素里的字段筛选，如 type；留空表示不过滤'>
        <Input
          className='h-8 font-mono text-xs'
          placeholder='如 type'
          value={field}
          onChange={(event) => onChangeField(event.target.value)}
        />
      </Field>
      <Field
        label='筛选值（可选）'
        hint='如 image；多个值可填 ["image","video"]'
      >
        <Input
          className='h-8 font-mono text-xs'
          placeholder='如 image'
          value={value}
          onChange={(event) => onChangeValue(event.target.value)}
        />
      </Field>
    </div>
  )

  const renderSourcePicker = (node: MappingNode) => {
    if (props.mode === 'request') {
      const current = node.source.trim()
      const options = [...sourceOptions]
      if (current && !options.some((option) => option.value === current)) {
        options.push({
          value: current,
          label: `开始 · ${current}（未声明字段）`,
        })
      }
      return (
        <LabeledSelect
          value={current || '__none__'}
          options={options}
          onChange={(value) =>
            updateAt(node.uid, (item) => ({
              ...item,
              source: value === '__none__' ? '' : value,
            }))
          }
        />
      )
    }
    return (
      <>
        <Input
          className='h-8 font-mono text-xs'
          list={OUTPUT_DATALIST_ID}
          placeholder='如 code 或 ys_data.data.video_url'
          value={node.source}
          onChange={(event) =>
            updateAt(node.uid, (item) => ({
              ...item,
              source: event.target.value,
            }))
          }
        />
        {depth === 0 ? (
          <datalist id={OUTPUT_DATALIST_ID}>
            {(props.outputSourceOptions ?? OUTPUT_SOURCE_OPTIONS).map((name) => (
              <option key={name} value={name} />
            ))}
          </datalist>
        ) : null}
      </>
    )
  }

  return (
    <div className='space-y-2'>
      {props.nodes.map((node) => {
        const isObject = node.type === 'object'
        let defaultHint: string | undefined
        if (node.defaultValue.trim()) {
          defaultHint = node.source.trim()
            ? '引用字段未传或为空时自动使用'
            : '未引用字段时返回这个固定值'
        }
        const isArray = node.type === 'array'
        let arrayDefaultError: string | undefined
        if (isArray && node.defaultValue.trim()) {
          try {
            parseArrayDefaultValue(node.defaultValue)
          } catch (error) {
            arrayDefaultError =
              error instanceof Error ? error.message : '格式错误'
          }
        }
        const typeOptions =
          props.mode === 'request'
            ? [
                ...MAPPING_TYPE_OPTIONS,
                { value: 'array' as const, label: '[] 数组' },
              ]
            : MAPPING_TYPE_OPTIONS
        return (
          <div
            key={node.uid}
            className='space-y-2 rounded-lg border bg-muted/20 p-2.5'
          >
            <div className='flex items-center gap-1.5'>
              <Input
                className='h-8 min-w-0 flex-1 font-mono text-xs'
                placeholder={props.mode === 'request' ? '上游字段名' : '输出字段名'}
                value={node.key}
                onChange={(event) =>
                  updateAt(node.uid, (item) => ({
                    ...item,
                    key: event.target.value,
                  }))
                }
              />
              <LabeledSelect
                className='w-28 shrink-0'
                value={node.type}
                options={typeOptions}
                onChange={(value) => {
                  const nextType = value as MappingValueType
                  updateAt(node.uid, (item) => ({
                    ...item,
                    type: nextType,
                    source:
                      nextType === 'object' || nextType === 'array'
                        ? ''
                        : item.source,
                    defaultValue:
                      nextType === 'object' ||
                      nextType === 'array' ||
                      item.type === 'array'
                        ? ''
                        : item.defaultValue,
                    children:
                      nextType === 'object' ? (item.children ?? []) : undefined,
                    arrayMode:
                      nextType === 'array'
                        ? (item.arrayMode ?? 'map')
                        : undefined,
                    arrayFormat:
                      nextType === 'array'
                        ? (item.arrayFormat ?? 'image_url')
                        : undefined,
                    arrayCustomTemplate:
                      nextType === 'array'
                        ? (item.arrayCustomTemplate ??
                          DEFAULT_CUSTOM_ARRAY_TEMPLATE)
                        : undefined,
                    filterField:
                      nextType === 'array' ? item.filterField : undefined,
                    filterValue:
                      nextType === 'array' ? item.filterValue : undefined,
                    concatParts:
                      nextType === 'array' ? item.concatParts : undefined,
                    typeMap:
                      nextType === 'array' ? item.typeMap : undefined,
                    omitWhenEmpty:
                      nextType === 'array'
                        ? (item.omitWhenEmpty ?? true)
                        : undefined,
                  }))
                }}
              />
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                aria-label='删除变量'
                onClick={() => removeAt(node.uid)}
              >
                <Trash2 />
              </Button>
            </div>

            {isArray ? (
              <div className='space-y-2 border-l pl-3'>
                <Field
                  label='数组生成方式'
                  hint='单源映射：从一个下游数组生成；多段拼接：把固定项和多个筛选数组拼成混合数组'
                >
                  <LabeledSelect
                    value={node.arrayMode ?? 'map'}
                    options={[
                      { value: 'map', label: '单源数组映射' },
                      { value: 'concat', label: '多段拼接（content 混合数组）' },
                    ]}
                    onChange={(value) =>
                      updateAt(node.uid, (item) => {
                        const nextMode = value === 'concat' ? 'concat' : 'map'
                        const existingParts = item.concatParts ?? []
                        return {
                          ...item,
                          arrayMode: nextMode,
                          concatParts:
                            nextMode === 'concat' && existingParts.length === 0
                              ? [createMappingConcatPart('literal')]
                              : item.concatParts,
                        }
                      })
                    }
                  />
                </Field>
                {(node.arrayMode ?? 'map') === 'concat' ? (
                  <div className='space-y-2'>
                    <div className='text-muted-foreground text-xs'>
                      按顺序拼接固定项和数组片段；数组片段没有匹配项时自动跳过
                    </div>
                    {(node.concatParts ?? []).map((part, index) => {
                      const literalError =
                        part.kind === 'literal'
                          ? concatLiteralError(part.literal)
                          : undefined
                      return (
                        <div
                          key={part.uid}
                          className='bg-background/60 space-y-2 rounded-md border p-2'
                        >
                          <div className='flex items-center justify-between gap-2'>
                            <div className='text-xs font-medium'>
                              第 {index + 1} 段 ·{' '}
                              {part.kind === 'literal'
                                ? '固定项'
                                : '数组片段'}
                            </div>
                            <Button
                              type='button'
                              variant='ghost'
                              size='icon-sm'
                              aria-label='删除片段'
                              onClick={() =>
                                removeConcatPart(node.uid, part.uid)
                              }
                            >
                              <Trash2 />
                            </Button>
                          </div>
                          {part.kind === 'literal' ? (
                            <>
                              <Field
                                label='固定项 JSON 模板'
                                hint='可写固定对象或字符串，也可用 {{变量}} 占位符'
                              >
                                <Textarea
                                  className='min-h-24 font-mono text-xs'
                                  value={part.literal}
                                  onChange={(event) =>
                                    updateConcatPart(node.uid, part.uid, (item) => ({
                                      ...item,
                                      literal: event.target.value,
                                    }))
                                  }
                                />
                              </Field>
                              {literalError ? (
                                <div className='text-destructive text-xs'>
                                  {literalError}
                                </div>
                              ) : null}
                            </>
                          ) : (
                            <>
                              <Field label='引用下游数组'>
                                {renderArraySourceSelect(
                                  part.source,
                                  (value) =>
                                    updateConcatPart(node.uid, part.uid, (item) => ({
                                      ...item,
                                      source: value,
                                    }))
                                )}
                              </Field>
                              {renderArrayFilterFields(
                                part.filterField,
                                part.filterValue,
                                (value) =>
                                  updateConcatPart(node.uid, part.uid, (item) => ({
                                    ...item,
                                    filterField: value,
                                  })),
                                (value) =>
                                  updateConcatPart(node.uid, part.uid, (item) => ({
                                    ...item,
                                    filterValue: value,
                                  }))
                              )}
                              {renderArrayTemplateFields(
                                part.arrayFormat,
                                part.arrayCustomTemplate ||
                                  DEFAULT_CUSTOM_ARRAY_TEMPLATE,
                                part.typeMap,
                                (value) =>
                                  updateConcatPart(node.uid, part.uid, (item) => ({
                                    ...item,
                                    arrayFormat: value,
                                  })),
                                (value) =>
                                  updateConcatPart(node.uid, part.uid, (item) => ({
                                    ...item,
                                    arrayCustomTemplate: value,
                                  })),
                                (value) =>
                                  updateConcatPart(node.uid, part.uid, (item) => ({
                                    ...item,
                                    typeMap: value,
                                  }))
                              )}
                            </>
                          )}
                        </div>
                      )
                    })}
                    <div className='flex flex-wrap gap-2'>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={() => addConcatPart(node.uid, 'literal')}
                      >
                        <Plus />
                        添加固定项
                      </Button>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={() => addConcatPart(node.uid, 'array')}
                      >
                        <Plus />
                        添加数组片段
                      </Button>
                    </div>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={node.omitWhenEmpty ?? false}
                        onCheckedChange={(checked) =>
                          updateAt(node.uid, (item) => ({
                            ...item,
                            omitWhenEmpty: checked,
                          }))
                        }
                      />
                      拼接结果为空时不传该字段
                    </label>
                    <div className='bg-background/70 rounded-md border p-2'>
                      <div className='text-muted-foreground mb-1 text-[11px]'>
                        拼接后的数组模板（占位符发送时再替换）
                      </div>
                      <pre className='overflow-x-auto font-mono text-[11px] leading-relaxed whitespace-pre-wrap'>
                        {arrayNodePreview(node)}
                      </pre>
                    </div>
                  </div>
                ) : (
                  <>
                    <Field label='引用下游数组' hint='网关会先统一整理数组元素，再用下面的元素模板生成每条数据'>
                      {renderArraySourceSelect(node.source, (value) =>
                        updateAt(node.uid, (item) => ({
                          ...item,
                          source: value,
                        }))
                      )}
                    </Field>
                    {renderArrayTemplateFields(
                      node.arrayFormat ?? 'image_url',
                      node.arrayCustomTemplate ?? DEFAULT_CUSTOM_ARRAY_TEMPLATE,
                      node.typeMap,
                      (value) =>
                        updateAt(node.uid, (item) => ({
                          ...item,
                          arrayFormat: value,
                        })),
                      (value) =>
                        updateAt(node.uid, (item) => ({
                          ...item,
                          arrayCustomTemplate: value,
                        })),
                      (value) =>
                        updateAt(node.uid, (item) => ({
                          ...item,
                          typeMap: value,
                        }))
                    )}
                    {renderArrayFilterFields(
                      node.filterField ?? '',
                      node.filterValue ?? '',
                      (value) =>
                        updateAt(node.uid, (item) => ({
                          ...item,
                          filterField: value,
                        })),
                      (value) =>
                        updateAt(node.uid, (item) => ({
                          ...item,
                          filterValue: value,
                        }))
                    )}
                    <Field
                      label='默认值（可选）'
                      hint={
                        node.source.trim()
                          ? '下游数组未传、为空白或空数组时使用；填 JSON 数组，网关仍会按上面的元素结构生成每项数据（已传其他类型素材时不会回落默认值）'
                          : '未引用下游数组时使用；填 JSON 数组，网关仍会按上面的元素结构生成每项数据'
                      }
                    >
                      <Textarea
                        className='min-h-20 font-mono text-xs'
                        placeholder='如 ["https://example.com/a.png"] 或 [{"url":"https://example.com/a.png"}]'
                        value={node.defaultValue}
                        onChange={(event) =>
                          updateAt(node.uid, (item) => ({
                            ...item,
                            defaultValue: event.target.value,
                          }))
                        }
                      />
                      {arrayDefaultError ? (
                        <div className='text-destructive mt-1 text-xs'>
                          {arrayDefaultError}
                        </div>
                      ) : null}
                    </Field>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={node.omitWhenEmpty ?? false}
                        onCheckedChange={(checked) =>
                          updateAt(node.uid, (item) => ({
                            ...item,
                            omitWhenEmpty: checked,
                          }))
                        }
                      />
                      数组为空时（且未配置默认值）不传该字段
                    </label>
                    <div className='bg-background/70 rounded-md border p-2'>
                      <div className='text-muted-foreground mb-1 text-[11px]'>
                        元素模板（发给上游的每一项，数量按下游实际传入自动增减；下游为空时使用上面的默认值）
                      </div>
                      <pre className='overflow-x-auto font-mono text-[11px] leading-relaxed whitespace-pre-wrap'>
                        {arrayElementPreview(node)}
                      </pre>
                    </div>
                  </>
                )}
              </div>
            ) : null}

            {isObject ? (
              <div className='space-y-2 border-l pl-3'>
                <div className='text-muted-foreground text-xs'>
                  通过添加子节点进行配置
                </div>
                <MappingBuilder
                  depth={depth + 1}
                  mode={props.mode}
                  nodes={node.children ?? []}
                  sourceOptions={sourceOptions}
                  onChange={(children) =>
                    updateAt(node.uid, (item) => ({ ...item, children }))
                  }
                />
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => addChild(node.uid)}
                >
                  <Plus />
                  添加子节点
                </Button>
              </div>
            ) : null}
            {!isObject && !isArray ? (
              <div className='grid gap-2 sm:grid-cols-2'>
                <Field
                  label={
                    props.mode === 'request' ? '引用下游字段' : '引用上游返回变量'
                  }
                >
                  {renderSourcePicker(node)}
                </Field>
                <Field label='默认值（可选）' hint={defaultHint}>
                  <Input
                    className='h-8 font-mono text-xs'
                    placeholder={defaultPlaceholder(node.type)}
                    value={node.defaultValue}
                    onChange={(event) =>
                      updateAt(node.uid, (item) => ({
                        ...item,
                        defaultValue: event.target.value,
                      }))
                    }
                  />
                </Field>
              </div>
            ) : null}
          </div>
        )
      })}
      <Button type='button' variant='outline' size='sm' onClick={addNode}>
        <Plus />
        {addButtonLabel(depth, props.mode)}
      </Button>
    </div>
  )
}