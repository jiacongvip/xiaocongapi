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
export type ApiResponse<T> = {
  success: boolean
  message?: string
  data: T
}

export type GatewayType = 'video' | 'audio' | 'image' | 'text' | 'other'

export type GatewayProtocol = 'http' | 'niwa'

export type GatewayAuthMode = 'header' | 'query'

export type GatewayResponseMode = 'auto' | 'sync' | 'async'

export type GatewayInputFieldType =
  | 'string'
  | 'number'
  | 'boolean'
  | 'object'
  | 'array'

export type GatewayProviderAuth = {
  mode?: GatewayAuthMode
  headerName?: string
  prefix?: string
  queryKey?: string
}

export type GatewayProvider = {
  baseUrl: string
  protocol: GatewayProtocol
  apiKey?: string
  apiSecret?: string
  callbackSecret?: string
  taskPath: string
  pollPath: string
  auth?: GatewayProviderAuth
  headers?: Record<string, string>
  timeoutSec?: number
}

export type GatewayGroup = {
  id: string
  name: string
  type: GatewayType
  pollingEnabled: boolean
  maxAttempts: number
  enabled: boolean
}

export type GatewayLine = {
  id: string
  code: string
  name: string
  type: GatewayType
  groupId: string
  weight: number
  enabled: boolean
  provider: GatewayProvider
}

export type GatewayInputField = {
  key: string
  type: GatewayInputFieldType
  required?: boolean
  defaultValue?: string
  children?: GatewayInputField[]
}

export type GatewayStatusMap = {
  pending?: string[]
  success?: string[]
  failed?: string[]
}

export type GatewayResponseFields = {
  code?: string
  id?: string
  status?: string
  videoUrl?: string
  ysData?: string
}

export type GatewayResponseFieldNames = {
  code?: string
  id?: string
  status?: string
  videoUrl?: string
  ysData?: string
}

export type GatewayBinding = {
  lineCode: string
  enabled: boolean
  priceQuota?: number
  requestMapping: Record<string, unknown>
  responseFields: GatewayResponseFields
  responseFieldNames?: GatewayResponseFieldNames
  statusMap: GatewayStatusMap
}

export type GatewayPollConfig = {
  intervalSec: number
  maxDurationSec: number
}

export type GatewayWorkflow = {
  id: string
  apiCode: string
  name: string
  type: GatewayType
  enabled: boolean
  defaultGroupId: string
  responseMode?: GatewayResponseMode
  priceQuota?: number
  inputSchema: GatewayInputField[]
  bindings: GatewayBinding[]
  outputTemplate: Record<string, unknown>
  poll: GatewayPollConfig
}

export type GatewayConfig = {
  version: number
  updatedAt: number
  groups: GatewayGroup[]
  lines: GatewayLine[]
  workflows: GatewayWorkflow[]
}

export type GatewayTestRunCandidate = {
  lineCode: string
  name: string
  groupId: string
  weight: number
}

export type GatewayTestRunRequest = {
  apiCode: string
  xianlu: string
  input: Record<string, unknown>
  send: boolean
}

export type GatewayTestRunResult = {
  candidates: GatewayTestRunCandidate[]
  responseMode?: GatewayResponseMode
  requestMethod?: string
  requestUrl?: string
  requestHeaders?: Record<string, string>
  requestBody?: string
  upstreamHttpStatus?: number
  upstreamResponse?: string
  extracted?: Record<string, unknown>
  outcome?: string
  output?: unknown
  error?: string
}

export type GatewayTaskStatus = 'pending' | 'running' | 'success' | 'failed'

export type GatewayTaskListItem = {
  id: string
  user_id: number
  api_code: string
  xianlu: string
  line_code: string
  remote_task_id: string
  status: GatewayTaskStatus
  billing_status?: string
  pre_consumed_quota?: number
  quota?: number
  attempts: number
  error: string
  created_at: number
  updated_at: number
  finished_at: number
}

export type GatewayTaskList = {
  items: GatewayTaskListItem[]
  total: number
  page: number
  pageSize: number
}

export type GatewayTaskDetail = GatewayTaskListItem & {
  token_id: number
  input_data: string
  upstream_request: string
  upstream_response: string
  result: string
  attempts_log: string
}

export type GatewayAttemptLog = {
  lineCode: string
  remoteTaskId?: string
  status: string
  error?: string
  startedAt: number
  finishedAt: number
}
