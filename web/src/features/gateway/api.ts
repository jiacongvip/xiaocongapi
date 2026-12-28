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
import { api, type ApiRequestConfig } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

import { normalizeGatewayConfig } from './lib/utils'
import type {
  ApiResponse,
  GatewayConfig,
  GatewayTaskDetail,
  GatewayTaskList,
  GatewayTestRunRequest,
  GatewayTestRunResult,
} from './types'

const mutationConfig: ApiRequestConfig = {
  skipBusinessError: true,
  skipErrorHandler: true,
}

function requireSuccess<T>(response: ApiResponse<T>): T {
  if (!response.success) {
    throw createServerError(response)
  }
  return response.data
}

export async function getGatewayConfig(): Promise<GatewayConfig> {
  const response = await api.get<ApiResponse<{ config: GatewayConfig }>>(
    '/api/xiaocong/gateway/config'
  )
  return normalizeGatewayConfig(requireSuccess(response.data).config)
}

export async function saveGatewayConfig(
  config: GatewayConfig
): Promise<GatewayConfig> {
  const response = await api.put<ApiResponse<{ config: GatewayConfig }>>(
    '/api/xiaocong/gateway/config',
    config,
    mutationConfig
  )
  return normalizeGatewayConfig(requireSuccess(response.data).config)
}

export async function testRunGateway(
  request: GatewayTestRunRequest
): Promise<GatewayTestRunResult> {
  const response = await api.post<
    ApiResponse<{ result: GatewayTestRunResult }>
  >('/api/xiaocong/gateway/test-run', request, mutationConfig)
  return requireSuccess(response.data).result
}

export async function listGatewayTasks(params: {
  page: number
  pageSize: number
  apiCode?: string
  status?: string
}): Promise<GatewayTaskList> {
  const response = await api.get<ApiResponse<GatewayTaskList>>(
    '/api/xiaocong/gateway/tasks',
    {
      params: {
        page: params.page,
        page_size: params.pageSize,
        apiCode: params.apiCode || undefined,
        status: params.status || undefined,
      },
    }
  )
  return requireSuccess(response.data)
}

export async function getGatewayTaskDetail(
  id: string
): Promise<GatewayTaskDetail> {
  const response = await api.get<ApiResponse<{ task: GatewayTaskDetail }>>(
    `/api/xiaocong/gateway/tasks/${encodeURIComponent(id)}`
  )
  return requireSuccess(response.data).task
}

export async function retryGatewayTask(id: string): Promise<GatewayTaskDetail> {
  const response = await api.post<ApiResponse<{ task: GatewayTaskDetail }>>(
    `/api/xiaocong/gateway/tasks/${encodeURIComponent(id)}/retry`,
    undefined,
    mutationConfig
  )
  return requireSuccess(response.data).task
}
