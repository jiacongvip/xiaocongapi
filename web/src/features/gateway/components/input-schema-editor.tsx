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

import {
  INPUT_FIELD_TYPE_OPTIONS,
  newLocalId,
  type EditableField,
} from '../lib/utils'
import type { GatewayInputFieldType } from '../types'
import { LabeledSelect } from './common'

type InputSchemaEditorProps = {
  fields: EditableField[]
  onChange: (fields: EditableField[]) => void
  depth?: number
}

function defaultPlaceholder(type: string): string {
  switch (type) {
    case 'number':
      return '如 5'
    case 'boolean':
      return 'true / false'
    case 'object':
      return '如 {"name":"默认"}'
    case 'array':
      return '如 ["a","b"]'
    default:
      return '下游未传或为空时自动使用'
  }
}

export function InputSchemaEditor(props: InputSchemaEditorProps) {
  const depth = props.depth ?? 0

  const updateAt = (index: number, patch: Partial<EditableField>) => {
    props.onChange(
      props.fields.map((field, fieldIndex) =>
        fieldIndex === index ? { ...field, ...patch } : field
      )
    )
  }

  const removeAt = (index: number) => {
    props.onChange(props.fields.filter((_, fieldIndex) => fieldIndex !== index))
  }

  const addField = () => {
    props.onChange([
      ...props.fields,
      { key: '', type: 'string', uid: newLocalId('fld_') },
    ])
  }

  return (
    <div className='space-y-2'>
      {props.fields.map((field, index) => {
        const isContainer = field.type === 'object' || field.type === 'array'
        return (
          <div key={field.uid} className='space-y-2 rounded-lg border p-2.5'>
            <div className='flex flex-wrap items-center gap-2'>
              <Input
                className='h-8 min-w-36 flex-1 font-mono'
                placeholder='字段名，如 prompt'
                value={field.key}
                onChange={(event) =>
                  updateAt(index, { key: event.target.value })
                }
              />
              <LabeledSelect
                className='w-28'
                value={field.type}
                options={INPUT_FIELD_TYPE_OPTIONS}
                onChange={(value) => {
                  const nextType = value as GatewayInputFieldType
                  const nextIsContainer =
                    nextType === 'object' || nextType === 'array'
                  updateAt(index, {
                    type: nextType,
                    children: nextIsContainer
                      ? (field.children ?? [])
                      : undefined,
                  })
                }}
              />
              <label className='flex items-center gap-1.5 text-xs whitespace-nowrap'>
                <Switch
                  checked={Boolean(field.required)}
                  onCheckedChange={(checked) =>
                    updateAt(index, { required: checked })
                  }
                />
                必填
              </label>
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                aria-label='删除字段'
                onClick={() => removeAt(index)}
              >
                <Trash2 />
              </Button>
            </div>
            <div className='flex items-center gap-2'>
              <span className='text-muted-foreground w-20 shrink-0 text-xs'>
                默认值（可选）
              </span>
              <Input
                className='h-7 flex-1 font-mono text-xs'
                placeholder={defaultPlaceholder(field.type)}
                value={field.defaultValue ?? ''}
                onChange={(event) =>
                  updateAt(index, { defaultValue: event.target.value })
                }
              />
            </div>
            {isContainer ? (
              <div className='ml-3 space-y-1.5 border-l pl-3'>
                <div className='text-muted-foreground text-xs'>
                  {field.type === 'array'
                    ? '数组元素内的字段结构'
                    : '对象内的子字段'}
                </div>
                <InputSchemaEditor
                  depth={depth + 1}
                  fields={field.children ?? []}
                  onChange={(children) => updateAt(index, { children })}
                />
              </div>
            ) : null}
          </div>
        )
      })}
      <Button type='button' variant='outline' size='sm' onClick={addField}>
        <Plus />
        {depth === 0 ? '添加输入字段' : '添加子字段'}
      </Button>
    </div>
  )
}
