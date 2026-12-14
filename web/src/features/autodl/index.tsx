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
import { useCallback, useEffect, useState } from 'react'
import {
  CheckCircle2,
  Cpu,
  Loader2,
  TriangleAlert,
  Zap,
  Timer,
  Power,
  PowerOff,
  RefreshCw,
  XCircle,
} from 'lucide-react'
import { toast } from 'sonner'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { api } from '@/lib/api'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

type AutoDLInstance = {
  instance_id: string
  comfy_url?: string
  status?: string
  comfy_ready?: boolean
  inflight?: number
  max_concurrency?: number
  message?: string
}

type AutoDLFallback = {
  enabled: boolean
  max: number
  count: number
  instances?: string[]
  urls?: string[]
  gpu_specs?: string
  regions?: string
}

type AutoDLPowerOff = {
  enabled: boolean
  delay_sec: number
  scheduled?: { instance_id: string; at: string }[]
}

type AutoDLToken = {
  configured: boolean
  masked?: string
  source?: string
  env_lock?: boolean
}

type AutoDLInstances = {
  instances?: string[]
  urls?: string[]
  configured?: boolean
}

type AutoDLDiscovered = {
  instance_id: string
  name?: string
  status?: string
  gpu_spec?: string
  comfy_url?: string
}

type AutoDLStatus = {
  configured: boolean
  instances?: AutoDLInstance[]
  total?: number
  ready_count?: number
  inflight?: number
  max_concurrency?: number
  instance_id?: string
  status?: string
  comfy_ready?: boolean
  message?: string
  auto_fallback?: AutoDLFallback
  auto_poweroff?: AutoDLPowerOff
}

type AutoDLResponse = {
  success: boolean
  autodl?: AutoDLStatus
  message?: string
}

const statusLabel = (item: AutoDLInstance) => {
  if (item.message) return '异常'
  const s = (item.status || '').toLowerCase()
  if (s === 'running') return item.comfy_ready ? '在线' : '启动中'
  if (s === 'shutdown' || s === 'stopped') return '已关机'
  if (s === 'shutting_down') return '关机中'
  if (s === 'starting' || s === 'creating') return '启动中'
  return s || '未知'
}

