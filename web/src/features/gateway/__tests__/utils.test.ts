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
import { describe, expect, test } from 'vitest'

import {
  buildSampleInput,
  normalizeGatewayConfig,
  parseJsonObject,
  prettyJson,
  resolveResponseFieldNames,
  splitStatusList,
  toEditableFields,
} from '../lib/utils'

describe('gateway draft helpers', () => {
  test('parseJsonObject treats blank text as empty object', () => {
    expect(parseJsonObject('   ', '请求映射')).toEqual({})
  })

  test('parseJsonObject rejects invalid JSON and non-object payloads', () => {
    expect(() => parseJsonObject('{bad', '请求映射')).toThrow(
      '请求映射 不是合法的 JSON'
    )
    expect(() => parseJsonObject('[1,2]', '请求映射')).toThrow(
      '请求映射 必须是 JSON 对象'
    )
    expect(() => parseJsonObject('"text"', '请求映射')).toThrow(
      '请求映射 必须是 JSON 对象'
    )
  })

  test('parseJsonObject keeps nested mapping structure', () => {
    expect(
      parseJsonObject(
        '{"qt_data": {"cesA": "{{qt_data.qt_A}}"}, "seconds": "{{seconds | default: 5}}"}',
        '请求映射'
      )
    ).toEqual({
      qt_data: { cesA: '{{qt_data.qt_A}}' },
      seconds: '{{seconds | default: 5}}',
    })
  })

  test('splitStatusList splits, trims and deduplicates status values', () => {
    expect(splitStatusList(' QUEUED, running，QUEUED; ')).toEqual([
      'QUEUED',
      'running',
    ])
    expect(splitStatusList('')).toEqual([])
  })

  test('buildSampleInput follows nested input schema types', () => {
    expect(
      buildSampleInput([
        { key: 'prompt', type: 'string', required: true },
        { key: 'seconds', type: 'number' },
        { key: 'fast', type: 'boolean' },
        {
          key: 'qt_data',
          type: 'object',
          children: [{ key: 'qt_A', type: 'string' }],
        },
      ])
    ).toEqual({
      prompt: '',
      seconds: 0,
      fast: false,
      qt_data: { qt_A: '' },
    })
  })

  test('prettyJson formats JSON strings and leaves plain text untouched', () => {
    expect(prettyJson('{"code":0}')).toBe('{\n  "code": 0\n}')
    expect(prettyJson('upstream error')).toBe('upstream error')
    expect(prettyJson('')).toBe('')
  })

  test('resolveResponseFieldNames fills defaults and trims custom names', () => {
    expect(resolveResponseFieldNames()).toEqual({
      code: 'code',
      id: 'id',
      status: 'status',
      videoUrl: 'video_url',
      ysData: 'ys_data',
    })
    expect(
      resolveResponseFieldNames({
        code: ' ret_code ',
        id: '',
        status: 'state',
        videoUrl: 'image_url',
      })
    ).toEqual({
      code: 'ret_code',
      id: 'id',
      status: 'state',
      videoUrl: 'image_url',
      ysData: 'ys_data',
    })
  })

  test('toEditableFields gives every nested field a distinct uid', () => {
    const fields = toEditableFields([
      {
        key: 'qt_data',
        type: 'object',
        children: [{ key: 'qt_A', type: 'string' }],
      },
      {
        key: 'qt_data',
        type: 'object',
        children: [{ key: 'qt_B', type: 'string' }],
      },
    ])
    const ids = [
      fields[0].uid,
      fields[1].uid,
      fields[0].children?.[0].uid,
      fields[1].children?.[0].uid,
    ]
    expect(new Set(ids).size).toBe(4)
    expect(fields[0].children?.[0].key).toBe('qt_A')
  })
})

describe('normalizeGatewayConfig', () => {
  test('coerces null arrays from Go nil slices into empty arrays', () => {
    const cfg = normalizeGatewayConfig({
      version: 1,
      updatedAt: 0,
      groups: null,
      lines: null,
      workflows: null,
    } as unknown as Parameters<typeof normalizeGatewayConfig>[0])
    expect(cfg.groups).toEqual([])
    expect(cfg.lines).toEqual([])
    expect(cfg.workflows).toEqual([])
  })
})
