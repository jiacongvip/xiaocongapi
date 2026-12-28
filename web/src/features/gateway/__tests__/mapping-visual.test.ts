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
  flattenInputFields,
  mappingNodesToObject,
  parseMappingNodes,
} from '../lib/mapping-visual'

describe('visual mapping round trip', () => {
  test('keeps request mapping values, defaults and nested objects', () => {
    const mapping = {
      model: '{{model}}',
      audioURL: '{{audio_url}}',
      prompt: '{{prompt | default: 默认提示词}}',
      seconds: '{{seconds | default: 5}}',
      qt_data: {
        cesA: '{{qt_data.qt_A}}',
        cesB: '{{qt_data.qt_b}}',
      },
    }
    const nodes = parseMappingNodes(mapping)
    expect(nodes).not.toBeNull()
    expect(mappingNodesToObject(nodes ?? [])).toEqual(mapping)
  })

  test('keeps literal numbers, booleans and strings', () => {
    const mapping = { fixed: 5, flag: true, text: 'hello' }
    const nodes = parseMappingNodes(mapping)
    expect(nodes).not.toBeNull()
    expect(mappingNodesToObject(nodes ?? [])).toEqual(mapping)
  })

  test('keeps nested output template structure', () => {
    const template = {
      code: '{{code}}',
      id: '{{id}}',
      status: '{{status}}',
      ys_data: {
        code: '{{ys_data.code}}',
        created: '{{ys_data.created}}',
        status: '{{status}}',
        video_url: '{{ys_data.video_url}}',
      },
    }
    const nodes = parseMappingNodes(template)
    expect(nodes).not.toBeNull()
    expect(mappingNodesToObject(nodes ?? [])).toEqual(template)
  })

  test('falls back to raw JSON when the mapping has arrays or mixed text', () => {
    expect(parseMappingNodes({ list: ['{{a}}', '{{b}}'] })).toBeNull()
    expect(parseMappingNodes({ url: 'https://{{host}}/v1' })).toBeNull()
  })

  test('keeps per-line array element templates', () => {
    const mapping = {
      typeUrl: {
        $map: '{{imgs}}',
        $as: { type: 'image', url: '{{item.url}}' },
      },
      imageUrl: {
        $map: '{{imgs}}',
        $as: { image_url: '{{item.url}}' },
      },
      plainUrls: {
        $map: '{{imgs}}',
        $as: '{{item.url}}',
      },
      custom: {
        $map: '{{imgs}}',
        $as: { type: 'image', url: '{{item.url}}', index: '{{index1}}' },
      },
      omitEmpty: {
        $map: '{{imgs}}',
        $as: { image_url: '{{item.url}}' },
        $omitWhenEmpty: true,
      },
      withDefault: {
        $map: '{{imgs}}',
        $as: { image_url: '{{item.url}}' },
        $default: [
          'https://cdn.example.com/default.png',
          { url: 'https://cdn.example.com/default2.png' },
        ],
      },
    }
    const nodes = parseMappingNodes(mapping)
    expect(nodes).not.toBeNull()
    expect(nodes?.map((node) => node.arrayFormat)).toEqual([
      'type_url',
      'image_url',
      'url',
      'custom',
      'image_url',
      'image_url',
    ])
    expect(nodes?.[4].omitWhenEmpty).toBe(true)
    expect(nodes?.[5].defaultValue).toContain('default.png')
    expect(mappingNodesToObject(nodes ?? [])).toEqual(mapping)
  })

  test('rejects non-array default values for array mappings', () => {
    const nodes = parseMappingNodes({
      imgs: {
        $map: '{{imgs}}',
        $as: { image_url: '{{item.url}}' },
      },
    })
    expect(nodes).not.toBeNull()
    const broken = nodes?.map((node) => ({
      ...node,
      defaultValue: '{"url":"https://cdn.example.com/a.png"}',
    }))
    expect(() => mappingNodesToObject(broken ?? [])).toThrow('必须是 JSON 数组')
  })


  test('keeps filtered, switch, references and concat mappings', () => {
    const switchTemplate = {
      $switch: '{{item.type}}',
      cases: {
        image: { type: 'image_url', image_url: { url: '{{item.url}}' } },
        video: { type: 'video_url', video_url: { url: '{{item.url}}' } },
        audio: { type: 'audio_url', audio_url: { url: '{{item.url}}' } },
      },
      default: { type: 'image_url', image_url: { url: '{{item.url}}' } },
    }
    const mapping = {
      references: {
        $map: '{{references}}',
        $as: { type: '{{item.type}}', url: '{{item.url}}', name: '{{item.name}}' },
      },
      media: {
        $map: '{{references}}',
        $as: switchTemplate,
      },
      imagesWithDefault: {
        $map: '{{references}}',
        $as: '{{item.url}}',
        $filter: { type: 'image' },
        $default: ['https://cdn.example.com/default.png'],
        $omitWhenEmpty: true,
      },
      multiFilter: {
        $map: '{{references}}',
        $as: { image_url: '{{item.url}}' },
        $filter: { type: ['image', 'video'] },
        $omitWhenEmpty: true,
      },
      content: {
        $concat: [
          { type: 'text', text: '{{prompt}}' },
          {
            $map: '{{references}}',
            $filter: { type: 'image' },
            $as: switchTemplate,
          },
          {
            $map: '{{references}}',
            $filter: { type: 'video' },
            $as: { type: 'video_url', video_url: { url: '{{item.url}}' } },
          },
          {
            $map: '{{references}}',
            $filter: { type: 'audio' },
            $as: '{{item.url}}',
          },
        ],
        $omitWhenEmpty: true,
      },
    }
    const nodes = parseMappingNodes(mapping)
    expect(nodes).not.toBeNull()
    expect(nodes?.map((node) => node.arrayFormat)).toEqual([
      'references',
      'media_switch',
      'url',
      'image_url',
      undefined,
    ])
    expect(nodes?.[2].filterField).toBe('type')
    expect(nodes?.[2].filterValue).toBe('image')
    expect(nodes?.[3].filterValue).toBe('["image","video"]')
    expect(nodes?.[4].arrayMode).toBe('concat')
    expect(nodes?.[4].concatParts?.length).toBe(4)
    expect(mappingNodesToObject(nodes ?? [])).toEqual(mapping)
  })

  test('keeps custom reference type value mapping', () => {
    const mapping = {
      referencesA: {
        $map: '{{references}}',
        $as: {
          type: {
            $switch: '{{item.type}}',
            cases: { image: 'img', audio: 'audios' },
            default: '{{item.type}}',
          },
          url: '{{item.url}}',
          name: '{{item.name}}',
        },
      },
      content: {
        $concat: [
          { type: 'text', text: '{{prompt}}' },
          {
            $map: '{{references}}',
            $filter: { type: 'image' },
            $as: {
              type: {
                $switch: '{{item.type}}',
                cases: { image: 'images' },
                default: '{{item.type}}',
              },
              url: '{{item.url}}',
              name: '{{item.name}}',
            },
          },
        ],
      },
    }
    const nodes = parseMappingNodes(mapping)
    expect(nodes).not.toBeNull()
    expect(nodes?.[0].arrayFormat).toBe('references')
    expect(nodes?.[0].typeMap).toEqual({
      image: 'img',
      video: '',
      audio: 'audios',
    })
    expect(nodes?.[1].concatParts?.[1].typeMap?.image).toBe('images')
    expect(mappingNodesToObject(nodes ?? [])).toEqual(mapping)
  })

  test('flattens nested input field paths', () => {
    expect(
      flattenInputFields([
        { key: 'model', type: 'string' },
        {
          key: 'qt_data',
          type: 'object',
          children: [
            { key: 'qt_A', type: 'string' },
            { key: 'qt_b', type: 'string' },
          ],
        },
      ])
    ).toEqual(['model', 'qt_data', 'qt_data.qt_A', 'qt_data.qt_b'])
  })
})
