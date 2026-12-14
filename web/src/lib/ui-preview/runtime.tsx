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

For commercial licensing, please contact support@quantumnous.com
*/
/* oxlint-disable react/only-export-components */
import type {
  AxiosInstance,
  AxiosResponse,
  InternalAxiosRequestConfig,
} from 'axios'
import { Link } from '@tanstack/react-router'
import { DEFAULT_LOGO, DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import { ROLE } from '@/lib/roles'
import { useAuthStore, type AuthBundle } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

export const IS_UI_PREVIEW = true

export const UI_PREVIEW_BANNER =
  '界面预览·示例数据·不连接真实服务'

export const DEMO_API_KEY = 'DEMO-NOT-A-VALID-KEY'
const DEMO_ACCESS_TOKEN = 'PREVIEW-NOT-A-VALID-TOKEN'

const PREVIEW_NOTICE =
  '界面预览·示例数据·不连接真实服务，该操作未发往真实服务。'

type DemoKey = {
  id: number
  name: string
  key: string
  status: number
  remain_quota: number
  used_quota: number
  unlimited_quota: boolean
  expired_time: number
  created_time: number
  accessed_time: number
  group: string
  auto_groups: string[] | null
  cross_group_retry: boolean
  model_limits_enabled: boolean
  model_limits: string
  allow_ips: string
  allow_user_quota_query: boolean
}

const nowSec = () => Math.floor(Date.now() / 1000)

const demoUser = {
  id: 900001,
  username: 'preview-demo',
  display_name: '预览示例账户',
  email: 'preview@example.invalid',
  role: ROLE.USER,
  status: 1,
  group: 'default',
  quota: 1_000_000,
  used_quota: 2_400,
  request_count: 10,
  has_password: true,
}

function createDemoBundle(): AuthBundle {
  const ts = nowSec()
  return {
    access_token: DEMO_ACCESS_TOKEN,
    token_type: 'Bearer',
    access_expires_at: ts + 60 * 60 * 24,
    user: demoUser,
    session: {
      sid: 'preview-demo-session',
      current: true,
      login_method: 'preview',
      ip: '127.0.0.1',
      user_agent: 'ui-preview',
      created_at: ts,
      last_active_at: ts,
      expires_at: ts + 60 * 60 * 24,
    },
  }
}

const demoKeys: DemoKey[] = [
  {
    id: 9001,
    name: '示例密钥（非真实）',
    key: 'DEMO********KEY',
    status: 1,
    remain_quota: 500_000,
    used_quota: 1_200,
    unlimited_quota: false,
    expired_time: -1,
    created_time: nowSec() - 86400,
    accessed_time: nowSec() - 3600,
    group: 'default',
    auto_groups: null,
    cross_group_retry: false,
    model_limits_enabled: false,
    model_limits: '',
    allow_ips: '',
    allow_user_quota_query: false,
  },
  {
    id: 9002,
    name: '示例密钥 · 已停用（非真实）',
    key: 'DEMO********OFF',
    status: 2,
    remain_quota: 0,
    used_quota: 800,
    unlimited_quota: false,
    expired_time: -1,
    created_time: nowSec() - 172800,
    accessed_time: nowSec() - 86400,
    group: 'default',
    auto_groups: null,
    cross_group_retry: false,
    model_limits_enabled: false,
    model_limits: '',
    allow_ips: '',
    allow_user_quota_query: false,
  },
]

let nextKeyId = 9100

export const previewStatusData = {
  version: 'preview',
  system_name: DEFAULT_SYSTEM_NAME,
  logo: DEFAULT_LOGO,
  github_oauth: false,
  discord_oauth: false,
  oidc_enabled: false,
  linuxdo_oauth: false,
  telegram_oauth: false,
  passkey_login: false,
  wechat_login: false,
  turnstile_check: false,
  email_verification: false,
  self_use_mode_enabled: false,
  display_in_currency: false,
  display_token_stat_enabled: true,
  demo_site_enabled: false,
  register_enabled: true,
  password_login_enabled: true,
  password_login_encryption_enabled: false,
  password_register_enabled: true,
  oauth_register_enabled: false,
  api_info_enabled: false,
  announcements_enabled: false,
  faq_enabled: false,
  uptime_kuma_enabled: false,
  HeaderNavModules: JSON.stringify({
    home: true,
    console: true,
    docs: true,
    about: false,
    pricing: { enabled: false, requireAuth: false },
    rankings: { enabled: false, requireAuth: false },
  }),
  docs_link: '',
}

function ok(data: unknown = null, message = UI_PREVIEW_BANNER) {
  return { success: true, message, data }
}

function fail(message: string) {
  return { success: false, message }
}

export function previewPathname(url = ''): string {
  try {
    return new URL(url, 'http://ui-preview.local').pathname
  } catch {
    return url.split('?')[0] || ''
  }
}

function listKeys() {
  return ok({
    items: demoKeys.map((item) => ({ ...item })),
    total: demoKeys.length,
    page: 1,
    page_size: 50,
  })
}

const demoLogs = [
  {
    id: 8001,
    user_id: demoUser.id,
    created_at: nowSec() - 7200,
    type: 2,
    content: '示例用量（非真实）',
    username: demoUser.username,
    token_name: '示例密钥（非真实）',
    model_name: 'demo-model',
    quota: 1_200,
    prompt_tokens: 12,
    completion_tokens: 24,
    use_time: 1,
    is_stream: false,
    channel: 0,
    channel_name: '示例',
    token_id: 9001,
    group: 'default',
    ip: '127.0.0.1',
    other: '',
    request_id: 'demo-request-1',
    upstream_request_id: '',
  },
  {
    id: 8002,
    user_id: demoUser.id,
    created_at: nowSec() - 3600,
    type: 2,
    content: '示例用量（非真实）',
    username: demoUser.username,
    token_name: '示例密钥（非真实）',
    model_name: 'demo-model',
    quota: 800,
    prompt_tokens: 8,
    completion_tokens: 16,
    use_time: 1,
    is_stream: false,
    channel: 0,
    channel_name: '示例',
    token_id: 9001,
    group: 'default',
    ip: '127.0.0.1',
    other: '',
    request_id: 'demo-request-2',
    upstream_request_id: '',
  },
]

export function resolvePreviewApi(
  method: string,
  url: string,
  body?: unknown
): Record<string, unknown> {
  const path = previewPathname(url)
  const verb = method.toLowerCase()
  const isWrite = ['post', 'put', 'patch', 'delete'].includes(verb)

  if (path === '/api/status' && verb === 'get') {
    return ok(previewStatusData)
  }
  if (path === '/api/setup' && verb === 'get') {
    return ok({ status: true })
  }
  if (path === '/api/user/self' && verb === 'get') {
    return ok(demoUser)
  }
  if (
    (path === '/api/user/login' ||
      path === '/api/user/register' ||
      path === '/api/user/auth/refresh' ||
      path.endsWith('/login')) &&
    isWrite
  ) {
    return ok(createDemoBundle(), UI_PREVIEW_BANNER)
  }
  if (path === '/api/token/' || path === '/api/token') {
    if (verb === 'get') return listKeys()
    if (verb === 'post') {
      const payload = (body && typeof body === 'object' ? body : {}) as {
        name?: string
      }
      const created: DemoKey = {
        id: nextKeyId++,
        name: payload.name || '示例密钥（非真实）',
        key: 'DEMO********NEW',
        status: 1,
        remain_quota: 0,
        used_quota: 0,
        unlimited_quota: true,
        expired_time: -1,
        created_time: nowSec(),
        accessed_time: nowSec(),
        group: 'default',
        auto_groups: null,
        cross_group_retry: false,
        model_limits_enabled: false,
        model_limits: '',
        allow_ips: '',
        allow_user_quota_query: false,
      }
      demoKeys.unshift(created)
      return ok({ ...created })
    }
    if (verb === 'put') {
      const payload = (body && typeof body === 'object' ? body : {}) as {
        id?: number
        status?: number
        name?: string
      }
      const current = demoKeys.find((item) => item.id === payload.id)
      if (current) {
        const patch = payload as Record<string, unknown>
        if (typeof payload.status === 'number') current.status = payload.status
        if (payload.name) current.name = payload.name
        if (typeof patch.remain_quota === 'number') {
          current.remain_quota = patch.remain_quota
        }
        if (typeof patch.unlimited_quota === 'boolean') {
          current.unlimited_quota = patch.unlimited_quota
        }
        if (typeof patch.expired_time === 'number') {
          current.expired_time = patch.expired_time
        }
        if (typeof patch.group === 'string') current.group = patch.group
        if (typeof patch.allow_ips === 'string') current.allow_ips = patch.allow_ips
        if (typeof patch.model_limits === 'string') {
          current.model_limits = patch.model_limits
        }
        return ok({ ...current })
      }
      return fail(PREVIEW_NOTICE)
    }
  }
  if (path === '/api/token/search' && verb === 'get') {
    return listKeys()
  }
  const keyMatch = path.match(/^\/api\/token\/(\d+)(?:\/(key)?)?\/?$/)
  if (keyMatch) {
    const id = Number(keyMatch[1])
    const current = demoKeys.find((item) => item.id === id)
    if (verb === 'delete') {
      const index = demoKeys.findIndex((item) => item.id === id)
      if (index >= 0) demoKeys.splice(index, 1)
      return ok(true)
    }
    if (keyMatch[2] === 'key' && verb === 'post') {
      return ok({ key: DEMO_API_KEY })
    }
    if (verb === 'get' && current) return ok({ ...current })
  }
  if (path.startsWith('/api/log') && verb === 'get') {
    if (path.includes('/stat')) {
      return ok({ quota: 2400, rpm: 0, tpm: 0, preview: true })
    }
    return ok({
      items: demoLogs,
      total: demoLogs.length,
      page: 1,
      page_size: 20,
    })
  }
  if (path === '/api/uptime/status') {
    return ok([])
  }
  if (
    path === '/api/data' ||
    path === '/api/data/self' ||
    path === '/api/data/flow' ||
    path === '/api/data/flow/self' ||
    path === '/api/data/users'
  ) {
    const ts = nowSec()
    return ok([
      {
        created_at: ts - 3600,
        quota: 1200,
        count: 3,
        token_used: 40,
        model_name: 'demo-model',
        username: demoUser.username,
      },
      {
        created_at: ts - 86400,
        quota: 800,
        count: 2,
        token_used: 24,
        model_name: 'demo-model',
        username: demoUser.username,
      },
      {
        created_at: ts - 3 * 86400,
        quota: 400,
        count: 1,
        token_used: 16,
        model_name: 'demo-model',
        username: demoUser.username,
      },
    ])
  }
  if (path === '/api/user/models' || path === '/api/user/self/groups') {
    return ok(path.includes('models') ? ['demo-model'] : {})
  }
  if (path === '/api/token/auto-groups') {
    return ok({ groups: [], max_count: 0 })
  }
  if (
    path.includes('/pay') ||
    path.includes('/topup') ||
    path.includes('/stripe') ||
    path.includes('/waffo') ||
    path.includes('/creem')
  ) {
    if (isWrite) {
      return fail('界面预览·支付已禁用，未连接真实服务')
    }
    return ok({
      preview: true,
      notice: UI_PREVIEW_BANNER,
      enable_online_topup: false,
      enable_stripe_topup: false,
    })
  }

  return isWrite ? fail(PREVIEW_NOTICE) : ok(null)
}

export function seedUiPreviewConfig(): void {
  useSystemConfigStore.getState().setConfig({
    systemName: previewStatusData.system_name,
    logo: previewStatusData.logo,
  })
  try {
    window.localStorage.setItem(
      'status',
      JSON.stringify(previewStatusData)
    )
  } catch {
    /* ignore */
  }
  if (typeof document !== 'undefined') {
    document.title = previewStatusData.system_name
  }
}

export function seedUiPreviewAuth(): void {
  const bundle = createDemoBundle()
  useAuthStore.getState().auth.setBundle(bundle)
  seedUiPreviewConfig()
}

export function ensurePreviewConsoleSession(): void {
  if (!useAuthStore.getState().auth.user) {
    useAuthStore.getState().auth.setBundle(createDemoBundle())
  }
  seedUiPreviewConfig()
}

export function installUiPreviewApi(api: AxiosInstance): void {
  seedUiPreviewConfig()
  api.defaults.adapter = async (config) => {
    const url = String(config.url || '')
    let body: unknown = config.data
    if (typeof body === 'string') {
      try {
        body = JSON.parse(body)
      } catch {
        /* keep raw */
      }
    }
    const data = resolvePreviewApi(
      String(config.method || 'get'),
      url,
      body
    )
    const response: AxiosResponse = {
      data,
      status: 200,
      statusText: 'OK',
      headers: { 'content-type': 'application/json' },
      config: config as InternalAxiosRequestConfig,
    }
    return response
  }
}

export function shouldSuppressPreviewToasts(): boolean {
  return true
}

export function UiPreviewBanner() {
  return (
    <div className='xc-preview-banner' role='status'>
      <span>{UI_PREVIEW_BANNER}</span>
      <Link to='/dashboard'>查看控制台界面预览</Link>
    </div>
  )
}
