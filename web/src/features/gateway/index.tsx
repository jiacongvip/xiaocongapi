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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FlaskConical, Loader2, RefreshCw, Save } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { handleServerError } from '@/lib/handle-server-error'

import { getGatewayConfig, saveGatewayConfig } from './api'
import { GroupsPanel } from './components/groups-panel'
import { LinesPanel } from './components/lines-panel'
import { TasksPanel } from './components/tasks-panel'
import { TestRunDialog } from './components/test-run-dialog'
import { WorkflowsPanel } from './components/workflows-panel'
import { cloneConfig, EMPTY_CONFIG, formatUnix } from './lib/utils'
import type { GatewayConfig } from './types'

type GatewayTab = 'groups' | 'lines' | 'workflows' | 'tasks'

const GATEWAY_DRAFT_STORAGE_KEY = 'xiaocong-gateway-draft-v1'

export function GatewayPage() {
  const queryClient = useQueryClient()
  const [tab, setTab] = useState<GatewayTab>('groups')
  const [draft, setDraft] = useState<GatewayConfig | null>(null)
  const [testRunOpen, setTestRunOpen] = useState(false)
  const pendingMessageRef = useRef<string | null>(null)
  const draftRestoredRef = useRef(false)

  const query = useQuery({
    queryKey: ['xiaocong-gateway-config'],
    queryFn: getGatewayConfig,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  const savedConfig = query.data ?? EMPTY_CONFIG
  const config = draft ?? savedConfig
  const dirty = draft !== null

  // Recover an unsaved draft after a refresh or route change so a newly
  // added workflow is not silently lost before the global save button.
  useEffect(() => {
    if (draftRestoredRef.current || !query.data) {
      return
    }
    draftRestoredRef.current = true
    try {
      const raw = window.localStorage.getItem(GATEWAY_DRAFT_STORAGE_KEY)
      if (!raw) {
        return
      }
      const parsed = JSON.parse(raw) as {
        baseUpdatedAt?: number
        draft?: GatewayConfig
      }
      if (
        parsed.draft &&
        (parsed.baseUpdatedAt ?? 0) === (query.data.updatedAt ?? 0)
      ) {
        setDraft(parsed.draft)
        toast.info('已恢复上次未保存的网关草稿')
      } else {
        window.localStorage.removeItem(GATEWAY_DRAFT_STORAGE_KEY)
      }
    } catch {
      window.localStorage.removeItem(GATEWAY_DRAFT_STORAGE_KEY)
    }
  }, [query.data])

  useEffect(() => {
    if (!query.data) {
      return
    }
    try {
      if (draft) {
        window.localStorage.setItem(
          GATEWAY_DRAFT_STORAGE_KEY,
          JSON.stringify({
            baseUpdatedAt: query.data.updatedAt ?? 0,
            draft,
          })
        )
      } else {
        window.localStorage.removeItem(GATEWAY_DRAFT_STORAGE_KEY)
      }
    } catch {
      // Ignore storage quota/privacy mode errors.
    }
  }, [draft, query.data])

  useEffect(() => {
    if (!dirty) {
      return
    }
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault()
    }
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [dirty])

  const update = (updater: (current: GatewayConfig) => GatewayConfig) => {
    setDraft((prev) => updater(cloneConfig(prev ?? query.data ?? EMPTY_CONFIG)))
  }

  const save = useMutation({
    mutationFn: saveGatewayConfig,
    onSuccess: (saved) => {
      queryClient.setQueryData(['xiaocong-gateway-config'], saved)
      setDraft(null)
      toast.success(pendingMessageRef.current ?? '网关配置已保存并生效')
      pendingMessageRef.current = null
    },
    onError: (error) => {
      pendingMessageRef.current = null
      handleServerError(error)
      queryClient.invalidateQueries({ queryKey: ['xiaocong-gateway-config'] })
    },
  })

  const saveNow = (
    updater: (current: GatewayConfig) => GatewayConfig,
    successMessage?: string
  ) => {
    const next = updater(cloneConfig(draft ?? query.data ?? EMPTY_CONFIG))
    setDraft(next)
    pendingMessageRef.current = successMessage ?? null
    save.mutate(next)
  }

  const discardDraft = () => {
    setDraft(null)
    try {
      window.localStorage.removeItem(GATEWAY_DRAFT_STORAGE_KEY)
    } catch {
      // Ignore storage errors.
    }
    queryClient.invalidateQueries({ queryKey: ['xiaocong-gateway-config'] })
    toast.success('已放弃草稿修改')
  }

  const tabs: Array<{ id: GatewayTab; label: string }> = [
    { id: 'groups', label: `线路分组 (${config.groups.length})` },
    { id: 'lines', label: `上游线路 (${config.lines.length})` },
    { id: 'workflows', label: `工作流 (${config.workflows.length})` },
    { id: 'tasks', label: '任务记录' },
  ]

  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>智能网关</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {dirty ? (
          <Button
            variant='outline'
            size='sm'
            disabled={save.isPending}
            onClick={discardDraft}
          >
            放弃修改
          </Button>
        ) : null}
        <Button
          size='sm'
          disabled={!dirty || save.isPending}
          onClick={() => {
            pendingMessageRef.current = null
            save.mutate(config)
          }}
        >
          {save.isPending ? <Loader2 className='animate-spin' /> : <Save />}
          {dirty ? '保存配置 *' : '保存配置'}
        </Button>
        <Button
          variant='outline'
          size='sm'
          disabled={config.workflows.length === 0}
          onClick={() => setTestRunOpen(true)}
        >
          <FlaskConical />
          试运行
        </Button>
        <Button
          variant='outline'
          size='sm'
          disabled={query.isFetching || save.isPending}
          onClick={() => query.refetch()}
        >
          <RefreshCw className={query.isFetching ? 'animate-spin' : ''} />
          刷新
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <div className='flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-xs'>
            <div className='space-y-1'>
              <div className='text-sm font-medium'>下游统一入口</div>
              <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1'>
                <span className='font-mono'>
                  提交 POST /v1/xiaocong/gateway/task
                </span>
                <span className='font-mono'>
                  查询 GET /v1/xiaocong/gateway/task/:id
                </span>
                <span>鉴权：sk- 令牌（Authorization: Bearer sk-...）</span>
              </div>
            </div>
            <div className='text-muted-foreground flex items-center gap-2'>
              {dirty ? (
                <Badge variant='secondary'>有未保存修改</Badge>
              ) : (
                <Badge variant='outline'>已同步</Badge>
              )}
              <span>更新于 {formatUnix(config.updatedAt)}</span>
            </div>
          </div>

          <div className='flex flex-wrap gap-2'>
            {tabs.map((item) => (
              <Button
                key={item.id}
                type='button'
                size='sm'
                variant={tab === item.id ? 'default' : 'outline'}
                onClick={() => setTab(item.id)}
              >
                {item.label}
              </Button>
            ))}
          </div>

          {query.isLoading ? (
            <div className='text-muted-foreground flex items-center gap-2 rounded-lg border p-8 text-sm'>
              <Loader2 className='animate-spin' />
              正在加载网关配置…
            </div>
          ) : null}

          {query.isError ? (
            <div className='border-destructive/40 bg-destructive/5 text-destructive flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-xs'>
              <span>
                加载网关配置失败：
                {query.error instanceof Error
                  ? query.error.message
                  : '请稍后重试'}
              </span>
              <Button
                variant='outline'
                size='sm'
                onClick={() => query.refetch()}
              >
                重试
              </Button>
            </div>
          ) : null}

          {!query.isLoading && !query.isError ? (
            <>
              {tab === 'groups' ? (
                <GroupsPanel config={config} update={update} />
              ) : null}
              {tab === 'lines' ? (
                <LinesPanel config={config} update={update} />
              ) : null}
              {tab === 'workflows' ? (
                <WorkflowsPanel
                  config={config}
                  update={update}
                  saveNow={saveNow}
                />
              ) : null}
              {tab === 'tasks' ? <TasksPanel /> : null}
            </>
          ) : null}
        </div>
      </SectionPageLayout.Content>

      {testRunOpen ? (
        <TestRunDialog
          open
          onOpenChange={(open) => {
            if (!open) {
              setTestRunOpen(false)
            }
          }}
          config={savedConfig}
          workflow={null}
        />
      ) : null}
    </SectionPageLayout>
  )
}
