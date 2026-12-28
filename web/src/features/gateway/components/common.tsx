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
import type { ReactNode } from 'react'

import { Badge } from '@/components/ui/badge'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { cn } from '@/lib/utils'

import { prettyJson, taskStatusLabel, typeLabel } from '../lib/utils'

export type SelectOption = { value: string; label: string }

export function LabeledSelect(props: {
  value: string
  options: SelectOption[]
  onChange: (value: string) => void
  id?: string
  className?: string
  disabled?: boolean
}) {
  return (
    <Select
      items={props.options}
      value={props.value}
      onValueChange={(value) => {
        if (value !== null) {
          props.onChange(value)
        }
      }}
      disabled={props.disabled}
    >
      <SelectTrigger id={props.id} className={cn('w-full', props.className)}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {props.options.map((option) => (
          <SelectItem key={option.value} value={option.value}>
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

export function Field(props: {
  label: string
  hint?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cn('space-y-1.5', props.className)}>
      <div className='text-sm font-medium'>{props.label}</div>
      {props.children}
      {props.hint ? (
        <div className='text-muted-foreground text-xs'>{props.hint}</div>
      ) : null}
    </div>
  )
}

export function TypeBadge(props: { type: string }) {
  return (
    <Badge variant='outline' className='font-normal'>
      {typeLabel(props.type)}
    </Badge>
  )
}

export function TaskStatusBadge(props: { status: string }) {
  const status = props.status
  if (status === 'success') {
    return (
      <Badge
        variant='secondary'
        className='bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
      >
        {taskStatusLabel(status)}
      </Badge>
    )
  }
  if (status === 'failed') {
    return <Badge variant='destructive'>{taskStatusLabel(status)}</Badge>
  }
  if (status === 'running') {
    return <Badge variant='default'>{taskStatusLabel(status)}</Badge>
  }
  return <Badge variant='outline'>{taskStatusLabel(status || 'pending')}</Badge>
}

export function JsonBlock(props: {
  label?: string
  value: unknown
  emptyText?: string
  className?: string
}) {
  const text = prettyJson(props.value)
  return (
    <div className={cn('space-y-1.5', props.className)}>
      {props.label ? (
        <div className='text-sm font-medium'>{props.label}</div>
      ) : null}
      {text ? (
        <pre className='bg-muted/50 max-h-72 overflow-auto rounded-lg border p-3 font-mono text-xs leading-relaxed break-all whitespace-pre-wrap'>
          {text}
        </pre>
      ) : (
        <div className='text-muted-foreground rounded-lg border border-dashed p-3 text-xs'>
          {props.emptyText ?? '暂无内容'}
        </div>
      )}
    </div>
  )
}
