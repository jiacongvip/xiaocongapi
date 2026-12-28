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
import { useState, type ReactNode } from 'react'

import { buildDocsMarkdown, sectionMarkdown } from './docs-markdown'

type Tab = { label: string; code: string }

type NavGroup = {
  title: string
  items: { id: string; label: string }[]
}

const navGroups: NavGroup[] = [
  {
    title: '快速开始',
    items: [
      { id: 'first-call', label: '首次调用 API' },
      { id: 'models', label: '模型 & 价格' },
      { id: 'errors', label: '错误码' },
    ],
  },
  {
    title: 'API 文档',
    items: [
      { id: 'chat', label: '对话补全' },
      { id: 'completions', label: '文本补全' },
      { id: 'messages', label: 'Claude Messages' },
      { id: 'responses', label: 'Responses' },
      { id: 'embeddings', label: '嵌入' },
      { id: 'images', label: '图片生成' },
      { id: 'audio', label: '语音' },
      { id: 'video', label: '视频与任务' },
    ],
  },
  {
    title: '小葱扩展',
    items: [
      { id: 'digital-human', label: '数字人' },
      { id: 'autodl', label: 'AutoDL 算力机' },
      { id: 'gateway', label: '智能网关' },
    ],
  },
  {
    title: '其他',
    items: [
      { id: 'auth', label: '认证与额度' },
      { id: 'sdk', label: 'SDK 与 Agent 工具' },
    ],
  },
]

const tocItems = navGroups.flatMap((g) => g.items)

function CodeTabs({ tabs }: { tabs: Tab[] }) {
  const [active, setActive] = useState(0)
  return (
    <div className='my-5 overflow-hidden rounded-lg border border-[#e5e7eb] bg-[#f8f9fb]'>
      <div className='flex gap-1 border-b border-[#e5e7eb] px-3 pt-2'>
        {tabs.map((tab, i) => (
          <button
            key={tab.label}
            type='button'
            onClick={() => setActive(i)}
            className={`rounded-t-md px-3 py-1.5 text-[13px] transition-colors ${
              i === active
                ? 'bg-white font-medium text-[#1f2328]'
                : 'text-[#6b7280] hover:text-[#1f2328]'
            }`}
          >
            {tab.label}
          </button>
        ))}
      </div>
      <pre className='overflow-x-auto px-4 py-4 text-[13px] leading-6 text-[#1f2328]'>
        <code>{tabs[active]?.code}</code>
      </pre>
    </div>
  )
}

function CodeBlock({ code }: { code: string }) {
  return (
    <pre className='my-4 overflow-x-auto rounded-lg border border-[#e5e7eb] bg-[#f8f9fb] px-4 py-4 text-[13px] leading-6 text-[#1f2328]'>
      <code>{code}</code>
    </pre>
  )
}

function Endpoint({
  method,
  path,
  desc,
}: {
  method: string
  path: string
  desc?: string
}) {
  return (
    <div className='my-4 flex flex-wrap items-center gap-3 rounded-lg border border-[#e5e7eb] bg-[#fbfcfe] px-4 py-3'>
      <span
        className={`inline-flex min-w-[52px] justify-center rounded px-2 py-0.5 font-mono text-[11px] font-semibold ${
          method === 'GET'
            ? 'bg-[#e8f3ff] text-[#1a73e8]'
            : 'bg-[#e9f7ef] text-[#0f7b4f]'
        }`}
      >
        {method}
      </span>
      <code className='font-mono text-[14px] text-[#1f2328]'>{path}</code>
      {desc && <span className='text-[13px] text-[#6b7280]'>{desc}</span>}
    </div>
  )
}

function ParamTable({
  rows,
}: {
  rows: [string, string, string, string][]
}) {
  return (
    <div className='my-5 overflow-x-auto'>
      <table className='w-full border-collapse text-left text-[13px]'>
        <thead>
          <tr className='border-y border-[#e5e7eb] bg-[#fafafa] text-[#6b7280]'>
            <th className='px-3 py-2 font-medium'>参数</th>
            <th className='px-3 py-2 font-medium'>类型</th>
            <th className='px-3 py-2 font-medium'>必填</th>
            <th className='px-3 py-2 font-medium'>说明</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row[0]} className='border-b border-[#f0f1f3]'>
              <td className='px-3 py-2 align-top'>
                <code className='font-mono text-[12px]'>{row[0]}</code>
              </td>
              <td className='px-3 py-2 align-top text-[#6b7280]'>{row[1]}</td>
              <td className='px-3 py-2 align-top text-[#6b7280]'>{row[2]}</td>
              <td className='px-3 py-2 align-top text-[#4b5563]'>{row[3]}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    try {
      const area = document.createElement('textarea')
      area.value = text
      area.style.position = 'fixed'
      area.style.left = '-9999px'
      document.body.appendChild(area)
      area.select()
      const ok = document.execCommand('copy')
      document.body.removeChild(area)
      return ok
    } catch {
      return false
    }
  }
}

