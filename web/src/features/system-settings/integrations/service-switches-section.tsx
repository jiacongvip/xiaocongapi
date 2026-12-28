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

For commercial licensing, please contact support@quantumnous.com
*/
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  Power,
  RefreshCw,
  TriangleAlert,
} from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

type ServiceChannel = {
  id: number
  name: string
  type: number
  category: 'text' | 'digital-human' | 'image' | 'other' | string
  models: string
  baseUrl: string
  enabled: boolean
  status: number
  statusLabel: string
}

type ComfyServiceStatus = {
  enabled: boolean
  configured: boolean
  baseUrl: string
  lastError: string
  lastErrorAt: number
}

type ServiceSwitchesData = {
  channels: ServiceChannel[]
  comfyui: ComfyServiceStatus
}

const QUERY_KEY = ['xiaocong', 'service-switches'] as const

const CATEGORY_ORDER = ['text', 'digital-human', 'image', 'other'] as const

const CATEGORY_LABEL: Record<string, string> = {
  text: '文本模型',
  'digital-human': '数字人 / 配音',
  image: '图像生成',
  other: '其他渠道',
}

const CATEGORY_HINT: Record<string, string> = {
  text: '关闭后该渠道下的模型不再参与 new-api 路由，请求会自动落到其他已启用渠道。',
  'digital-human': '关闭后 NiwaAI / 数字人直连通道不再参与调用。',
  image: '关闭后该渠道下的图片生成模型不再被调用。',
  other: '其他上游渠道。',
}