export function AutoDLPage() {
  const [data, setData] = useState<AutoDLStatus>()
  const [fallback, setFallback] = useState<AutoDLFallback>()
  const [powerOff, setPowerOff] = useState<AutoDLPowerOff>()
  const [tokenConfig, setTokenConfig] = useState<AutoDLToken>()
  const [tokenDraft, setTokenDraft] = useState('')
  const [instanceConfig, setInstanceConfig] = useState<AutoDLInstances>()
  const [instancesDraft, setInstancesDraft] = useState('')
  const [urlsDraft, setUrlsDraft] = useState('')
  const [instancesInitialized, setInstancesInitialized] = useState(false)
  const [delayDraft, setDelayDraft] = useState('0')
  const [delayInitialized, setDelayInitialized] = useState(false)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState('')

  const load = useCallback(async () => {
    try {
      const [
        statusRes,
        fallbackRes,
        powerOffRes,
        tokenRes,
        instancesRes,
      ] = await Promise.all([
        api.get<AutoDLResponse>('/api/xiaocong/autodl/status'),
        api.get<{ success: boolean; config?: AutoDLFallback }>(
          '/api/xiaocong/autodl/fallback',
        ),
        api.get<{ success: boolean; config?: AutoDLPowerOff }>(
          '/api/xiaocong/autodl/auto-poweroff',
        ),
        api.get<{ success: boolean; config?: AutoDLToken }>(
          '/api/xiaocong/autodl/token',
        ),
        api.get<{ success: boolean; config?: AutoDLInstances }>(
          '/api/xiaocong/autodl/instances',
        ),
      ])
      const statusBody =
        (statusRes as unknown as Record<string, unknown>)?.data ?? statusRes
      const payload =
        (statusBody as AutoDLResponse)?.autodl ??
        ((statusBody as { data?: AutoDLResponse })?.data?.autodl) ??
        ((statusRes as unknown as AutoDLResponse)?.autodl)
      setData(payload)

      const fbBody =
        (fallbackRes as unknown as Record<string, unknown>)?.data ?? fallbackRes
      const config =
        (fbBody as { config?: AutoDLFallback })?.config ??
        (fbBody as { data?: { config?: AutoDLFallback } })?.data?.config ??
        ((fallbackRes as unknown as { config?: AutoDLFallback })?.config)
      setFallback(config ?? payload?.auto_fallback)

      const poBody =
        (powerOffRes as unknown as Record<string, unknown>)?.data ?? powerOffRes
      const poConfig =
        (poBody as { config?: AutoDLPowerOff })?.config ??
        (poBody as { data?: { config?: AutoDLPowerOff } })?.data?.config ??
        ((powerOffRes as unknown as { config?: AutoDLPowerOff })?.config) ??
        payload?.auto_poweroff
      setPowerOff(poConfig)
      if (poConfig && !delayInitialized) {
        setDelayDraft(String(poConfig.delay_sec ?? 0))
        setDelayInitialized(true)
      }

      const tokenBody =
        (tokenRes as unknown as Record<string, unknown>)?.data ?? tokenRes
      const tokenCfg =
        (tokenBody as { config?: AutoDLToken })?.config ??
        (tokenBody as { data?: { config?: AutoDLToken } })?.data?.config ??
        ((tokenRes as unknown as { config?: AutoDLToken })?.config)
      setTokenConfig(tokenCfg)

      const instancesBody =
        (instancesRes as unknown as Record<string, unknown>)?.data ??
        instancesRes
      const instancesCfg =
        (instancesBody as { config?: AutoDLInstances })?.config ??
        (instancesBody as { data?: { config?: AutoDLInstances } })?.data
          ?.config ??
        ((instancesRes as unknown as { config?: AutoDLInstances })?.config)
      setInstanceConfig(instancesCfg)
      if (instancesCfg && !instancesInitialized) {
        setInstancesDraft((instancesCfg.instances || []).join(', '))
        setUrlsDraft((instancesCfg.urls || []).join(', '))
        setInstancesInitialized(true)
      }
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '查询失败')
    } finally {
      setLoading(false)
    }
  }, [delayInitialized, instancesInitialized])

  const saveToken = async () => {
    const token = tokenDraft.trim()
    if (!token) {
      toast.error('请先粘贴 AutoDL 开发者 Token')
      return
    }
    setBusy('token')
    try {
      const res = await api.post<{ success: boolean; config?: AutoDLToken }>(
        '/api/xiaocong/autodl/token',
        { token },
      )
      const body =
        (res as unknown as Record<string, unknown>)?.data ?? res
      const config =
        (body as { config?: AutoDLToken })?.config ??
        ((res as unknown as { config?: AutoDLToken })?.config)
      if (config) setTokenConfig(config)
      setTokenDraft('')
      toast.success('AutoDL Token 已保存')
      await load()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setBusy('')
    }
  }

  const saveInstances = async () => {
    const instances = instancesDraft
      .split(/[\s,;]+/)
      .map((item) => item.trim())
      .filter(Boolean)
    const urls = urlsDraft
      .split(/[\s,;]+/)
      .map((item) => item.trim())
      .filter(Boolean)
    if (instances.length === 0) {
      toast.error('请先填 AutoDL 实例 ID')
      return
    }
    if (instances.length !== urls.length) {
      toast.error(`实例数和 ComfyUI 地址数要一致：${instances.length} 个实例，${urls.length} 个地址`)
      return
    }
    setBusy('instances')
    try {
      const res = await api.post<{
        success: boolean
        config?: AutoDLInstances
        message?: string
      }>('/api/xiaocong/autodl/instances', {
        instances: instances.join(','),
        urls: urls.join(','),
      })
      const body =
        (res as unknown as Record<string, unknown>)?.data ?? res
      const config =
        (body as { config?: AutoDLInstances })?.config ??
        ((res as unknown as { config?: AutoDLInstances })?.config)
      if (config) {
        setInstanceConfig(config)
        setInstancesDraft((config.instances || []).join(', '))
        setUrlsDraft((config.urls || []).join(', '))
        setInstancesInitialized(true)
      }
      toast.success('AutoDL 实例配置已保存')
      await load()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setBusy('')
    }
  }

  const discoverInstances = async () => {
    setBusy('discover')
    try {
      const res = await api.post<{
        success: boolean
        instances?: AutoDLDiscovered[]
        message?: string
      }>('/api/xiaocong/autodl/discover')
      const body =
        (res as unknown as Record<string, unknown>)?.data ?? res
      const list =
        (body as { instances?: AutoDLDiscovered[] })?.instances ??
        ((res as unknown as { instances?: AutoDLDiscovered[] })?.instances) ??
        []
      const usable = list.filter((item) => item.comfy_url)
      if (usable.length === 0) {
        toast.error(
          (body as { message?: string })?.message ||
            '没有获取到可用实例，检查 Token 和 AutoDL 账号',
        )
        return
      }
      setInstancesDraft(usable.map((item) => item.instance_id).join(', '))
      setUrlsDraft(usable.map((item) => item.comfy_url || '').join(', '))
      toast.success(
        `已获取 ${usable.length} 个实例，确认后点“保存实例”`,
      )
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '获取实例失败')
    } finally {
      setBusy('')
    }
  }

  const setFallbackEnabled = async (enabled: boolean) => {
    setBusy('fallback')
    try {
      const res = await api.post<{ success: boolean; config?: AutoDLFallback }>(
        '/api/xiaocong/autodl/fallback',
        { enabled },
      )
      const body =
        (res as unknown as Record<string, unknown>)?.data ?? res
      const config =
        (body as { config?: AutoDLFallback })?.config ??
        ((res as unknown as { config?: AutoDLFallback })?.config)
      if (config) setFallback(config)
      toast.success(
        enabled ? '自动切卡已开启' : '自动切卡已关闭，只按 5090 池调度',
      )
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '切换失败')
    } finally {
      setBusy('')
    }
  }

  const setPowerOffEnabled = async (enabled: boolean, delaySec?: number) => {
    setBusy('poweroff')
    try {
      const res = await api.post<{ success: boolean; config?: AutoDLPowerOff }>(
        '/api/xiaocong/autodl/auto-poweroff',
        { enabled, delay_sec: delaySec },
      )
      const body =
        (res as unknown as Record<string, unknown>)?.data ?? res
      const config =
        (body as { config?: AutoDLPowerOff })?.config ??
        ((res as unknown as { config?: AutoDLPowerOff })?.config)
      if (config) {
        setPowerOff(config)
        setDelayDraft(String(config.delay_sec ?? 0))
        setDelayInitialized(true)
      }
      toast.success(
        enabled
          ? delaySec === 0
            ? '已开启：生成完成后立即关机'
            : `已开启：生成完成后 ${delaySec ?? 0} 秒关机`
          : '生成后自动关机已关闭',
      )
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败')
    } finally {
      setBusy('')
    }
  }

  const saveDelay = async () => {
    if (!powerOff) return
    const delay = Math.max(0, Number(delayDraft) || 0)
    await setPowerOffEnabled(powerOff.enabled, delay)
  }

  useEffect(() => {
    load()
    const timer = window.setInterval(load, 5000)
    return () => window.clearInterval(timer)
  }, [load])


  const run = async (
    path: string,
    label: string,
    instanceID?: string,
  ) => {
    const key = `${path}:${instanceID || ''}`
    setBusy(key)
    try {
      const res = await api.post<AutoDLResponse>(
        path,
        instanceID ? { instance_id: instanceID } : undefined,
      )
      const body = res.data
      if (body?.success === false) {
        toast.error(body.message || `${label}失败`)
      } else {
        toast.success(`${label}指令已下发`)
      }
      await load()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : `${label}失败`)
    } finally {
      setBusy('')
    }
  }

  const instances =
    data?.instances ??
    (data?.instance_id
      ? [
          {
            instance_id: data.instance_id,
            status: data.status,
            comfy_ready: data.comfy_ready,
          },
        ]
      : [])

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>算力机</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button variant='outline' onClick={load} disabled={loading}>
          <RefreshCw className={loading ? 'animate-spin' : ''} />
          刷新
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <Card className='mb-4'>
          <CardHeader>
            <CardTitle className='flex items-center gap-2'>
              <Cpu className='size-4' />
              AutoDL 接入
            </CardTitle>
            <CardDescription>
              填 AutoDL 开发者 Token、实例 ID 和 ComfyUI 地址。保存后，自动切卡和生成后自动关机才会真正生效。
            </CardDescription>
          </CardHeader>
          <CardContent className='space-y-3 text-sm'>
            <div className='flex items-center justify-between'>
              <span className='text-muted-foreground'>Token 状态</span>
              <span className='font-medium'>
                {tokenConfig?.configured
                  ? `已配置 ${tokenConfig.masked || ''}`
                  : '未配置'}
              </span>
            </div>
            {tokenConfig?.env_lock ? (
              <p className='text-muted-foreground text-xs'>
                当前使用服务器环境变量 <code>XCY_AUTODL_ART_TOKEN</code>，环境变量优先，后台不能覆盖。
              </p>
            ) : (
              <div className='flex flex-col gap-2 sm:flex-row'>
                <Input
                  type='password'
                  autoComplete='new-password'
                  placeholder='粘贴 AutoDL 开发者 Token'
                  value={tokenDraft}
                  onChange={(event) => setTokenDraft(event.target.value)}
                  className='h-9 flex-1 font-mono'
                />
                <Button
                  onClick={saveToken}
                  disabled={busy === 'token' || !tokenDraft.trim()}
                >
                  {busy === 'token' && <Loader2 className='animate-spin' />}
                  保存 Token
                </Button>
              </div>
            )}
            <p className='text-muted-foreground text-xs'>
              在 AutoDL 控制台「账号设置 → 开发者 Token」复制。Token 只保存在后台 options 表，不会显示完整值。
            </p>

            <div className='space-y-2 border-t pt-3'>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>实例状态</span>
                <span className='font-medium'>
                  {instanceConfig?.configured
                    ? `已配置 ${instanceConfig.instances?.length ?? 0} 个实例`
                    : '未配置实例'}
                </span>
              </div>
              <div className='grid gap-2 sm:grid-cols-2'>
                <div className='space-y-1'>
                  <div className='text-muted-foreground text-xs'>实例 ID</div>
                  <Input
                    placeholder='pro-xxxxxxxxxxxx'
                    value={instancesDraft}
                    onChange={(event) => setInstancesDraft(event.target.value)}
                    className='h-9 font-mono'
                  />
                </div>
                <div className='space-y-1'>
                  <div className='text-muted-foreground text-xs'>
                    ComfyUI 地址
                  </div>
                  <Input
                    placeholder='https://uXXXX-xxxx.westd.seetacloud.com:8443'
                    value={urlsDraft}
                    onChange={(event) => setUrlsDraft(event.target.value)}
                    className='h-9 font-mono'
                  />
                </div>
              </div>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <p className='text-muted-foreground text-xs'>
                  多个实例用英文逗号分隔，实例 ID 和 ComfyUI 地址的数量要一一对应。
                </p>
                <div className='flex items-center gap-2'>
                  <Button
                    variant='outline'
                    onClick={discoverInstances}
                    disabled={busy === 'discover' || busy === 'instances'}
                  >
                    {busy === 'discover' ? (
                      <Loader2 className='animate-spin' />
                    ) : (
                      <RefreshCw />
                    )}
                    获取账号实例
                  </Button>
                  <Button
                    variant='outline'
                    onClick={saveInstances}
                    disabled={busy === 'instances' || busy === 'discover'}
                  >
                    {busy === 'instances' && <Loader2 className='animate-spin' />}
                    保存实例
                  </Button>
                </div>
              </div>
            </div>
          </CardContent>
        </Card>

        {powerOff && (
          <Card className='mb-4'>
            <CardHeader className='flex flex-row items-start justify-between gap-4'>
              <div>
                <CardTitle className='flex items-center gap-2'>
                  <Timer className='size-4' />
                  生成后自动关机
                </CardTitle>
                <CardDescription>
                  任务结束后，按设置的延迟关闭刚才使用的实例。实例还有其它任务、或延迟期间被新任务占用时，不会执行。
                </CardDescription>
              </div>
              <Switch
                checked={powerOff.enabled}
                onCheckedChange={(checked) =>
                  setPowerOffEnabled(
                    checked,
                    Math.max(0, Number(delayDraft) || 0),
                  )
                }
                disabled={busy === 'poweroff'}
              />
            </CardHeader>
            <CardContent className='space-y-3 text-sm'>
              <div className='flex flex-wrap items-center justify-between gap-3'>
                <span className='text-muted-foreground'>生成完成后等待</span>
                <div className='flex items-center gap-2'>
                  <Input
                    type='number'
                    min={0}
                    max={86400}
                    value={delayDraft}
                    onChange={(event) => setDelayDraft(event.target.value)}
                    className='h-8 w-24 text-right'
                  />
                  <span className='text-muted-foreground text-xs'>秒</span>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={saveDelay}
                    disabled={busy === 'poweroff'}
                  >
                    {busy === 'poweroff' && (
                      <Loader2 className='animate-spin' />
                    )}
                    保存
                  </Button>
                </div>
              </div>
              <p className='text-muted-foreground text-xs'>
                “0” 表示生成完成后立即关，但不推荐：成片链接存放在实例上，实例一关就打不开了。建议留 300 秒以上，方便预览、下载和失败重试。
              </p>
              {powerOff.scheduled && powerOff.scheduled.length > 0 && (
                <div className='space-y-1 border-t pt-3 text-xs'>
                  {powerOff.scheduled.map((item) => (
                    <div
                      key={item.instance_id}
                      className='flex items-center justify-between gap-4'
                    >
                      <span className='text-muted-foreground'>已排定</span>
                      <span className='font-mono'>
                        {item.instance_id} · {item.at}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        )}

        {fallback && (
          <Card className='mb-4'>
            <CardHeader className='flex flex-row items-start justify-between gap-4'>
              <div>
                <CardTitle className='flex items-center gap-2'>
                  <Zap className='size-4' />
                  自动切卡
                </CardTitle>
                <CardDescription>
                  关闭时只按现有 5090 池找；开启后 5090
                  全部不可用时，才按候选显卡/地区串行创建，并把新实例并入同一调度池并列调度。
                </CardDescription>
              </div>
              <Switch
                checked={fallback.enabled}
                onCheckedChange={setFallbackEnabled}
                disabled={busy === 'fallback'}
              />
            </CardHeader>
            <CardContent className='space-y-3 text-sm'>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>当前状态</span>
                <span className='font-medium'>
                  {fallback.enabled ? '开启 · 允许自由调用' : '关闭 · 仅 5090'}
                </span>
              </div>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>兜底实例</span>
                <span>
                  {fallback.count ?? 0} / {fallback.max ?? 1}
                </span>
              </div>
              <div className='flex items-start justify-between gap-6'>
                <span className='text-muted-foreground shrink-0'>候选显卡</span>
                <span className='text-right font-mono text-xs'>
                  {fallback.gpu_specs || '5090-p, 4090D, pro6000-p, v-48g-350w, v-32g-p'}
                </span>
              </div>
              <div className='flex items-start justify-between gap-6'>
                <span className='text-muted-foreground shrink-0'>候选地区</span>
                <span className='text-right font-mono text-xs'>
                  {fallback.regions || 'westDC3, beijingDC2'}
                </span>
              </div>
              {fallback.enabled && (
                <div className='text-muted-foreground flex gap-2 rounded-md border border-amber-500/30 bg-amber-500/5 p-3 text-xs'>
                  <TriangleAlert className='mt-0.5 size-4 shrink-0 text-amber-500' />
                  <span>
                    运行中实例按量计费。自动切卡只在原池全部不可用时触发，候选串行尝试，最多成功创建 {fallback.max ?? 1} 台。
                  </span>
                </div>
              )}
            </CardContent>
          </Card>
        )}

        {!data?.configured && (
          <Card>
            <CardContent className='text-muted-foreground py-6 text-sm'>
              {data?.message ||
                '还没有配置 AutoDL 实例。请在 options 里配置 xiaocong.autodl_art_instances 和 xiaocong.local_comfy_urls。'}
            </CardContent>
          </Card>
        )}

        {data?.configured && (
          <Card className='mb-4'>
            <CardHeader>
              <CardTitle className='flex items-center gap-2'>
                <Cpu className='size-4' />
                多卡调度
              </CardTitle>
              <CardDescription>
                按就绪状态和当前并发自动选卡，所有卡都忙时请求排队
              </CardDescription>
            </CardHeader>
            <CardContent className='grid gap-4 text-sm sm:grid-cols-3'>
              <div>
                <div className='text-muted-foreground'>实例</div>
                <div className='mt-1 text-lg font-semibold'>
                  {data.ready_count ?? 0} / {data.total ?? instances.length}
                  <span className='text-muted-foreground ml-1 text-xs'>
                    在线 / 总数
                  </span>
                </div>
              </div>
              <div>
                <div className='text-muted-foreground'>当前并发</div>
                <div className='mt-1 text-lg font-semibold'>
                  {data.inflight ?? 0} / {data.max_concurrency ?? 0}
                </div>
              </div>
              <div>
                <div className='text-muted-foreground'>调度策略</div>
                <div className='mt-1 text-sm font-medium'>
                  就绪优先，负载最低优先
                </div>
              </div>
            </CardContent>
          </Card>
        )}

        <div className='grid gap-4 lg:grid-cols-2'>
          {instances.map((item) => {
            const state = item.status?.toLowerCase()
            const running = state === 'running'
            const online = running && item.comfy_ready
            return (
              <Card key={item.instance_id}>
                <CardHeader>
                  <CardTitle className='flex items-center gap-2'>
                    <Cpu className='size-4' />
                    AutoDL.Art 5090
                  </CardTitle>
                  <CardDescription className='font-mono'>
                    {item.instance_id}
                  </CardDescription>
                </CardHeader>
                <CardContent className='space-y-4'>
                  <div className='flex items-center justify-between'>
                    <span className='text-muted-foreground text-sm'>
                      实例状态
                    </span>
                    <span className='flex items-center gap-1.5 text-sm font-medium'>
                      {online ? (
                        <CheckCircle2 className='size-4 text-emerald-500' />
                      ) : (
                        <XCircle className='text-muted-foreground size-4' />
                      )}
                      {statusLabel(item)}
                    </span>
                  </div>
                  <div className='flex items-center justify-between'>
                    <span className='text-muted-foreground text-sm'>
                      当前并发
                    </span>
                    <span className='text-sm'>
                      {item.inflight ?? 0} / {item.max_concurrency ?? 1}
                    </span>
                  </div>
                  <div className='flex items-center justify-between'>
                    <span className='text-muted-foreground text-sm'>
                      ComfyUI
                    </span>
                    <span className='text-sm'>
                      {item.comfy_ready ? '已就绪' : '未就绪'}
                    </span>
                  </div>
                  {item.message && (
                    <p className='text-destructive text-sm'>{item.message}</p>
                  )}

                  <div className='flex flex-wrap gap-2 border-t pt-4'>
                    <Button
                      onClick={() =>
                        run(
                          '/api/xiaocong/autodl/ensure',
                          '确保在线',
                          item.instance_id,
                        )
                      }
                      disabled={!!busy || online}
                    >
                      {busy.includes(`ensure:${item.instance_id}`) ? (
                        <Loader2 className='animate-spin' />
                      ) : (
                        <Power />
                      )}
                      确保在线
                    </Button>
                    <Button
                      variant='outline'
                      onClick={() =>
                        run(
                          '/api/xiaocong/autodl/power-on',
                          '开机',
                          item.instance_id,
                        )
                      }
                      disabled={!!busy || running}
                    >
                      {busy.includes(`power-on:${item.instance_id}`) ? (
                        <Loader2 className='animate-spin' />
                      ) : (
                        <Power />
                      )}
                      开机
                    </Button>
                    <Button
                      variant='destructive'
                      onClick={() =>
                        run(
                          '/api/xiaocong/autodl/power-off',
                          '关机',
                          item.instance_id,
                        )
                      }
                      disabled={!!busy || !running}
                    >
                      {busy.includes(`power-off:${item.instance_id}`) ? (
                        <Loader2 className='animate-spin' />
                      ) : (
                        <PowerOff />
                      )}
                      关机
                    </Button>
                  </div>
                </CardContent>
              </Card>
            )
          })}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