function CopyButton({
  text,
  label = '复制 Markdown',
}: {
  text: string
  label?: string
}) {
  const [state, setState] = useState<'idle' | 'copied' | 'error'>('idle')

  const onCopy = async () => {
    const ok = await copyText(text)
    setState(ok ? 'copied' : 'error')
    window.setTimeout(() => setState('idle'), 1600)
  }

  let buttonLabel = label
  if (state === 'copied') {
    buttonLabel = '已复制'
  } else if (state === 'error') {
    buttonLabel = '复制失败'
  }

  return (
    <button
      type='button'
      onClick={onCopy}
      className='inline-flex shrink-0 items-center gap-1.5 rounded-md border border-[#e5e7eb] bg-white px-2.5 py-1.5 text-[12px] text-[#4b5563] transition-colors hover:border-[#4d6bfe] hover:text-[#3151d3]'
    >
      <span className='text-[13px] leading-none'>⧉</span>
      {buttonLabel}
    </button>
  )
}

function Section({
  id,
  title,
  doc,
  children,
}: {
  id: string
  title: string
  doc: string
  children: ReactNode
}) {
  return (
    <section id={id} className='scroll-mt-24 border-b border-[#f0f1f3] pb-12'>
      <div className='mt-12 mb-4 flex items-center justify-between gap-4'>
        <h2 className='text-[26px] font-semibold tracking-tight text-[#1f2328]'>
          {title}
        </h2>
        <CopyButton text={sectionMarkdown(doc, title)} label='复制本节 MD' />
      </div>
      <div className='space-y-4 text-[14px] leading-7 text-[#4b5563]'>
        {children}
      </div>
    </section>
  )
}

function Note({ children }: { children: ReactNode }) {
  return (
    <div className='my-4 rounded-r-lg border-l-[3px] border-[#4d6bfe] bg-[#f5f7ff] px-4 py-3 text-[13px] leading-6 text-[#3b4a6b]'>
      {children}
    </div>
  )
}

