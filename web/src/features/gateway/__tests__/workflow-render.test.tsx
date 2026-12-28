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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { getGatewayConfig, listGatewayTasks } from '../api'
import { TestRunDialog } from '../components/test-run-dialog'
import { GatewayPage } from '../index'
import type { GatewayConfig } from '../types'

vi.mock('../api', () => ({
  getGatewayConfig: vi.fn(),
  saveGatewayConfig: vi.fn(),
  testRunGateway: vi.fn(),
  listGatewayTasks: vi.fn(),
  getGatewayTaskDetail: vi.fn(),
  retryGatewayTask: vi.fn(),
}))

const sampleConfig: GatewayConfig = {
  version: 1,
  updatedAt: 1797527436,
  groups: [
    {
      id: 'grp_video_demo',
      name: '视频生成-默认组',
      type: 'video',
      pollingEnabled: true,
      maxAttempts: 2,
      enabled: true,
    },
  ],
  lines: [
    {
      id: 'line_a_demo',
      code: 'line_a',
      name: '供应商A',
      type: 'video',
      groupId: 'grp_video_demo',
      weight: 100,
      enabled: true,
      provider: {
        baseUrl: 'https://api-a.example.com',
        protocol: 'http',
        taskPath: '/v1/generate',
        pollPath: '/v1/tasks/{remote_id}',
      },
    },
  ],
  workflows: [
    {
      id: 'wf_video_demo',
      apiCode: 'video_generate',
      name: '音频驱动视频生成',
      type: 'video',
      enabled: true,
      defaultGroupId: 'grp_video_demo',
      inputSchema: [
        { key: 'model', type: 'string', required: true },
        { key: 'audio_url', type: 'string', required: true },
        { key: 'prompt', type: 'string' },
        {
          key: 'qt_data',
          type: 'object',
          children: [
            { key: 'qt_A', type: 'string' },
            { key: 'qt_b', type: 'string' },
          ],
        },
      ],
      bindings: [
        {
          lineCode: 'line_a',
          enabled: true,
          requestMapping: {
            model: '{{model}}',
            audioURL: '{{audio_url}}',
            prompt: '{{prompt | default: 默认提示词}}',
            qt_data: { cesA: '{{qt_data.qt_A}}', cesB: '{{qt_data.qt_b}}' },
          },
          responseFields: {
            code: 'code',
            id: 'data.task_id',
            status: 'data.status',
            videoUrl: 'data.video_url',
            ysData: 'data',
          },
          statusMap: {
            pending: ['QUEUED'],
            success: ['SUCCEEDED'],
            failed: ['FAILED'],
          },
        },
      ],
      outputTemplate: {
        code: '{{code}}',
        id: '{{id}}',
        status: '{{status}}',
        ys_data: { code: '{{ys_data.code}}', video_url: '{{video_url}}' },
      },
      poll: { intervalSec: 3, maxDurationSec: 1800 },
    },
  ],
}

describe('GatewayPage sample config', () => {
  it('renders tabs and opens the visual workflow editor', async () => {
    vi.mocked(getGatewayConfig).mockResolvedValue(sampleConfig)
    vi.mocked(listGatewayTasks).mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      pageSize: 20,
    })
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={queryClient}>
        <GatewayPage />
      </QueryClientProvider>
    )
    expect(await screen.findByText('智能网关')).toBeTruthy()
    fireEvent.click(await screen.findByText(/工作流 \(1\)/))
    expect(await screen.findByText('video_generate')).toBeTruthy()
    fireEvent.click(screen.getByText('编辑'))
    expect(
      await screen.findByText(/编辑工作流 · video_generate/)
    ).toBeTruthy()
    expect(screen.getByText('线路判断')).toBeTruthy()
    expect(screen.getByText('字段整理')).toBeTruthy()
    expect(screen.getByLabelText('新增线路判断分支')).toBeTruthy()
  })
})

describe('TestRunDialog with sample config', () => {
  it('renders preview dialog for the sample workflow', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={queryClient}>
        <TestRunDialog
          open
          onOpenChange={vi.fn()}
          config={sampleConfig}
          workflow={sampleConfig.workflows[0]}
        />
      </QueryClientProvider>
    )
    expect(await screen.findByText('运行试运行')).toBeTruthy()
  })
})
