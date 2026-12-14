import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { SettingsSection } from '../components/settings-section'

type StyleItem = {
  id: string
  name: string
  url: string
}

type StyleLibrary = {
  scenes: StyleItem[]
  outfits: StyleItem[]
}

const QUERY_KEY = ['xiaocong', 'style-library'] as const

const EMPTY_LIBRARY: StyleLibrary = { scenes: [], outfits: [] }

async function uploadImage(file: File): Promise<StyleItem> {
  const response = requireServerSuccess(
    (
      await api.post('/api/xiaocong/style-library/upload', file, {
        headers: {
          'content-type': file.type || 'image/jpeg',
          'X-File-Name': encodeURIComponent(file.name || 'style.jpg'),
        },
      })
    ).data
  ) as { data: { url: string; name: string } }
  const url = response.data.url
  let rawName = String(response.data.name || file.name || '')
  try {
    rawName = decodeURIComponent(rawName)
  } catch {
    /* 非法编码就保持原样 */
  }
  const pretty = rawName.replace(/\.[^.]+$/, '').trim() || '素材'
  const name = pretty.slice(0, 24)
    .replace(/\.[^.]+$/, '')
    .slice(0, 24)
  return { id: `lib-${Date.now()}-${Math.floor(Math.random() * 1000)}`, name, url }
}

function LibraryBlock(props: {
  title: string
  hint: string
  items: StyleItem[]
  onChange: (items: StyleItem[]) => void
  busy: boolean
}) {
  const { title, hint, items, onChange, busy } = props
  const inputRef = useRef<HTMLInputElement | null>(null)
  const [uploading, setUploading] = useState(false)

  const pick = async (files: FileList | null) => {
    if (!files || files.length === 0) return
    setUploading(true)
    const added: StyleItem[] = []
    try {
      for (const file of Array.from(files).slice(0, 10)) {
        if (!file.type.startsWith('image/')) {
          toast.error(`${file.name} 不是图片`)
          continue
        }
        added.push(await uploadImage(file))
      }
      if (added.length > 0) {
        onChange([...items, ...added])
        toast.success(`已添加 ${added.length} 张`)
      }
    } catch (error) {
      handleServerError(error, '图片上传失败')
    } finally {
      setUploading(false)
      if (inputRef.current) inputRef.current.value = ''
    }
  }

  return (
    <div className='space-y-3 rounded-lg border p-4'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div>
          <div className='text-sm font-medium'>
            {title}
            <span className='text-muted-foreground ml-2 text-xs'>
              共 {items.length} 张
            </span>
          </div>
          <div className='text-muted-foreground mt-1 text-xs'>{hint}</div>
        </div>
        <input
          ref={inputRef}
          type='file'
          accept='image/*'
          multiple
          className='hidden'
          onChange={(event) => void pick(event.target.files)}
        />
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={uploading || busy}
          onClick={() => inputRef.current?.click()}
        >
          {uploading ? '上传中…' : '添加图片'}
        </Button>
      </div>

      {items.length === 0 ? (
        <div className='text-muted-foreground rounded-md border border-dashed p-6 text-center text-xs'>
          还没有素材，点「添加图片」上传
        </div>
      ) : (
        <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3'>
          {items.map((item, index) => (
            <div
              key={item.id}
              className='group relative overflow-hidden rounded-lg border'
            >
              <img
                src={item.url}
                alt={item.name}
                className='bg-muted h-48 w-full object-contain'
                loading='lazy'
              />
              <button
                type='button'
                className='bg-background/90 absolute top-1 right-1 rounded px-1.5 text-xs opacity-0 transition group-hover:opacity-100'
                disabled={busy}
                onClick={() => onChange(items.filter((_, i) => i !== index))}
              >
                删除
              </button>
              <div className='p-1.5'>
                <Input
                  className='h-7 text-xs'
                  value={item.name}
                  placeholder='给这张图起个名字'
                  onChange={(event) => {
                    const next = [...items]
                    next[index] = { ...item, name: event.target.value }
                    onChange(next)
                  }}
                />
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

export function StyleLibrarySection() {
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: QUERY_KEY,
    queryFn: async () => {
      const response = requireServerSuccess(
        (await api.get('/api/xiaocong/style-library')).data
      ) as { data: StyleLibrary }
      return {
        scenes: response.data?.scenes ?? [],
        outfits: response.data?.outfits ?? [],
      } as StyleLibrary
    },
  })

  const [draft, setDraft] = useState<StyleLibrary | null>(null)
  const library = draft ?? query.data ?? EMPTY_LIBRARY
  const latestRef = useRef<StyleLibrary>(library)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    latestRef.current = library
  }, [library])

  const save = useMutation({
    mutationFn: async (payload: StyleLibrary) => {
      requireServerSuccess(
        (await api.put('/api/xiaocong/style-library', payload)).data
      )
    },
    onSuccess: (_, payload) => {
      setDraft(null)
      toast.success('公共造型素材库已保存')
      queryClient.setQueryData(QUERY_KEY, payload)
    },
    onError: (error) => {
      handleServerError(error, '保存公共造型素材库失败')
    },
  })

  // 连续上传多张时合并成一次保存，避免后一次覆盖前一次
  const commit = (next: StyleLibrary) => {
    setDraft(next)
    latestRef.current = next
    if (timerRef.current) clearTimeout(timerRef.current)
    timerRef.current = setTimeout(() => {
      save.mutate(latestRef.current)
    }, 600)
  }

  return (
    <SettingsSection title='公共造型素材库'>
      <p className='text-muted-foreground text-sm'>
        这里是全局公共库，所有企业都能在「形象换装」弹窗里直接选到这些场景和服装套装；
        企业自己上传的素材仍放在各自素材柜里，两边会一起显示。
      </p>

      {query.isError && (
        <div className='text-destructive flex items-center gap-3 text-sm'>
          <span>公共造型素材库加载失败</span>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={() => void query.refetch()}
          >
            重试
          </Button>
        </div>
      )}

      <LibraryBlock
        title='公共场景库'
        hint='背景、门店、办公室、户外等场景图，图片建议横版、有明显光影。'
        items={library.scenes}
        busy={save.isPending}
        onChange={(items) => commit({ ...library, scenes: items })}
      />

      <LibraryBlock
        title='公共服装套装库'
        hint='服装平铺图或挂拍图，衣服本体清晰；不要用穿着在别人身上的图。'
        items={library.outfits}
        busy={save.isPending}
        onChange={(items) => commit({ ...library, outfits: items })}
      />
    </SettingsSection>
  )
}