export function DeepSeekDocsPage() {
  const [query, setQuery] = useState('')
  const [activeId, setActiveId] = useState('first-call')
  const origin =
    typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:3000'
  const docsMd = buildDocsMarkdown(origin)

  const go = (id: string) => {
    setActiveId(id)
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  const filteredGroups = navGroups
    .map((g) => ({
      ...g,
      items: g.items.filter((i) =>
        i.label.toLowerCase().includes(query.trim().toLowerCase()),
      ),
    }))
    .filter((g) => g.items.length > 0)

  return (
    <div className='min-h-screen bg-white text-[#1f2328] antialiased'>
      <header className='sticky top-0 z-40 border-b border-[#e5e7eb] bg-white/95 backdrop-blur'>
        <div className='mx-auto flex h-16 max-w-[1440px] items-center justify-between gap-6 px-5 lg:px-8'>
          <div className='flex min-w-0 items-center gap-8'>
            <a href='/' className='flex shrink-0 items-center gap-2.5'>
              <span className='flex h-8 w-8 items-center justify-center rounded-lg bg-[#4d6bfe] text-[17px] font-bold text-white'>
                葱
              </span>
              <span className='text-[15px] font-semibold tracking-tight'>
                小葱 API
              </span>
            </a>
            <nav className='hidden items-center gap-1 text-[13px] md:flex'>
              {[
                ['快速开始', 'first-call'],
                ['API 文档', 'chat'],
                ['数字人', 'digital-human'],
                ['算力机', 'autodl'],
                ['智能网关', 'gateway'],
              ].map(([label, id]) => (
                <button
                  key={id}
                  type='button'
                  onClick={() => go(id)}
                  className={`rounded-md px-3 py-1.5 transition-colors ${
                    activeId === id
                      ? 'bg-[#f2f4f8] font-medium text-[#1f2328]'
                      : 'text-[#6b7280] hover:bg-[#f7f8fa] hover:text-[#1f2328]'
                  }`}
                >
                  {label}
                </button>
              ))}
              <a
                href='/autodl'
                className='rounded-md px-3 py-1.5 text-[#6b7280] transition-colors hover:bg-[#f7f8fa] hover:text-[#1f2328]'
              >
                控制台
              </a>
            </nav>
          </div>
          <div className='flex items-center gap-3'>
            <div className='relative hidden sm:block'>
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder='搜索文档'
                className='h-9 w-[180px] rounded-md border border-[#e5e7eb] bg-[#fafafa] pr-3 pl-8 text-[13px] outline-none focus:border-[#4d6bfe] focus:bg-white'
              />
              <span className='pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-[13px] text-[#9ca3af]'>
                ⌕
              </span>
            </div>
            <a
              href='/sign-in'
              className='rounded-md bg-[#4d6bfe] px-3.5 py-2 text-[12.5px] font-medium text-white transition-colors hover:bg-[#3f59d8]'
            >
              控制台
            </a>
          </div>
        </div>
      </header>

      <div className='mx-auto flex max-w-[1440px]'>
        <aside className='sticky top-16 hidden h-[calc(100vh-4rem)] w-[250px] shrink-0 overflow-y-auto border-r border-[#f0f1f3] px-4 py-6 md:block'>
          {filteredGroups.length === 0 && (
            <p className='px-3 py-6 text-[13px] text-[#9ca3af]'>没有匹配的章节</p>
          )}
          {filteredGroups.map((group) => (
            <div key={group.title} className='mb-6'>
              <div className='px-3 pt-1 pb-2 text-[11px] font-semibold tracking-[0.08em] text-[#9ca3af] uppercase'>
                {group.title}
              </div>
              <nav className='space-y-0.5'>
                {group.items.map((item) => (
                  <button
                    key={item.id}
                    type='button'
                    onClick={() => go(item.id)}
                    className={`block w-full rounded-md px-3 py-1.5 text-left text-[13px] transition-colors ${
                      activeId === item.id
                        ? 'bg-[#f2f5ff] font-medium text-[#3151d3]'
                        : 'text-[#4b5563] hover:bg-[#f7f8fa] hover:text-[#1f2328]'
                    }`}
                  >
                    {item.label}
                  </button>
                ))}
              </nav>
            </div>
          ))}
        </aside>

        <main className='min-w-0 flex-1 px-5 pt-2 pb-20 sm:px-8 lg:px-12'>
          <div className='mx-auto max-w-[820px]'>
            <div className='pt-8 pb-2'>
              <div className='mb-4 flex items-center justify-between gap-4'>
                <div className='flex items-center gap-2 text-[12px] text-[#9ca3af]'>
                  <span>开发者文档</span>
                  <span>/</span>
                  <span className='text-[#6b7280]'>API 参考</span>
                </div>
                <CopyButton text={docsMd} label='复制整页 MD' />
              </div>
              <h1 className='text-[34px] leading-tight font-bold tracking-tight text-[#1f2328]'>
                首次调用 API
              </h1>
              <p className='mt-5 max-w-[700px] text-[15px] leading-7 text-[#4b5563]'>
                小葱 API 提供与 OpenAI、Anthropic 兼容的 HTTP 接口，同时内置视频任务插件、数字人、
                AutoDL 算力机和智能网关扩展。你可以在不改业务代码的情况下，用现有 SDK 或兼容客户端直接接入。
              </p>
            </div>

            <Section id='first-call' title='快速开始' doc={docsMd}>
              <p>首次调用只需要准备三样东西：服务地址、API Key 和模型名。</p>
              <div className='my-5 overflow-x-auto'>
                <table className='w-full border-collapse text-[13px]'>
                  <tbody>
                    {[
                      ['Base URL（OpenAI 兼容）', `${origin}/v1`],
                      ['Base URL（Anthropic）', origin],
                      ['API Key', '控制台 → 令牌，创建 sk- 开头的密钥'],
                      ['Model', '以 GET /v1/models 返回为准'],
                    ].map(([k, v]) => (
                      <tr key={k} className='border-b border-[#f0f1f3]'>
                        <td className='w-[210px] px-3 py-2.5 align-top text-[#6b7280]'>{k}</td>
                        <td className='px-3 py-2.5 align-top'>
                          <code className='rounded bg-[#f6f8fa] px-1.5 py-0.5 font-mono text-[12.5px] text-[#1f2328]'>
                            {v}
                          </code>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <Note>
                OpenAI SDK 的 <code>base_url</code> 需要带 <code>/v1</code>；直接用 curl 时请求完整路径
                <code> /v1/chat/completions</code>。Anthropic SDK 的 base URL 填服务根地址。
              </Note>

              <h3 className='mt-7 mb-2 text-[18px] font-semibold text-[#1f2328]'>1. 创建 API Key</h3>
              <p>
                登录控制台，在「令牌」页新建令牌。令牌决定可用模型、分组和额度，建议按业务分别创建，不要写进前端代码。
              </p>

              <h3 className='mt-7 mb-2 text-[18px] font-semibold text-[#1f2328]'>2. 发起第一次请求</h3>
              <p>下面以对话补全为例。运行前先把环境变量设置为你的令牌。</p>
              <CodeTabs
                tabs={[
                  {
                    label: 'curl',
                    code: `curl ${origin}/v1/chat/completions \\
  -H "Content-Type: application/json" \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY" \\
  -d '{
    "model": "deepseek-chat",
    "messages": [
      {"role": "system", "content": "你是一个有用的助手。"},
      {"role": "user", "content": "你好，介绍一下你自己。"}
    ],
    "stream": false
  }'`,
                  },
                  {
                    label: 'python',
                    code: `# pip install openai
import os
from openai import OpenAI

client = OpenAI(
    api_key=os.environ["XIAOCONG_API_KEY"],
    base_url="${origin}/v1",
)

resp = client.chat.completions.create(
    model="deepseek-chat",
    messages=[
        {"role": "system", "content": "你是一个有用的助手。"},
        {"role": "user", "content": "你好，介绍一下你自己。"},
    ],
    stream=False,
)
print(resp.choices[0].message.content)`,
                  },
                  {
                    label: 'nodejs',
                    code: `// npm install openai
import OpenAI from "openai";

const client = new OpenAI({
  apiKey: process.env.XIAOCONG_API_KEY,
  baseURL: "${origin}/v1",
});

const resp = await client.chat.completions.create({
  model: "deepseek-chat",
  messages: [
    { role: "system", content: "你是一个有用的助手。" },
    { role: "user", content: "你好，介绍一下你自己。" },
  ],
});
console.log(resp.choices[0].message.content);`,
                  },
                ]}
              />

              <h3 className='mt-7 mb-2 text-[18px] font-semibold text-[#1f2328]'>3. 查看返回</h3>
              <CodeBlock
                code={`{
  "id": "chatcmpl-xxxx",
  "object": "chat.completion",
  "created": 1760000000,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "你好，我是小葱 API 接入的模型。"
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 24,
    "completion_tokens": 18,
    "total_tokens": 42
  }
}`}
              />
            </Section>

            <Section id='models' title='模型 & 价格' doc={docsMd}>
              <p>
                平台按令牌分组和模型配置路由上游渠道。每个令牌看到的模型可能不同，调用前先查模型列表。
              </p>
              <Endpoint method='GET' path='/v1/models' desc='列出当前令牌可用的模型' />
              <CodeBlock
                code={`curl ${origin}/v1/models \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY"`}
              />
              <p>返回示例：</p>
              <CodeBlock
                code={`{
  "object": "list",
  "data": [
    {"id": "deepseek-chat", "object": "model", "owned_by": "xiaocong"},
    {"id": "gpt-4o", "object": "model", "owned_by": "xiaocong"}
  ]
}`}
              />
              <p>
                文本模型按输入/输出 Token 计费，图片和视频任务按次或按任务计费。具体倍率、分组和余额在控制台「模型倍率」「令牌」「日志」中查看。
              </p>
            </Section>

            <Section id='chat' title='对话补全' doc={docsMd}>
              <p>OpenAI Chat Completions 兼容接口，支持流式输出、多轮对话、工具调用。</p>
              <Endpoint method='POST' path='/v1/chat/completions' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '模型 ID，取自 /v1/models。'],
                  ['messages', 'array', '是', '消息数组，role 支持 system / user / assistant / tool。'],
                  ['stream', 'boolean', '否', '是否使用 SSE 流式返回，默认 false。'],
                  ['temperature', 'number', '否', '采样温度，越高越随机。'],
                  ['max_tokens', 'integer', '否', '最大输出 Token 数。'],
                  ['tools', 'array', '否', '可用工具定义，配合 tool_choice 使用。'],
                ]}
              />
              <CodeBlock
                code={`curl ${origin}/v1/chat/completions \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "deepseek-chat",
    "messages": [
      {"role": "user", "content": "用一句话解释什么是 API。"}
    ],
    "stream": true
  }'`}
              />
              <p>
                流式返回为 <code>text/event-stream</code>，每条数据形如 <code>{'data: {"choices":[{"delta":{"content":"..."}}]}'}</code>，最后以 <code>data: [DONE]</code> 结束。
              </p>
            </Section>

            <Section id='completions' title='文本补全' doc={docsMd}>
              <p>传统文本补全接口，适合补全、续写和简单生成场景。</p>
              <Endpoint method='POST' path='/v1/completions' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '模型 ID。'],
                  ['prompt', 'string', '是', '待补全的文本。'],
                  ['max_tokens', 'integer', '否', '最大生成 Token 数。'],
                  ['stream', 'boolean', '否', '是否流式返回。'],
                ]}
              />
            </Section>

            <Section id='messages' title='Claude Messages' doc={docsMd}>
              <p>兼容 Anthropic Messages 协议，适合 Claude SDK 或 Claude 风格客户端。</p>
              <Endpoint method='POST' path='/v1/messages' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '模型 ID。'],
                  ['max_tokens', 'integer', '是', '最大输出 Token 数。'],
                  ['messages', 'array', '是', 'user / assistant 消息数组。'],
                  ['system', 'string', '否', '系统提示词。'],
                  ['stream', 'boolean', '否', '是否流式返回。'],
                ]}
              />
              <Note>
                使用 Anthropic SDK 时，把 base URL 指向本服务根地址，并设置 <code>x-api-key</code> 为你的 sk- 令牌。
              </Note>
            </Section>

            <Section id='responses' title='Responses' doc={docsMd}>
              <p>OpenAI Responses 协议，适合需要统一输入输出、工具调用和会话状态的应用。</p>
              <Endpoint method='POST' path='/v1/responses' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '模型 ID。'],
                  ['input', 'string | array', '是', '输入文本或消息数组。'],
                  ['stream', 'boolean', '否', '是否流式返回。'],
                ]}
              />
            </Section>

            <Section id='embeddings' title='嵌入' doc={docsMd}>
              <p>把文本转成向量，用于检索、聚类、语义相似度等场景。</p>
              <Endpoint method='POST' path='/v1/embeddings' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '嵌入模型 ID。'],
                  ['input', 'string | array', '是', '单条文本或文本数组。'],
                  ['encoding_format', 'string', '否', 'float 或 base64。'],
                ]}
              />
              <CodeBlock
                code={`curl ${origin}/v1/embeddings \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"text-embedding-3-small","input":["小葱 API","向量检索"]}'`}
              />
            </Section>

            <Section id='images' title='图片生成' doc={docsMd}>
              <p>支持图片生成和图片编辑。具体模型、尺寸和返回格式由上游渠道决定。</p>
              <Endpoint method='POST' path='/v1/images/generations' desc='文生图' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '图片模型 ID。'],
                  ['prompt', 'string', '是', '图片描述。'],
                  ['n', 'integer', '否', '生成数量。'],
                  ['size', 'string', '否', '如 1024x1024。'],
                  ['response_format', 'string', '否', 'url 或 b64_json。'],
                ]}
              />
              <Endpoint method='POST' path='/v1/images/edits' desc='图片编辑，multipart/form-data' />
              <p>
                编辑接口使用 <code>multipart/form-data</code> 上传 <code>image</code>、可选 <code>mask</code>，再传 <code>prompt</code> 和 <code>model</code>。
              </p>
            </Section>

            <Section id='audio' title='语音' doc={docsMd}>
              <p>提供语音合成、语音转写和语音翻译三类能力。</p>
              <Endpoint method='POST' path='/v1/audio/speech' desc='文本转语音' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '语音模型 ID。'],
                  ['input', 'string', '是', '要合成的文本。'],
                  ['voice', 'string', '否', '音色。'],
                  ['response_format', 'string', '否', 'mp3 / wav / opus 等。'],
                ]}
              />
              <Endpoint method='POST' path='/v1/audio/transcriptions' desc='语音转文字' />
              <Endpoint method='POST' path='/v1/audio/translations' desc='语音翻译成英文' />
              <Note>
                转写和翻译使用 <code>multipart/form-data</code>，文件字段名为 <code>file</code>，可附加 <code>model</code>、<code>language</code>、<code>prompt</code>。
              </Note>
            </Section>

            <Section id='video' title='视频与任务' doc={docsMd}>
              <p>
                Kling、Doubao、Sora、Hailuo、Suno、Veo、Jimeng 等异步能力统一走任务接口。提交后拿到任务 ID，再轮询查询结果。
              </p>
              <Endpoint method='POST' path='/v1/video/generations' desc='统一视频生成入口' />
              <ParamTable
                rows={[
                  ['model', 'string', '是', '任务插件对应的模型 ID。'],
                  ['prompt', 'string', '是', '视频描述或指令。'],
                  ['duration', 'integer', '否', '时长，单位秒。'],
                  ['size', 'string', '否', '分辨率或比例。'],
                  ['image', 'string', '否', '图生视频的参考图 URL。'],
                ]}
              />
              <Endpoint method='GET' path='/v1/video/generations/:task_id' desc='查询视频任务' />
              <Endpoint method='POST' path='/v1/tasks/:plugin_key' desc='直接向指定任务插件提交' />
              <Endpoint method='GET' path='/v1/tasks/:task_id' desc='查询任务详情' />
              <Endpoint method='GET' path='/v1/tasks/:task_id/artifacts' desc='列出任务产物' />
              <p>
                视频任务一般是异步的：提交返回 <code>task_id</code>，查询到 <code>status=succeeded</code> 后再下载产物。任务产物可能需要单独访问，按返回的 <code>artifacts</code> 地址取。
              </p>
              <CodeBlock
                code={`curl ${origin}/v1/video/generations \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "kling-v2",
    "prompt": "一只橘猫在窗台上打哈欠，晨光，电影感",
    "duration": 5
  }'`}
              />
            </Section>

            <Section id='digital-human' title='数字人' doc={docsMd}>
              <p>
                小葱自研数字人接口，直接驱动 AutoDL 应用实例里的 ComfyUI 工作流。默认内置三七口播工作流，支持图片和音频 URL 或 base64。
              </p>
              <Endpoint method='POST' path='/v1/xiaocong/digital-human/comfyui/local/run' desc='提交数字人任务，等待或异步返回' />
              <ParamTable
                rows={[
                  ['preset', 'string', '否', '工作流预设，默认 sanqi。'],
                  ['image_url', 'string', '是', '人物图片 URL 或 base64。'],
                  ['audio_url', 'string', '是', '口播音频 URL 或 base64。'],
                  ['prompt', 'string', '否', '动作/镜头提示词。'],
                  ['wait', 'boolean', '否', '是否同步等待结果，默认 true。'],
                  ['timeout_sec', 'integer', '否', '等待超时，默认 1800 秒。'],
                ]}
              />
              <CodeBlock
                code={`curl ${origin}/v1/xiaocong/digital-human/comfyui/local/run \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "preset": "sanqi",
    "image_url": "https://你的图.png",
    "audio_url": "https://你的音频.wav",
    "prompt": "一个中年男人对着镜头自然说话，口型清晰，固定机位",
    "wait": true,
    "timeout_sec": 1800
  }'`}
              />
              <p>返回示例：</p>
              <CodeBlock
                code={`{
  "success": true,
  "prompt_id": "xxxx",
  "status": "SUCCESS",
  "output": "https://.../view?...",
  "billing": { "local": true, "charged": false },
  "autodl": {
    "configured": true,
    "instance_id": "pro-794906b41b83",
    "status": "running",
    "action": "powered_on",
    "waited_sec": 74
  }
}`}
              />
              <Note>
                本地 ComfyUI 路由不扣平台额度，算力费用由 AutoDL 实例按小时计费。提交前会自动确保实例在线。
              </Note>
            </Section>

            <Section id='autodl' title='AutoDL 算力机' doc={docsMd}>
              <p>
                小葱 API 可以直接管理 AutoDL.Art 应用实例。数字人提交前会自动检查实例和 ComfyUI，如果关机就自动开机并等待就绪。
              </p>
              <h3 className='mt-6 mb-2 text-[18px] font-semibold text-[#1f2328]'>多卡调度</h3>
              <p>
                配置多个实例后，提交数字人任务时会按“ComfyUI 就绪优先、当前并发最低优先”自动选卡；一张卡在跑就换下一张，所有卡都满时请求排队等待，不会把任务堆到同一张卡上。
              </p>
              <CodeBlock
                code={`# options 表
xiaocong.autodl_art_instances = pro-aaaa,pro-bbbb,pro-cccc
xiaocong.local_comfy_urls = https://...a:8443,https://...b:8443,https://...c:8443
xiaocong.autodl_art_concurrency = 1`}
              />
              <p>
                实例和地址按顺序一一对应；也支持 <code>id|url;id|url</code> 的成对写法。<code>autodl_art_concurrency</code> 是每张卡的最大并发，默认 1。
              </p>
              <Endpoint method='GET' path='/v1/xiaocong/autodl/status' desc='查询所有实例、就绪数与当前并发' />
              <Endpoint method='POST' path='/v1/xiaocong/autodl/ensure' desc='确保实例在线，必要时自动开机' />
              <Endpoint method='POST' path='/api/xiaocong/autodl/power-on' desc='管理员手动开机' />
              <Endpoint method='POST' path='/api/xiaocong/autodl/power-off' desc='管理员手动关机' />
              <p>
                <code>/api/xiaocong/autodl/*</code> 需要管理员登录态，不能用普通 sk- 令牌调用。后台「算力机」页可以查看状态和手动开关机。
              </p>
              <CodeBlock
                code={`curl ${origin}/v1/xiaocong/autodl/ensure \\
  -X POST \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY"`}
              />
            </Section>

            <Section id='gateway' title='智能网关' doc={docsMd}>
              <p>
                智能网关把后台配置好的工作流统一成一个入口：下游传 <code>api_code</code> 和业务字段，网关负责字段映射、上游线路切换、同步或异步处理以及返回结构整理。
              </p>
              <Endpoint method='POST' path='/v1/xiaocong/gateway/task' desc='提交任务，立即返回网关任务 ID' />
              <Endpoint method='GET' path='/v1/xiaocong/gateway/task/:id' desc='查询任务状态和最终结果' />
              <ParamTable
                rows={[
                  ['api_code', 'string', '是', '后台配置的工作流编码。'],
                  ['xianlu', 'string', '否', '首选上游线路编码；不传时走工作流默认分组。'],
                  ['其他字段', '—', '按工作流', '字段名和结构按工作流输入字段填写；配置了默认值的字段，下游不传或为空时自动补默认值。'],
                ]}
              />
              <CodeBlock
                code={`curl -X POST ${origin}/v1/xiaocong/gateway/task \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "api_code": "image_generate",
    "xianlu": "line_a",
    "model": "gpt-image-2",
    "prompt": "设计一张竖版科技产品发布海报",
    "size": "1024x1536",
    "imgs": [{"image_url": "https://example.com/reference.png"}]
  }'`}
              />
              <p>提交成功立即返回网关任务 ID，后台继续提交上游：</p>
              <CodeBlock
                code={`{
  "code": 0,
  "msg": "ok",
  "data": {
    "task_id": "gw_xxxx",
    "status": "pending",
    "line_code": ""
  }
}`}
              />
              <p>提交后每 3～10 秒查询一次，直到 <code>status</code> 为 <code>success</code> 或 <code>failed</code>：</p>
              <CodeBlock
                code={`curl ${origin}/v1/xiaocong/gateway/task/gw_xxxx \\
  -H "Authorization: Bearer $XIAOCONG_API_KEY"`}
              />
              <CodeBlock
                code={`{
  "code": 0,
  "msg": "ok",
  "data": {
    "task_id": "gw_xxxx",
    "status": "success",
    "line_code": "line_a",
    "result": {
      "status": "success",
      "video_url": "https://.../result.png",
      "ys_data": { "status": "completed" }
    }
  }
}`}
              />
              <Note>
                响应模式在后台工作流里配置：<code>sync</code> 同步直出，一次请求直接等最终结果，等待上限由上游线路「超时时间（秒）」控制；<code>async</code> 异步轮询，按轮询间隔查询任务状态；<code>auto</code> 自动识别。轮询间隔不是请求超时。
              </Note>
              <p>
                任务状态：<code>pending</code> 待执行、<code>running</code> 执行中、<code>success</code> 成功、<code>failed</code> 失败。成功时看 <code>result</code>，失败时看 <code>error</code>。常见错误码：<code>40001</code> 参数错误，<code>40401</code> / <code>40402</code> 工作流不存在或已停用，<code>40403</code> 线路不存在，<code>40404</code> 任务不存在，<code>50201</code> 所有候选线路失败，<code>50401</code> 上游轮询超时。
              </p>
              <h3 className='text-[16px] font-semibold text-[#1f2329]'>自定义返回变量名</h3>
              <p>
                后台「上游返回抽取」里的 <code>code</code>、<code>id</code>、<code>status</code>、<code>video_url</code>、<code>ys_data</code> 支持按线路改成自定义变量名，例如把 <code>video_url</code> 改成 <code>image_url</code>、<code>id</code> 改成 <code>task_id</code>。返回模板里直接用自定义名引用，例如 <code>{'{{image_url}}'}</code>；原来的默认变量名仍然兼容。留空则恢复默认名，变量名不能重复。
              </p>
              <h3 className='text-[16px] font-semibold text-[#1f2329]'>
                数组与多上游结构自动适配
              </h3>
              <p>
                同一工作流/分组里的多条上游线路可能要求不同的请求结构：有的只要参考图片/音频/视频数组，有的把提示词和参考素材都放进 <code>content</code> 混合数组（如火山 Ark 视频接口的 <code>text</code> / <code>image_url</code> / <code>video_url</code> / <code>audio_url</code> 项），有的把图片、音频拆成不同字段。下游只需要按工作流约定传一套统一结构（如 <code>prompt</code> + <code>references</code> 多态数组，元素含 <code>type=image|audio|video</code>、<code>url</code>，可选 <code>name</code>/<code>role</code>），每条线路在后台各自配置请求映射即可自动适配，同组线路可以互相兜底。
              </p>
              <CodeBlock
                code={`{
  "references": {
    "$map": "{{references}}",
    "$as": { "type": "{{item.type}}", "url": "{{item.url}}", "name": "{{item.name}}" },
    "$default": ["https://example.com/default.png"]
  }
}`}
              />
              <p>后台可视化里不需要手写 JSON，每条线路独立配置、自动生效：</p>
              <ul>
                <li>
                  <strong>单源数组映射（<code>$map</code>）</strong>：选择一个下游数组，可填写「筛选字段 / 筛选值」只保留某类元素（如 <code>type=image</code>，多个值填 <code>["image","video"]</code>，对应 <code>$filter</code>），再选择「数组元素结构」预设（<code>image_url</code> / <code>type + url</code> / <code>references</code> 素材结构 / 按媒体类型分结构 / 纯 URL / 自定义模板）。「按媒体类型分结构」对应 <code>$switch</code>，会按 <code>{'{{item.type}}'}</code> 自动生成 <code>image_url</code> / <code>video_url</code> / <code>audio_url</code> 项。选择「references 素材结构」时还可以填写「type 字段值映射」：下游统一用 <code>image</code> / <code>video</code> / <code>audio</code>，每条线路可分别映射成上游要求的叫法（如 A 上游图片填 <code>img</code>、B 上游图片填 <code>images</code>，留空直接传原值），底层自动生成 <code>$switch</code>。
                </li>
                <li>
                  <strong>多段拼接（<code>$concat</code>）</strong>：把固定项（如 <code>{'{"type":"text","text":"{{prompt}}"}'}</code>）和多个筛选后的数组片段按顺序拼成一个混合数组；没有匹配项的数组片段自动跳过，不会留下空元素。
                </li>
                <li>
                  <strong>默认值（<code>$default</code>）</strong>：填 JSON 数组，下游未传、空白或传空数组时使用，并同样按元素结构转换；下游传了非空数组则以实际传入为准。如果下游传了数组但筛选后为空，不会回落默认值。配置默认值后 <code>$omitWhenEmpty</code> 不会触发省略；默认数组为空时不传该字段，也可以关闭该开关让上游收到空数组 <code>[]</code>。
                </li>
              </ul>
              <p>混合 <code>content</code> 数组示例（火山等上游）：</p>
              <CodeBlock
                code={`{
  "content": {
    "$concat": [
      { "type": "text", "text": "{{prompt}}" },
      {
        "$map": "{{references}}",
        "$filter": { "type": "image" },
        "$as": {
          "$switch": "{{item.type}}",
          "cases": {
            "image": { "type": "image_url", "image_url": { "url": "{{item.url}}" } },
            "video": { "type": "video_url", "video_url": { "url": "{{item.url}}" } },
            "audio": { "type": "audio_url", "audio_url": { "url": "{{item.url}}" } }
          }
        }
      }
    ]
  }
}`}
              />
              <h3>扣费规则</h3>
              <p>
                智能网关按次扣平台额度：后台工作流可设置「默认扣费额度（额度/次）」，每条线路分支还可以单独设置扣费额度覆盖（留空或 0 使用工作流默认，工作流默认也为 0 则表示该工作流不扣费）。
              </p>
              <ul>
                <li>提交任务时按本次候选线路里的最高价格预扣额度和令牌余额；余额不足会直接返回 <code>40201</code>（令牌或账户剩余额度不足），任务不会创建。</li>
                <li>任务成功时按实际成功线路的价格结算，多预扣的差额自动退回；用户与令牌的额度、用量和消费日志都会同步记录，任务详情里可查看「计费状态 / 预扣额度 / 实际扣费额度」。</li>
                <li>所有候选线路都失败时全额退回预扣额度，任务详情计费状态为「已退回」；后台手动重试失败任务会重新按当前价格预扣。</li>
                <li>工作流和线路的扣费额度都未配置（均为 0）时任务免费，不计费也不写消费日志；后台「试运行」不扣费。</li>
                <li>失败自动兜底：请求构造失败、上游提交报错或上游明确返回失败状态时自动切换下一条候选线路；一旦上游已受理并返回任务 ID，后续轮询超时或网络异常不会自动切换其他线路重提，避免重复创建任务和重复扣费，请先到上游核实任务状态。</li>
              </ul>
            </Section>

            <Section id='auth' title='认证与额度' doc={docsMd}>
              <p>
                所有 <code>/v1/*</code> 接口都使用 <code>Authorization: Bearer sk-...</code>。管理员接口使用后台登录态，不是 sk- 令牌。
              </p>
              <ParamTable
                rows={[
                  ['Authorization', 'header', '是', 'Bearer sk-你的令牌。'],
                  ['Content-Type', 'header', '是（JSON 接口）', 'application/json。'],
                  ['group', '令牌属性', '—', '决定可用模型和计费倍率。'],
                  ['quota', '令牌属性', '—', '剩余额度，控制台可查。'],
                ]}
              />
              <p>
                返回 401 表示令牌无效或缺失，403 表示分组/模型无权限，429 表示触发限流，500 表示上游或服务异常。日志页可以看每次请求的模型、Token 和扣费。
              </p>
            </Section>

            <Section id='sdk' title='SDK 与 Agent 工具' doc={docsMd}>
              <p>
                任何支持自定义 OpenAI Base URL 的 SDK 或工具都可以接入：把 Base URL 设为
                <code> {origin}/v1</code>，API Key 设为 sk- 令牌即可。
              </p>
              <p>
                Claude Code、Cursor、OpenCode、Cherry Studio 等工具，选择 OpenAI 兼容提供商，填入同样的地址和令牌。使用 Anthropic 协议的工具则把地址指向服务根地址。
              </p>
            </Section>

            <Section id='errors' title='错误码' doc={docsMd}>
              <p>接口使用标准 HTTP 状态码，返回体通常包含 <code>error.message</code>。</p>
              <ParamTable
                rows={[
                  ['400', '请求参数错误', '—', '检查 JSON、必填字段和模型名。'],
                  ['401', '未认证', '—', '检查 Authorization 和令牌是否有效。'],
                  ['403', '无权限', '—', '检查令牌分组、模型权限和额度。'],
                  ['404', '路径或模型不存在', '—', '确认路径和 /v1/models 返回。'],
                  ['429', '请求过多', '—', '降低并发或稍后重试。'],
                  ['500', '服务或上游异常', '—', '查看日志页和上游渠道状态。'],
                ]}
              />
            </Section>

            <div className='mt-14 flex flex-wrap items-center justify-between gap-4 border-t border-[#f0f1f3] pt-6 text-[12.5px] text-[#9ca3af]'>
              <span>小葱 API · 开发者文档</span>
              <div className='flex gap-4'>
                <a href='/autodl' className='text-[#4d6bfe] hover:underline'>
                  算力机
                </a>
                <a href='/interface-docs' className='text-[#4d6bfe] hover:underline'>
                  管理员接口说明
                </a>
                <a href='/' className='text-[#4d6bfe] hover:underline'>
                  返回首页
                </a>
              </div>
            </div>
          </div>
        </main>

        <aside className='sticky top-16 hidden h-[calc(100vh-4rem)] w-[190px] shrink-0 overflow-y-auto px-5 py-8 xl:block'>
          <div className='mb-3 text-[11px] font-semibold tracking-[0.08em] text-[#9ca3af] uppercase'>
            本页目录
          </div>
          <nav className='space-y-1'>
            {tocItems.map((item) => (
              <button
                key={item.id}
                type='button'
                onClick={() => go(item.id)}
                className={`block w-full text-left text-[12.5px] leading-6 transition-colors ${
                  activeId === item.id
                    ? 'font-medium text-[#3151d3]'
                    : 'text-[#6b7280] hover:text-[#1f2328]'
                }`}
              >
                {item.label}
              </button>
            ))}
          </nav>
        </aside>
      </div>
    </div>
  )
}
