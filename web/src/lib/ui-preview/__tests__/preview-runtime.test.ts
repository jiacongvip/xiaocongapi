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

import { describe, expect, test } from 'vitest'

import {
  DEMO_API_KEY,
  previewPathname,
  resolvePreviewApi,
  UI_PREVIEW_BANNER,
} from '../runtime'

describe('ui preview API resolver', () => {
  test('returns branded public status without account secrets', () => {
    const result = resolvePreviewApi('GET', '/api/status')
    expect(result.success).toBe(true)
    expect(result.data).toMatchObject({
      system_name: '小葱',
      github_oauth: false,
      turnstile_check: false,
    })
    expect(JSON.stringify(result)).not.toContain('sk-')
    expect(JSON.stringify(result.data)).not.toContain(DEMO_API_KEY)
  })

  test('reveals only the documented demo key string', () => {
    const result = resolvePreviewApi('POST', '/api/token/9001/key')
    expect(result).toEqual({
      success: true,
      message: UI_PREVIEW_BANNER,
      data: { key: DEMO_API_KEY },
    })
  })

  test('blocks payment writes with a labeled preview failure', () => {
    const result = resolvePreviewApi('POST', '/api/user/pay', {})
    expect(result.success).toBe(false)
    expect(String(result.message)).toContain('支付已禁用')
  })

  test('parses relative API paths', () => {
    expect(previewPathname('/api/token/?p=1')).toBe('/api/token/')
  })

  test('returns labeled overview, keys, usage, and account samples', () => {
    const usage = resolvePreviewApi('GET', '/api/data/self') as {
      success: boolean
      message: string
      data: Array<{ model_name?: string; quota?: number }>
    }
    expect(usage.success).toBe(true)
    expect(usage.message).toBe(UI_PREVIEW_BANNER)
    expect(usage.data.length).toBeGreaterThan(0)
    expect(usage.data.every((item) => item.model_name === 'demo-model')).toBe(
      true
    )

    const account = resolvePreviewApi('GET', '/api/user/self') as {
      data: { username: string; quota: number }
    }
    expect(account.data.username).toBe('preview-demo')
    expect(account.data.quota).toBeGreaterThan(0)

    const keys = resolvePreviewApi('GET', '/api/token/') as {
      data: { items: Array<{ key: string; name: string }> }
    }
    expect(keys.data.items.length).toBeGreaterThan(0)
    expect(
      keys.data.items.every((item) => item.key.startsWith('DEMO'))
    ).toBe(true)
    expect(JSON.stringify(keys)).not.toContain('sk-')

    const logs = resolvePreviewApi('GET', '/api/log/self') as {
      data: { items: Array<{ content: string }> }
    }
    expect(logs.data.items.some((item) => item.content.includes('示例'))).toBe(
      true
    )
  })

  test('does not implicitly enable marketplace or ranking nav', () => {
    const result = resolvePreviewApi('GET', '/api/status') as {
      data: { HeaderNavModules: string }
    }
    const modules = JSON.parse(result.data.HeaderNavModules)
    expect(modules.pricing.enabled).toBe(false)
    expect(modules.rankings.enabled).toBe(false)
  })
})
