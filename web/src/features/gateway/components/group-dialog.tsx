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

import { newLocalId, TYPE_OPTIONS } from '../lib/utils'
import type { GatewayGroup, GatewayType } from '../types'
import { Field, LabeledSelect } from './common'

type GroupDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GatewayGroup | null
  onSave: (group: GatewayGroup) => void
}

export function GroupDialog(props: GroupDialogProps) {
  const [name, setName] = useState(props.group?.name ?? '')
  const [type, setType] = useState<GatewayType>(props.group?.type ?? 'video')
  const [enabled, setEnabled] = useState(props.group?.enabled ?? true)
  const [pollingEnabled, setPollingEnabled] = useState(
    props.group?.pollingEnabled ?? false
  )
  const [maxAttempts, setMaxAttempts] = useState(
    String(props.group?.maxAttempts ?? 3)
  )

  const submit = () => {
    const trimmed = name.trim()
    if (!trimmed) {
      toast.error('请填写分组名称')
      return
    }
    const attempts = Math.max(1, Math.floor(Number(maxAttempts) || 1))
    props.onSave({
      id: props.group?.id || newLocalId('grp_'),
      name: trimmed,
      type,
      enabled,
      pollingEnabled,
      maxAttempts: pollingEnabled ? attempts : 1,
    })
    props.onOpenChange(false)
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={props.group ? '编辑线路分组' : '新增线路分组'}
      description='同组线路互为备选：首选线路失败或超时后，按权重从高到低依次切换同组下一条线路。'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={submit}>确定</Button>
        </>
      }
    >
      <div className='space-y-4'>
        <Field label='分组名称'>
          <Input
            placeholder='例如：视频生成-默认组'
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </Field>
        <div className='grid gap-4 sm:grid-cols-2'>
          <Field label='线路类型'>
            <LabeledSelect
              value={type}
              options={TYPE_OPTIONS}
              onChange={(value) => setType(value as GatewayType)}
            />
          </Field>
          <Field label='是否启用'>
            <div className='flex h-8 items-center'>
              <Switch checked={enabled} onCheckedChange={setEnabled} />
            </div>
          </Field>
        </div>
        <div className='flex items-start justify-between gap-4 rounded-lg border p-3'>
          <div className='space-y-0.5'>
            <div className='text-sm font-medium'>失败后轮询切换线路</div>
            <div className='text-muted-foreground text-xs'>
              关闭后只尝试一条线路；开启后按权重依次尝试同组备选线路。
            </div>
          </div>
          <Switch
            checked={pollingEnabled}
            onCheckedChange={setPollingEnabled}
          />
        </div>
        {pollingEnabled ? (
          <Field
            label='轮询最高次数'
            hint='单个任务最多尝试的线路总数（含首选线路），最小 1。'
          >
            <Input
              type='number'
              min={1}
              max={50}
              className='w-36'
              value={maxAttempts}
              onChange={(event) => setMaxAttempts(event.target.value)}
            />
          </Field>
        ) : null}
      </div>
    </Dialog>
  )
}