function modelList(models: string): string[] {
  return models
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

export function ServiceSwitchesPanel() {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: QUERY_KEY,
    queryFn: async () => {
      const response = requireServerSuccess(
        (await api.get('/api/xiaocong/service-switches')).data
      ) as { data: ServiceSwitchesData }
      return response.data
    },
  })

  const toggleMutation = useMutation({
    mutationFn: async (payload: {
      target: 'channel' | 'comfyui'
      id?: number
      enabled: boolean
    }) => {
      requireServerSuccess(
        (
          await api.post(
            '/api/xiaocong/service-switches/toggle',
            payload
          )
        ).data
      )
    },
    onSuccess: (_data, payload) => {
      toast.success(
        payload.target === 'comfyui'
          ? payload.enabled
            ? '已开启 AutoDL 配音 / ComfyUI'
            : '已关闭 AutoDL 配音 / ComfyUI'
          : payload.enabled
            ? '已启用该渠道'
            : '已停用该渠道'
      )
      void queryClient.invalidateQueries({ queryKey: QUERY_KEY })
    },
    onError: (error) => {
      handleServerError(error, '保存开关失败，请稍后重试')
    },
  })

  const channels = query.data?.channels || []
  const comfyui = query.data?.comfyui
  const grouped = CATEGORY_ORDER.map((category) => ({
    category,
    items: channels.filter((item) => item.category === category),
  })).filter((group) => group.items.length > 0)

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-muted/30 px-4 py-3 text-sm text-muted-foreground'>
        <span>
          上游（AutoDL、RelayCore、Xiaomi MiMo、NiwaAI 等）过期或欠费时，在这里一键停用，避免继续把请求打到坏通道。
          这里的开关即时生效，不需要点「保存并发布」；渠道开关会立即影响 new-api 路由，AutoDL 配音开关会立即阻止新的 IndexTTS2 任务。
        </span>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RefreshCw
            className={query.isFetching ? 'animate-spin' : undefined}
          />
          刷新状态
        </Button>
      </div>

      {query.isLoading ? (
        <div className='rounded-xl border px-4 py-6 text-sm text-muted-foreground'>
          正在读取上游开关状态…
        </div>
      ) : query.isError ? (
        <div className='rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-4 text-sm text-destructive'>
          读取上游开关失败，请确认管理员登录状态后重试。
        </div>
      ) : (
        <>
          <Card className='border-primary/20'>
            <CardHeader>
              <div className='flex flex-wrap items-start justify-between gap-4'>
                <div className='flex flex-col gap-1'>
                  <CardTitle className='flex items-center gap-2 text-base'>
                    <Power className='size-4' />
                    AutoDL.Art · 配音 / ComfyUI（IndexTTS2）
                  </CardTitle>
                  <CardDescription>
                    关闭后，新的 IndexTTS2 配音请求会直接提示「已在后台关闭」，不再请求 AutoDL，
                    需要改用 NiwaAI 配音。
                  </CardDescription>
                </div>
                <div className='flex items-center gap-3'>
                  <Badge
                    variant={comfyui?.enabled ? 'default' : 'secondary'}
                  >
                    {comfyui?.enabled ? '运行中' : '已关闭'}
                  </Badge>
                  <Switch
                    checked={Boolean(comfyui?.enabled)}
                    disabled={toggleMutation.isPending}
                    onCheckedChange={(checked) =>
                      toggleMutation.mutate({
                        target: 'comfyui',
                        enabled: Boolean(checked),
                      })
                    }
                  />
                </div>
              </div>
            </CardHeader>
            <CardContent className='flex flex-col gap-3 text-sm'>
              <div className='flex flex-wrap items-center gap-2 text-muted-foreground'>
                <Badge variant={comfyui?.configured ? 'outline' : 'warning'}>
                  {comfyui?.configured
                    ? '上游令牌已配置'
                    : '未配置上游令牌'}
                </Badge>
                {comfyui?.baseUrl ? (
                  <span className='text-xs break-all'>
                    {comfyui.baseUrl}
                  </span>
                ) : null}
              </div>
              {comfyui?.lastError ? (
                <div className='flex items-start gap-2 rounded-lg border border-destructive/40 bg-destructive/5 px-3 py-2 text-destructive'>
                  <TriangleAlert className='mt-0.5 size-4 shrink-0' />
                  <div className='flex flex-col gap-1'>
                    <span className='font-medium'>最近一次上游错误</span>
                    <span className='text-xs break-all'>
                      {comfyui.lastError}
                    </span>
                    {comfyui.lastErrorAt ? (
                      <span className='text-xs opacity-80'>
                        记录时间：
                        {new Date(
                          comfyui.lastErrorAt * 1000
                        ).toLocaleString()}
                      </span>
                    ) : null}
                  </div>
                </div>
              ) : (
                <div className='flex items-center gap-2 text-xs text-muted-foreground'>
                  <CheckCircle2 className='size-4 text-emerald-500' />
                  暂无上游错误记录
                </div>
              )}
              <div className='text-xs text-muted-foreground'>
                充值恢复后，把开关重新打开即可；开启时会自动清空上次错误记录。
              </div>
            </CardContent>
          </Card>

          {grouped.map((group) => (
            <Card key={group.category}>
              <CardHeader>
                <CardTitle className='text-base'>
                  {CATEGORY_LABEL[group.category] || '上游渠道'}
                </CardTitle>
                <CardDescription>
                  {CATEGORY_HINT[group.category] || CATEGORY_HINT.other}
                </CardDescription>
              </CardHeader>
              <CardContent className='flex flex-col gap-3'>
                {group.items.map((channel) => {
                  const models = modelList(channel.models)
                  return (
                    <div
                      key={channel.id}
                      className='flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3 py-3'
                    >
                      <div className='flex min-w-0 flex-1 flex-col gap-1'>
                        <div className='flex flex-wrap items-center gap-2'>
                          <span className='font-medium'>
                            {channel.name || `渠道 #${channel.id}`}
                          </span>
                          <Badge variant='outline'>#{channel.id}</Badge>
                          <Badge
                            variant={
                              channel.enabled ? 'default' : 'secondary'
                            }
                          >
                            {channel.statusLabel}
                          </Badge>
                        </div>
                        {models.length > 0 ? (
                          <div className='flex flex-wrap gap-1'>
                            {models.slice(0, 6).map((model) => (
                              <span
                                key={model}
                                className='rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground'
                              >
                                {model}
                              </span>
                            ))}
                            {models.length > 6 ? (
                              <span className='text-xs text-muted-foreground'>
                                +{models.length - 6}
                              </span>
                            ) : null}
                          </div>
                        ) : null}
                        {channel.baseUrl ? (
                          <span className='truncate text-xs text-muted-foreground'>
                            {channel.baseUrl}
                          </span>
                        ) : null}
                      </div>
                      <Switch
                        checked={channel.enabled}
                        disabled={toggleMutation.isPending}
                        onCheckedChange={(checked) =>
                          toggleMutation.mutate({
                            target: 'channel',
                            id: channel.id,
                            enabled: Boolean(checked),
                          })
                        }
                      />
                    </div>
                  )
                })}
              </CardContent>
            </Card>
          ))}
        </>
      )}
    </div>
  )
}