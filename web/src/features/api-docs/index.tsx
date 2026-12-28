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
import { SectionPageLayout } from '@/components/layout'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'

const code = `curl -X POST http://127.0.0.1:3000/v1/xiaocong/digital-human/comfyui/local/run \\
  -H "Authorization: Bearer sk-你的令牌" \\
  -H "Content-Type: application/json" \\
  -d '{
    "preset": "sanqi",
    "image_url": "https://你的图.png",
    "audio_url": "https://你的音频.wav",
    "prompt": "一个中年男人对着镜头自然说话，口型清晰，固定机位",
    "wait": true,
    "timeout_sec": 1800
  }'`

const response = `{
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
}`

function CodeBlock({ text }: { text: string }) {
  return (
    <pre className='bg-muted/50 overflow-x-auto rounded-lg border p-3 text-xs leading-5'>
      <code>{text}</code>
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
  desc: string
}) {
  return (
    <div className='space-y-1 border-b py-3 last:border-0'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='bg-primary/10 text-primary rounded px-1.5 py-0.5 font-mono text-[11px]'>
          {method}
        </span>
        <code className='text-sm'>{path}</code>
      </div>
      <p className='text-muted-foreground text-sm'>{desc}</p>
    </div>
  )
}

export function ApiDocsPage() {
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>接口说明</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='grid gap-4 xl:grid-cols-2'>
          <Card>
            <CardHeader>
              <CardTitle>认证</CardTitle>
              <CardDescription>数字人接口使用普通 sk- 令牌</CardDescription>
            </CardHeader>
            <CardContent className='space-y-2 text-sm'>
              <p>
                请求头：
                <code className='bg-muted ml-1 rounded px-1.5 py-0.5 text-xs'>
                  Authorization: Bearer sk-xxx
                </code>
              </p>
              <p className='text-muted-foreground'>
                数字人走本地 5090，不扣额度；返回
                <code className='mx-1 text-xs'>billing.local=true</code>
                。后台开关机接口需要管理员登录态，不接受 sk- 令牌。
              </p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>数字人</CardTitle>
              <CardDescription>图片 + 音频驱动口型</CardDescription>
            </CardHeader>
            <CardContent>
              <Endpoint
                method='POST'
                path='/v1/xiaocong/digital-human/comfyui/local/run'
                desc='提交数字人任务，支持 sanqi 预设或自定义 API 工作流；自动确保 5090 在线。'
              />
              <Endpoint
                method='GET'
                path='/v1/xiaocong/digital-human/comfyui/local/result'
                desc='用 prompt_id 查询任务，参数 prompt_id。'
              />
              <Endpoint
                method='POST'
                path='/v1/xiaocong/digital-human/indextts'
                desc='IndexTTS2 声音克隆，生成配音音频。'
              />
              <Endpoint
                method='POST'
                path='/v1/xiaocong/digital-human/comfyui/run'
                desc='托管版 AutoDL.Art ComfyUI 工作流，按秒计费。'
              />
              <Endpoint
                method='GET'
                path='/v1/xiaocong/digital-human/comfyui/result'
                desc='托管版任务结果，参数 task_id。'
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>AutoDL 算力控制</CardTitle>
              <CardDescription>查询、自动开机、手动开关机</CardDescription>
            </CardHeader>
            <CardContent>
              <Endpoint
                method='GET'
                path='/v1/xiaocong/autodl/status'
                desc='查询实例状态和 ComfyUI 是否就绪，sk- 令牌。'
              />
              <Endpoint
                method='POST'
                path='/v1/xiaocong/autodl/ensure'
                desc='幂等确保在线；关机时自动开机，sk- 令牌。'
              />
              <Endpoint
                method='POST'
                path='/api/xiaocong/autodl/power-on'
                desc='手动开机，仅后台管理员。'
              />
              <Endpoint
                method='POST'
                path='/api/xiaocong/autodl/power-off'
                desc='手动关机，仅后台管理员。'
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>智能网关</CardTitle>
              <CardDescription>
                按后台配置的工作流统一提交任务、查询结果，sk- 令牌
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Endpoint
                method='POST'
                path='/v1/xiaocong/gateway/task'
                desc='提交任务：传 api_code、可选 xianlu 和业务字段，立即返回网关任务 ID。'
              />
              <Endpoint
                method='GET'
                path='/v1/xiaocong/gateway/task/:id'
                desc='查询任务状态（pending / running / success / failed）和 result。'
              />
              <p className='text-muted-foreground pt-2 text-xs leading-5'>
                字段映射、默认值、同步直出 / 异步轮询、多线路切换都在后台「智能网关」页配置；详细接入说明见开发者文档 /docs。
              </p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>平台通用接口</CardTitle>
              <CardDescription>
                OpenAI / Claude 兼容协议，走渠道和模型计费
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Endpoint
                method='GET'
                path='/v1/models'
                desc='列出当前令牌可用的模型。'
              />
              <Endpoint
                method='POST'
                path='/v1/chat/completions'
                desc='对话补全，兼容 OpenAI Chat Completions。'
              />
              <Endpoint
                method='POST'
                path='/v1/completions'
                desc='文本补全，兼容 OpenAI Completions。'
              />
              <Endpoint
                method='POST'
                path='/v1/messages'
                desc='Claude Messages 协议。'
              />
              <Endpoint
                method='POST'
                path='/v1/responses'
                desc='OpenAI Responses 协议。'
              />
              <Endpoint
                method='POST'
                path='/v1/embeddings'
                desc='文本向量化。'
              />
              <Endpoint
                method='POST'
                path='/v1/images/generations'
                desc='图片生成。'
              />
              <Endpoint
                method='POST'
                path='/v1/images/edits'
                desc='图片编辑。'
              />
              <Endpoint
                method='POST'
                path='/v1/audio/speech'
                desc='语音合成。'
              />
              <Endpoint
                method='POST'
                path='/v1/audio/transcriptions'
                desc='语音转写。'
              />
              <Endpoint
                method='POST'
                path='/v1/audio/translations'
                desc='语音翻译。'
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>视频与任务插件</CardTitle>
              <CardDescription>
                异步任务提交、查询和产物下载
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Endpoint
                method='POST'
                path='/v1/video/generations'
                desc='统一视频生成入口，按模型路由到对应任务插件。'
              />
              <Endpoint
                method='GET'
                path='/v1/video/generations/:task_id'
                desc='查询视频任务状态和结果。'
              />
              <Endpoint
                method='POST'
                path='/v1/tasks/:plugin_key'
                desc='直接向指定任务插件提交任务。'
              />
              <Endpoint
                method='GET'
                path='/v1/tasks/:task_id'
                desc='查询任务详情。'
              />
              <Endpoint
                method='GET'
                path='/v1/tasks/:task_id/artifacts'
                desc='列出任务产物。'
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>请求参数</CardTitle>
              <CardDescription>数字人本地接口</CardDescription>
            </CardHeader>
            <CardContent className='space-y-2 text-sm'>
              <p>
                <code className='text-xs'>preset</code>：默认
                <code className='mx-1 text-xs'>sanqi</code>
                ，也支持直接传
                <code className='mx-1 text-xs'>workflow</code>
                API JSON。
              </p>
              <p>
                <code className='text-xs'>image_url</code> /
                <code className='mx-1 text-xs'>image_base64</code>
                ：人像图，二选一。
              </p>
              <p>
                <code className='text-xs'>audio_url</code> /
                <code className='mx-1 text-xs'>audio_base64</code>
                ：配音音频，二选一。
              </p>
              <p>
                <code className='text-xs'>wait</code>：true 同步等结果，false
                只返回 prompt_id。
              </p>
              <p>
                <code className='text-xs'>timeout_sec</code>：同步等待上限，默认
                1800 秒。
              </p>
            </CardContent>
          </Card>
        </div>

        <div className='mt-4 grid gap-4 xl:grid-cols-2'>
          <Card>
            <CardHeader>
              <CardTitle>请求示例</CardTitle>
              <CardDescription>30 秒口播，同步等结果</CardDescription>
            </CardHeader>
            <CardContent>
              <CodeBlock text={code} />
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>返回示例</CardTitle>
              <CardDescription>成功后会带成品地址和开机信息</CardDescription>
            </CardHeader>
            <CardContent>
              <CodeBlock text={response} />
            </CardContent>
          </Card>
        </div>

        <p className='text-muted-foreground mt-4 text-sm'>
          完整说明见项目根目录
          <code className='mx-1 text-xs'>小葱API-配音与ComfyUI接口.md</code>
          第 4 节。
        </p>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
