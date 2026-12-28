import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { SettingsSection } from '../components/settings-section'
import { ServiceSwitchesPanel } from './service-switches-section'

type CoverStyleMeta = {
  badge?: string
  layout?: string
  titleColor?: string
  accentColor?: string
  strokeColor?: string
  bgGradient?: string[]
  badgeBg?: string
  badgeColor?: string
  subtitleColor?: string
  kind?: string
  promptHint?: string
}

type CoverStyleItem = {
  id: string
  name: string
  note?: string
  tags?: string[]
  url?: string
  referenceImageUrl?: string
  sortWeight?: number
  disabled?: boolean
  cover?: CoverStyleMeta
}

type PublicAssetCategory =
  | 'music'
  | 'sfx'
  | 'emotions'
  | 'voices'
  | 'stickers'
  | 'broll'
  | 'fonts'
  | 'intro_outro'
  | 'restyle_bg'
  | 'restyle_outfit'
  | 'covers'

type PublicAssetItem = {
  id: string
  category: PublicAssetCategory
  name: string
  url: string
  ext?: string
  tags?: string[]
  note?: string
  disabled?: boolean
  /** 单项内容版本：同名覆盖/改链接后由后端刷新，客户端据此重新下载 */
  contentVersion?: string
  updatedAt?: number
}

type StudioConfig = {
  version: string
  revision?: number
  schemaVersion?: number
  updatedAt: number
  editTemplates: Record<string, unknown>[]
  disabledTemplateIds: string[]
  coverStyles: CoverStyleItem[]
  disabledCoverStyleIds: string[]
  publicAssets: {
    disabledIds: string[]
    items: PublicAssetItem[]
    manifestComplete?: boolean
    manifestState?: string
    manifestScope?: string
    manifestTotal?: number
    manifestRevision?: string
    clearedAt?: number
  }
  aiNodeModels: {
    routing: Record<string, string>
    lockUserOverride: boolean
  }
  stockMediaKeys: {
    pexelsApiKey: string
    pixabayApiKey: string
    lockUserOverride: boolean
  }
}

const QUERY_KEY = ['xiaocong', 'studio-config'] as const

const EMPTY_CONFIG: StudioConfig = {
  version: '1',
  revision: 0,
  schemaVersion: 2,
  updatedAt: 0,
  editTemplates: [],
  disabledTemplateIds: [],
  coverStyles: [],
  disabledCoverStyleIds: [],
  publicAssets: {
    disabledIds: [],
    items: [],
    manifestComplete: false,
    manifestState: 'unconfigured',
    manifestScope: 'full',
    manifestRevision: '',
  },
  aiNodeModels: { routing: {}, lockUserOverride: false },
  stockMediaKeys: { pexelsApiKey: '', pixabayApiKey: '', lockUserOverride: false },
}

function normalizeIncomingStudioConfig(raw: Record<string, any> | null | undefined): StudioConfig {
  const d = (raw || {}) as Record<string, any>
  return {
    ...EMPTY_CONFIG,
    ...d,
    revision: typeof d.revision === 'number' ? d.revision : 0,
    schemaVersion: typeof d.schemaVersion === 'number' ? d.schemaVersion : 2,
    editTemplates: Array.isArray(d.editTemplates) ? d.editTemplates : [],
    disabledTemplateIds: Array.isArray(d.disabledTemplateIds) ? d.disabledTemplateIds : [],
    coverStyles: Array.isArray(d.coverStyles) ? d.coverStyles : [],
    disabledCoverStyleIds: Array.isArray(d.disabledCoverStyleIds) ? d.disabledCoverStyleIds : [],
    publicAssets: {
      disabledIds: Array.isArray(d.publicAssets?.disabledIds) ? d.publicAssets.disabledIds : [],
      items: Array.isArray(d.publicAssets?.items) ? d.publicAssets.items : [],
      manifestComplete: Boolean(d.publicAssets?.manifestComplete),
      manifestState: typeof d.publicAssets?.manifestState === 'string' ? d.publicAssets.manifestState : '',
      manifestScope: typeof d.publicAssets?.manifestScope === 'string' ? d.publicAssets.manifestScope : '',
      manifestTotal: typeof d.publicAssets?.manifestTotal === 'number' ? d.publicAssets.manifestTotal : undefined,
      manifestRevision: typeof d.publicAssets?.manifestRevision === 'string' ? d.publicAssets.manifestRevision : '',
      clearedAt: typeof d.publicAssets?.clearedAt === 'number' ? d.publicAssets.clearedAt : undefined,
    },
    aiNodeModels: {
      routing: d.aiNodeModels?.routing && typeof d.aiNodeModels.routing === 'object' ? d.aiNodeModels.routing : {},
      lockUserOverride: Boolean(d.aiNodeModels?.lockUserOverride),
    },
    stockMediaKeys: {
      pexelsApiKey: d.stockMediaKeys?.pexelsApiKey || '',
      pixabayApiKey: d.stockMediaKeys?.pixabayApiKey || '',
      lockUserOverride: Boolean(d.stockMediaKeys?.lockUserOverride),
    },
  } as StudioConfig
}

const AI_NODES: Array<{ key: string; label: string; desc: string; placeholder: string }> = [
  { key: 'topic', label: '选题与热词衍生', desc: 'Step 4 搜索关键词扩展、候选选题生成', placeholder: 'DeepSeek-V4.1-Flash-1017' },
  { key: 'copy', label: '口播与多平台文案', desc: 'Step 4 爆款仿写、5 种原文案、抖音/小红书/视频号正文', placeholder: 'DeepSeek-V4.1-Flash-1017' },
  { key: 'legal', label: '广告法合规审核', desc: 'Step 4 AI 语义合规检查与违禁词替换建议', placeholder: 'DeepSeek-V4.1-Flash-1017' },
  { key: 'planDirector', label: '方案策划与改稿导演', desc: 'Step 3/6 母版路由选择与用户打回改稿方案', placeholder: 'DeepSeek-V4.1-Flash-1017' },
  { key: 'editDirector', label: '剪辑分镜与素材导演', desc: 'Step 7 AI 导演编排镜头版式、贴纸、空镜与在线素材检索词', placeholder: 'DeepSeek-V4.1-Flash-1017' },
  { key: 'visionTagger', label: '公司图片视觉打标', desc: 'Step 7 识别公司实拍图内容（需多模态视觉模型）', placeholder: 'gpt-4o-mini' },
  { key: 'coverTitle', label: '标题与多平台发布文案', desc: 'Step 8 生成抖音/小红书/视频号标题、正文与话题标签', placeholder: 'DeepSeek-V4.1-Flash-1017' },
  { key: 'coverImage', label: '封面图片生成模型', desc: 'Step 8 AI 生成封面图与作品库重画封面（生图模型）', placeholder: 'grok-imagine-image-lite' },
]

const ASSET_CATEGORIES: Array<{ id: PublicAssetCategory; label: string; accept: string }> = [
  { id: 'music', label: '公共音乐', accept: 'audio/*,.mp3,.wav,.m4a,.aac,.flac,.ogg' },
  { id: 'sfx', label: '公共音效', accept: 'audio/*,.wav,.mp3,.m4a' },
  { id: 'emotions', label: '情感参考', accept: 'audio/*,.mp3,.wav,.m4a,.aac,.flac,.ogg' },
  { id: 'voices', label: '公共音色', accept: 'audio/*,.mp3,.wav,.m4a,.aac,.flac,.ogg' },
  { id: 'stickers', label: '公共贴纸', accept: 'image/*,.png,.webp,.gif,.svg' },
  { id: 'broll', label: '公共空镜', accept: 'video/*,.mp4,.mov,.webm' },
  { id: 'fonts', label: '公共字体', accept: '.ttf,.otf,.woff2,.woff' },
  { id: 'intro_outro', label: '片头片尾', accept: 'video/*,image/*,.mp4,.mov,.png,.jpg' },
  { id: 'restyle_bg', label: '换景参考图', accept: 'image/*,.png,.jpg,.jpeg,.webp' },
  { id: 'restyle_outfit', label: '换装参考图', accept: 'image/*,.png,.jpg,.jpeg,.webp' },
]

const PUBLIC_ASSET_VALID_CATEGORIES = new Set<string>([
  ...ASSET_CATEGORIES.map((c) => c.id),
  'covers',
])

/** 与后端 validateStudioPublicAssetItems 保持一致：保存前先拦住残缺/重复条目，避免整批被拒 */
function validatePublicAssetsForSave(items: PublicAssetItem[]): string {
  const seenIds = new Set<string>()
  const seenNames = new Set<string>()
  for (let i = 0; i < items.length; i += 1) {
    const item = items[i]
    const row = i + 1
    const id = String(item?.id || '').trim()
    if (!id) return `第 ${row} 条公共素材缺少 id，请补全后再保存`
    if (seenIds.has(id)) return `第 ${row} 条公共素材 id 重复：${id}`
    seenIds.add(id)
    const category = String(item?.category || '').trim()
    if (!category || !PUBLIC_ASSET_VALID_CATEGORIES.has(category)) {
      return `第 ${row} 条公共素材分类无效：${category || '(空)'}`
    }
    const name = String(item?.name || '').trim()
    if (!name) return `第 ${row} 条公共素材缺少显示名称`
    const nameKey = `${category}\u0000${name}`
    if (seenNames.has(nameKey)) return `第 ${row} 条公共素材与前面条目重复（${category} / ${name}）`
    seenNames.add(nameKey)
    const url = String(item?.url || '').trim()
    if (!url) return `第 ${row} 条公共素材缺少公网下载直链（${name}）`
    if (/\s/.test(url)) return `第 ${row} 条公共素材直链包含空白字符（${name}）`
    try {
      const parsed = new URL(url)
      if ((parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || !parsed.host) {
        return `第 ${row} 条公共素材直链必须是 http(s) 地址（${name}）`
      }
    } catch {
      return `第 ${row} 条公共素材直链不是有效 URL（${name}）`
    }
  }
  return ''
}

const COVER_LAYOUTS = [
  { id: 'bottom_bold', label: '底部大号白字' },
  { id: 'side_vertical', label: '左侧竖排大字报' },
  { id: 'top_yellow', label: '顶部亮黄主标' },
  { id: 'center_banner', label: '居中高亮横幅' },
  { id: 'magazine_red', label: '杂志红字排版' },
  { id: 'clean_card', label: '极简通透卡片' },
  { id: 'news_alert', label: '热点快讯红标' },
]

const ENGINE_THEMES = [
  {
    id: 'collage_vlog',
    label: '多镜拼贴 / 画中画',
    desc: '多镜头切分 + 画中画排版，适合 Vlog 混剪',
  },
  {
    id: 'trendy_red',
    label: '高级红 / 花字口播',
    desc: '红白高对比大字花字，强节奏口播',
  },
  {
    id: 'trendy_bilingual_red',
    label: '高级红双语',
    desc: '中文大字 + 英文小字错落，双语字幕风',
  },
  {
    id: 'trendy_gold',
    label: '黑金杂志',
    desc: '深底烫金标题，杂志质感',
  },
  {
    id: 'trendy_cyan',
    label: '极简白青',
    desc: '白底青字极简版式，克制干净',
  },
  {
    id: 'serif_behind',
    label: '思源宋 · 字在人后',
    desc: '思源宋大字压在人像身后，两侧露字',
  },
]

// 与客户端 digital-human-studio/src/edit-plugins/edit-template-seeds.ts 的内置 16 套保持一致
const BUILTIN_EDIT_TEMPLATES: Array<{ id: string; name: string; engine: string }> = [
  { id: 'collage_vlog', name: '裂纸拼贴 · 大V混剪', engine: 'collage_vlog' },
  { id: 'chijin_red', name: '赤金品牌志', engine: 'trendy_red' },
  { id: 'jiaopian_cyan', name: '胶片记忆馆', engine: 'trendy_cyan' },
  { id: 'liezhi_red', name: '裂纸拼贴志', engine: 'trendy_red' },
  { id: 'mojin_gold', name: '墨金数据志', engine: 'trendy_gold' },
  { id: 'shishi_red', name: '时事长镜头', engine: 'trendy_red' },
  { id: 'xinghuan_cyan', name: '星环絮语', engine: 'trendy_cyan' },
  { id: 'shanhe_gold', name: '山河手账', engine: 'trendy_gold' },
  { id: 'juhao_red', name: '巨号清单志', engine: 'trendy_red' },
  { id: 'wucheng_cyan', name: '雾城映像', engine: 'trendy_cyan' },
  { id: 'liubai_gold', name: '留白序章', engine: 'trendy_gold' },
  { id: 'jiujian_cyan', name: '旧笺温言', engine: 'trendy_cyan' },
  { id: 'koubo_serif_behind', name: '字在人后 · 思源宋大字', engine: 'serif_behind' },
  { id: 'trendy_bilingual_red', name: '网感口播 · 高级红双语', engine: 'trendy_bilingual_red' },
  { id: 'pip_six_layouts', name: '人物画中画 · 六镜排版', engine: 'collage_vlog' },
  { id: 'kinetic_subtitle_pro', name: '高级感花字 · 节奏口播', engine: 'trendy_red' },
]

async function uploadStudioAsset(file: File, category: string): Promise<{ url: string; name: string }> {
  const response = requireServerSuccess(
    (
      await api.post(`/api/xiaocong/studio-config/upload?category=${encodeURIComponent(category)}`, file, {
        headers: {
          'content-type': file.type || 'application/octet-stream',
          'X-File-Name': encodeURIComponent(file.name || 'asset'),
        },
      })
    ).data
  ) as { data: { url: string; name: string } }
  let rawName = String(response.data.name || file.name || '')
  try {
    rawName = decodeURIComponent(rawName)
  } catch {
    /* ignore */
  }
  return {
    url: response.data.url,
    name: rawName.replace(/\.[^.]+$/, '').trim().slice(0, 32) || '云端素材',
  }
}

function splitCommaIds(raw: string): string[] {
  return raw
    .split(/[,，\n]+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

export function StudioConfigSection() {
  const queryClient = useQueryClient()
  const [activeTab, setActiveTab] = useState<'models' | 'covers' | 'assets' | 'templates' | 'service-switches'>('models')
  const [assetCategory, setAssetCategory] = useState<PublicAssetCategory>('music')
  const [uploading, setUploading] = useState(false)
  const [editingTplIdx, setEditingTplIdx] = useState<number | null>(null)
  const [editingTplJson, setEditingTplJson] = useState('')
  const coverInputRef = useRef<HTMLInputElement | null>(null)
  const assetInputRef = useRef<HTMLInputElement | null>(null)
  const coverSlotInputRef = useRef<HTMLInputElement | null>(null)
  const templateCoverInputRef = useRef<HTMLInputElement | null>(null)
  const templateVideoInputRef = useRef<HTMLInputElement | null>(null)
  const templateCardRefs = useRef<Record<string, HTMLDivElement | null>>({})
  const [coverSlotTarget, setCoverSlotTarget] = useState('')
  const [coverSlotUploadingId, setCoverSlotUploadingId] = useState('')
  const [templatePreviewTarget, setTemplatePreviewTarget] = useState<{ idx: number; kind: 'cover' | 'video' } | null>(null)
  const [templatePreviewUploading, setTemplatePreviewUploading] = useState('')

  const query = useQuery({
    queryKey: QUERY_KEY,
    queryFn: async () => {
      const response = requireServerSuccess(
        (await api.get('/api/xiaocong/studio-config')).data
      ) as { data: StudioConfig }
      return normalizeIncomingStudioConfig(response.data)
    },
  })

  const [draft, setDraft] = useState<StudioConfig | null>(null)
  const [saveConflict, setSaveConflict] = useState<string | null>(null)
  const cfg = draft ?? query.data ?? EMPTY_CONFIG
  const dirty = draft !== null

  const updateCfg = (updater: (prev: StudioConfig) => StudioConfig) => {
    setDraft((prev) => updater(prev ?? query.data ?? EMPTY_CONFIG))
  }

  const save = useMutation({
    mutationFn: async ({ payload, clearPublicAssets }: { payload: StudioConfig; clearPublicAssets: boolean }) => {
      // 条件写基线：以最近一次从服务器读到的 version / revision 为准，防止覆盖其他管理员的并发修改
      const base = query.data ?? EMPTY_CONFIG
      const requestBody = {
        ...payload,
        expectedVersion: base.version || '',
        expectedRevision: typeof base.revision === 'number' ? base.revision : 0,
        ...(clearPublicAssets ? { clearPublicAssets: true, confirmClearPublicAssets: true } : {}),
      }
      const res = requireServerSuccess(
        (await api.put('/api/xiaocong/studio-config', requestBody)).data
      ) as { data: StudioConfig }
      return normalizeIncomingStudioConfig(res.data)
    },
    onSuccess: (saved) => {
      setDraft(null)
      setSaveConflict(null)
      queryClient.setQueryData(QUERY_KEY, saved)
      toast.success(`已保存并发布（版本 ${saved.version}），客户端重启或刷新即刻生效`)
    },
    onError: (error: any) => {
      const status = Number(error?.response?.status || 0)
      if (status === 409 || status === 412) {
        const serverMsg = String(error?.response?.data?.message || error?.response?.data?.error || '').trim()
        setSaveConflict(serverMsg || '后台配置已被其他人更新')
        toast.error('保存冲突：后台配置已被其他人修改，请点击「刷新最新配置」合并后再保存')
        return
      }
      handleServerError(error, '保存客户端工作台总控配置失败')
    },
  })

  const handleSave = () => {
    const items = Array.isArray(cfg.publicAssets?.items) ? cfg.publicAssets.items : []
    const invalidReason = validatePublicAssetsForSave(items)
    if (invalidReason) {
      toast.error(invalidReason)
      return
    }
    const base = query.data ?? EMPTY_CONFIG
    const baseHasPublishedList =
      (base.publicAssets?.items?.length || 0) > 0 || base.publicAssets?.manifestState === 'active'
    const needsClearConfirm = items.length === 0 && baseHasPublishedList
    if (needsClearConfirm) {
      const publishedCount = base.publicAssets?.items?.length || 0
      const ok = window.confirm(
        `确认清空公共素材库？\n\n当前云端已发布清单有 ${publishedCount} 条素材（状态：${base.publicAssets?.manifestState || '-'}）。` +
          '保存后清单会变为 cleared，客户端下次同步会按“明确清空”处理；被旧作品引用的本地原文件仍会保留。'
      )
      if (!ok) return
    }
    save.mutate({ payload: cfg, clearPublicAssets: needsClearConfirm })
  }

  const refreshLatestConfig = async () => {
    setDraft(null)
    setSaveConflict(null)
    await query.refetch()
    toast.success('已刷新为最新配置，请基于最新版本重新修改')
  }

  const uploadCoverForSlot = async (targetId: string, file: File | null | undefined) => {
    if (!targetId || !file) return
    if (!file.type.startsWith('image/')) {
      toast.error(`${file.name} 不是图片`)
      return
    }
    setCoverSlotUploadingId(targetId)
    try {
      const up = await uploadStudioAsset(file, 'covers')
      updateCfg((prev) => ({
        ...prev,
        coverStyles: prev.coverStyles.map((x) =>
          x.id === targetId
            ? {
                ...x,
                url: up.url,
                referenceImageUrl: up.url,
                name: x.name && x.name !== '新封面参考风格' ? x.name : up.name,
              }
            : x
        ),
      }))
      toast.success('参考图已上传，记得点右上角「保存并发布」')
    } catch (error) {
      handleServerError(error, '参考图上传失败')
    } finally {
      setCoverSlotUploadingId('')
      if (coverSlotInputRef.current) coverSlotInputRef.current.value = ''
    }
  }

  const pickCoverSlotFile = (targetId: string) => {
    setCoverSlotTarget(targetId)
    window.setTimeout(() => coverSlotInputRef.current?.click(), 0)
  }

  const pickTemplatePreview = (idx: number, kind: 'cover' | 'video') => {
    setTemplatePreviewTarget({ idx, kind })
    window.setTimeout(() => {
      if (kind === 'cover') templateCoverInputRef.current?.click()
      else templateVideoInputRef.current?.click()
    }, 0)
  }

  const uploadTemplatePreview = async (file: File | null | undefined) => {
    const target = templatePreviewTarget
    if (!target || !file) return
    const isCover = target.kind === 'cover'
    if (isCover && !file.type.startsWith('image/')) {
      toast.error(`${file.name} 不是图片`)
      return
    }
    if (!isCover && !file.type.startsWith('video/')) {
      toast.error(`${file.name} 不是视频`)
      return
    }
    const key = `${target.idx}-${target.kind}`
    setTemplatePreviewUploading(key)
    try {
      const up = await uploadStudioAsset(file, isCover ? 'template-covers' : 'template-videos')
      updateCfg((prev) => {
        const next = [...prev.editTemplates]
        const tpl = { ...(next[target.idx] as Record<string, unknown>) }
        const preview = { ...((tpl.preview as Record<string, unknown> | undefined) ?? {}) }
        preview[isCover ? 'coverImageUrl' : 'previewVideoUrl'] = up.url
        tpl.preview = preview
        next[target.idx] = tpl
        return { ...prev, editTemplates: next }
      })
      toast.success(isCover ? '模板预览封面已设置，记得保存并发布' : '模板预览视频已设置，记得保存并发布')
    } catch (error) {
      handleServerError(error, isCover ? '模板预览封面上传失败' : '模板预览视频上传失败')
    } finally {
      setTemplatePreviewUploading('')
      if (isCover) {
        if (templateCoverInputRef.current) templateCoverInputRef.current.value = ''
      } else if (templateVideoInputRef.current) {
        templateVideoInputRef.current.value = ''
      }
    }
  }

  const handleUploadCovers = async (files: FileList | null) => {
    if (!files || files.length === 0) return
    setUploading(true)
    try {
      const added: CoverStyleItem[] = []
      for (const file of [...files].slice(0, 12)) {
        if (!file.type.startsWith('image/')) {
          toast.error(`${file.name} 不是图片`)
          continue
        }
        const up = await uploadStudioAsset(file, 'covers')
        added.push({
          id: `remote:cover-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
          name: up.name,
          note: '云端参考图封面风格',
          tags: ['云端风格'],
          url: up.url,
          referenceImageUrl: up.url,
          sortWeight: 180,
          cover: {
            badge: '精选风格',
            layout: 'bottom_bold',
            titleColor: '#FFFFFF',
            accentColor: '#FACC15',
            strokeColor: '#18181B',
            bgGradient: ['#334155', '#0F172A'],
            badgeBg: '#FACC15',
            badgeColor: '#18181B',
            subtitleColor: '#FDE68A',
            kind: 'image',
          },
        })
      }
      if (added.length > 0) {
        updateCfg((prev) => ({ ...prev, coverStyles: [...added, ...prev.coverStyles] }))
        toast.success(`已上传 ${added.length} 张封面参考图，记得点右上角「保存并发布」`)
      }
    } catch (error) {
      handleServerError(error, '封面参考图上传失败')
    } finally {
      setUploading(false)
      if (coverInputRef.current) coverInputRef.current.value = ''
    }
  }

  const handleUploadPublicAssets = async (files: FileList | null) => {
    if (!files || files.length === 0) return
    setUploading(true)
    try {
      const added: PublicAssetItem[] = []
      for (const file of [...files].slice(0, 15)) {
        const up = await uploadStudioAsset(file, assetCategory)
        const extMatch = file.name.match(/(\.[a-zA-Z0-9]+)$/)
        added.push({
          id: `${assetCategory}_${Date.now()}_${Math.floor(Math.random() * 1000)}`,
          category: assetCategory,
          name: up.name,
          url: up.url,
          ext: extMatch ? extMatch[1].toLowerCase() : undefined,
          tags: ['云端素材'],
          note: '',
        })
      }
      if (added.length > 0) {
        updateCfg((prev) => ({
          ...prev,
          publicAssets: {
            ...prev.publicAssets,
            items: [...added, ...prev.publicAssets.items],
          },
        }))
        toast.success(`已上传 ${added.length} 个素材，记得点右上角「保存并发布」`)
      }
    } catch (error) {
      handleServerError(error, '素材上传失败')
    } finally {
      setUploading(false)
      if (assetInputRef.current) assetInputRef.current.value = ''
    }
  }

  const buildDefaultTemplate = (overrides: Record<string, unknown>) => ({
    id: `remote_tpl_${Date.now().toString(36)}`,
    displayNo: String(17 + cfg.editTemplates.length),
    name: '新云端剪辑模板',
    tier: '精致',
    category: 'vlog_collage',
    version: 1,
    tags: ['云端模板'],
    preview: {
      posterBig: '新模板',
      posterSub: '后台热更新模板',
      bgGradient: 'linear-gradient(155deg, #102436 0%, #1d4e6e 48%, #0d131a 100%)',
      accentColor: '#38bdf8',
      badge: '云端热更',
    },
    render: { engineTheme: 'collage_vlog' },
    audio: { bgmDefault: true, removeSilenceDefault: true, bgmVolume: 0.14 },
    director: {
      supportedLayouts: [
        'pip_circle_top',
        'pip_dual_circle',
        'pip_square_bottom',
        'pip_split_top_person',
        'pip_frosted_corner',
        'pip_split_top_content',
        'studio_clean',
      ],
    },
    ...overrides,
  })

  const addNewEditTemplate = () => {
    const tpl = buildDefaultTemplate({})
    updateCfg((prev) => ({ ...prev, editTemplates: [tpl, ...prev.editTemplates] }))
  }

  // 一键把某套内置模板放进列表覆盖（version 2 > 内置 1，保存后客户端即生效）
  const addOverrideTemplate = (builtinId: string) => {
    const builtin = BUILTIN_EDIT_TEMPLATES.find((t) => t.id === builtinId)
    if (!builtin) return
    if (cfg.editTemplates.some((t) => String(t.id) === builtin.id)) {
      toast.info(`「${builtin.name}」已经在列表里，直接改那一条就行`)
      return
    }
    const tpl = buildDefaultTemplate({
      id: builtin.id,
      slug: builtin.id,
      name: builtin.name,
      version: 2,
      tags: ['覆盖内置'],
      render: { engineTheme: builtin.engine },
      preview: {
        posterBig: builtin.name,
        posterSub: '覆盖内置模板',
        bgGradient: 'linear-gradient(155deg, #102436 0%, #1d4e6e 48%, #0d131a 100%)',
        accentColor: '#38bdf8',
        badge: '覆盖内置',
      },
    })
    updateCfg((prev) => ({ ...prev, editTemplates: [tpl, ...prev.editTemplates] }))
    toast.success(`已加入「${builtin.name}」覆盖项（版本 2），保存并发布后生效`)
  }

  const currentCatMeta = ASSET_CATEGORIES.find((c) => c.id === assetCategory) || ASSET_CATEGORIES[0]
  const filteredAssets = cfg.publicAssets.items
    .map((item, globalIndex) => ({ item, globalIndex }))
    .filter((x) => x.item.category === assetCategory)

  return (
    <SettingsSection title='客户端工作台总控（热更新）' className='mx-auto w-full max-w-[1180px]'>
      {activeTab !== 'service-switches' && (
      <div className='flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3'>
        <div className='space-y-0.5'>
          <div className='text-sm font-medium'>
            统一远程控制 Xiaocongseek 桌面客户端
            <span className='text-muted-foreground ml-2 text-xs'>
              当前版本：{cfg.version || '未发布'}
              {cfg.updatedAt ? ` · 更新于 ${new Date(cfg.updatedAt).toLocaleString()}` : ''}
            </span>
          </div>
          <div className='text-muted-foreground text-xs'>
            修改剪辑模板、封面参考图、公共素材库（增删）、AI 节点模型分配、免费图库 Key 后直接点保存，所有客户端重启或刷新即自动生效，无需发新版软件。
          </div>
        </div>
        <div className='flex items-center gap-2'>
          {dirty && (
            <Button type='button' size='sm' variant='outline' disabled={save.isPending} onClick={() => setDraft(null)}>
              放弃修改
            </Button>
          )}
          <Button
            type='button'
            size='sm'
            disabled={save.isPending || query.isLoading}
            onClick={() => handleSave()}
          >
            {save.isPending && '发布中…'}
            {!save.isPending && (dirty ? '保存并发布 *' : '保存并发布')}
          </Button>
        </div>
      </div>
      )}
      {activeTab !== 'service-switches' && saveConflict && (
        <div className='border-destructive/40 bg-destructive/5 flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-xs'>
          <div className='text-destructive space-y-0.5'>
            <div className='font-medium'>保存冲突：后台配置已被其他人更新，本次修改未覆盖任何数据</div>
            <div className='opacity-80'>
              {saveConflict} · 建议先刷新最新配置，再把自己的修改合并进去重新保存（刷新会丢弃当前未保存的改动）
            </div>
          </div>
          <Button type='button' size='sm' variant='outline' disabled={query.isFetching} onClick={() => void refreshLatestConfig()}>
            {query.isFetching ? '刷新中…' : '刷新最新配置'}
          </Button>
        </div>
      )}

      {/* 顶部功能 Tab */}
      <div className='flex flex-wrap gap-2'>
        {[
          { id: 'models' as const, label: `AI 节点 & 图库 Key (${Object.keys(cfg.aiNodeModels.routing).length}/8)` },
          { id: 'covers' as const, label: `封面风格 (${cfg.coverStyles.length})` },
          { id: 'assets' as const, label: `公共素材库 (${cfg.publicAssets.items.length})` },
          { id: 'templates' as const, label: `剪辑模板 (${cfg.editTemplates.length})` },
          { id: 'service-switches' as const, label: '上游服务开关' },
        ].map((t) => (
          <Button
            key={t.id}
            type='button'
            size='sm'
            variant={activeTab === t.id ? 'default' : 'outline'}
            onClick={() => setActiveTab(t.id)}
          >
            {t.label}
          </Button>
        ))}
      </div>

      {/* TAB 1: AI 节点模型 & 图库 Key */}
      {activeTab === 'models' && (
        <div className='space-y-4'>
          <div className='space-y-3 rounded-lg border p-4'>
            <div className='flex flex-col items-start gap-2'>
              <div>
                <div className='text-sm font-medium'>快速构建 8 个 AI 节点默认模型分配</div>
                <div className='text-muted-foreground text-xs'>
                  留空的节点会由客户端自动跟随账号默认模型；填写模型 ID 后将统一推送给客户端。
                </div>
              </div>
              <label className='flex cursor-pointer items-center gap-2 text-xs'>
                <input
                  type='checkbox'
                  checked={cfg.aiNodeModels.lockUserOverride}
                  onChange={(e) =>
                    updateCfg((prev) => ({
                      ...prev,
                      aiNodeModels: { ...prev.aiNodeModels, lockUserOverride: e.target.checked },
                    }))
                  }
                />
                强制锁定（忽略用户本地自定义）
              </label>
            </div>
            <div className='grid grid-cols-1 gap-3 md:grid-cols-2'>
              {AI_NODES.map((node) => (
                <div key={node.key} className='space-y-1 rounded-md border p-3'>
                  <div className='text-xs font-medium'>{node.label}</div>
                  <div className='text-muted-foreground text-[11px]'>{node.desc}</div>
                  <Input
                    className='h-8 text-xs'
                    value={cfg.aiNodeModels.routing[node.key] || ''}
                    placeholder={`留空自动，例如：${node.placeholder}`}
                    onChange={(e) => {
                      const val = e.target.value
                      updateCfg((prev) => {
                        const nextRouting = { ...prev.aiNodeModels.routing }
                        if (val.trim()) nextRouting[node.key] = val
                        else delete nextRouting[node.key]
                        return { ...prev, aiNodeModels: { ...prev.aiNodeModels, routing: nextRouting } }
                      })
                    }}
                  />
                </div>
              ))}
            </div>
          </div>

          <div className='space-y-3 rounded-lg border p-4'>
            <div className='flex flex-col items-start gap-2'>
              <div>
                <div className='text-sm font-medium'>免费在线素材库 Key（Pexels / Pixabay）</div>
                <div className='text-muted-foreground text-xs'>
                  后台统一配置后，普通客户端用户无需自己申请 Key 即可检索 1080P 免费实拍空镜。
                </div>
              </div>
              <label className='flex cursor-pointer items-center gap-2 text-xs'>
                <input
                  type='checkbox'
                  checked={cfg.stockMediaKeys.lockUserOverride}
                  onChange={(e) =>
                    updateCfg((prev) => ({
                      ...prev,
                      stockMediaKeys: { ...prev.stockMediaKeys, lockUserOverride: e.target.checked },
                    }))
                  }
                />
                强制锁定（忽略用户本地 Key）
              </label>
            </div>
            <div className='grid grid-cols-1 gap-3 md:grid-cols-2'>
              <div className='space-y-1'>
                <div className='text-xs font-medium'>Pexels API Key</div>
                <Input
                  className='h-8 text-xs'
                  value={cfg.stockMediaKeys.pexelsApiKey}
                  placeholder='输入 Pexels API Key'
                  onChange={(e) =>
                    updateCfg((prev) => ({
                      ...prev,
                      stockMediaKeys: { ...prev.stockMediaKeys, pexelsApiKey: e.target.value },
                    }))
                  }
                />
              </div>
              <div className='space-y-1'>
                <div className='text-xs font-medium'>Pixabay API Key</div>
                <Input
                  className='h-8 text-xs'
                  value={cfg.stockMediaKeys.pixabayApiKey}
                  placeholder='输入 Pixabay API Key'
                  onChange={(e) =>
                    updateCfg((prev) => ({
                      ...prev,
                      stockMediaKeys: { ...prev.stockMediaKeys, pixabayApiKey: e.target.value },
                    }))
                  }
                />
              </div>
            </div>
          </div>
        </div>
      )}

      {/* TAB 2: 封面风格与参考图 */}
      {activeTab === 'covers' && (
        <div className='space-y-4'>
          <div className='space-y-3 rounded-lg border p-4'>
            <div className='flex flex-col items-start gap-2'>
              <div>
                <div className='text-sm font-medium'>第 8 步封面风格管理（唯一入口）</div>
                <div className='text-muted-foreground text-xs'>
                  一条 = 一张参考图 + 一套版式/配色。上传后自动排到客户端第 8 步「封面 · 风格选择」最前面。
                  封面只在这里管，公共素材库里已经去掉了「封面底图」分类，不需要两处上传。
                </div>
              </div>
              <div className='flex flex-wrap items-center gap-2'>
                <input
                  ref={coverInputRef}
                  type='file'
                  accept='image/*'
                  multiple
                  className='hidden'
                  onChange={(e) => void handleUploadCovers(e.target.files)}
                />
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={uploading}
                  onClick={() => coverInputRef.current?.click()}
                >
                  {uploading ? '上传中…' : '上传参考图（七牛云）'}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={() =>
                    updateCfg((prev) => ({
                      ...prev,
                      coverStyles: [
                        {
                          id: `remote:cover-${Date.now()}`,
                          name: '新封面参考风格',
                          note: '',
                          tags: ['云端风格'],
                          url: '',
                          referenceImageUrl: '',
                          sortWeight: 180,
                          cover: {
                            badge: '精选风格',
                            layout: 'bottom_bold',
                            titleColor: '#FFFFFF',
                            accentColor: '#FACC15',
                            bgGradient: ['#334155', '#0F172A'],
                            badgeBg: '#FACC15',
                            badgeColor: '#18181B',
                          },
                        },
                        ...prev.coverStyles,
                      ],
                    }))
                  }
                >
                  手动添加一项
                </Button>
              </div>
            </div>

            {cfg.coverStyles.length === 0 ? (
              <div className='text-muted-foreground rounded-md border border-dashed p-6 text-center text-xs'>
                还没有云端封面参考图，点击右上角「上传参考图」即可添加
              </div>
            ) : (
              <div className='grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3'>
                {cfg.coverStyles.map((item, idx) => {
                  const hasImage = Boolean(item.referenceImageUrl || item.url)
                  const uploadingThis = coverSlotUploadingId === item.id
                  return (
                  <div key={item.id} className='space-y-2 rounded-lg border p-3'>
                    <div
                      className='bg-muted hover:border-primary relative h-52 cursor-pointer overflow-hidden rounded-md border border-dashed transition-colors'
                      title='点击选择图片，或把图片直接拖进来'
                      onClick={() => {
                        if (!uploadingThis) pickCoverSlotFile(item.id)
                      }}
                      onDragOver={(e) => e.preventDefault()}
                      onDrop={(e) => {
                        e.preventDefault()
                        void uploadCoverForSlot(item.id, e.dataTransfer.files?.[0])
                      }}
                    >
                      {uploadingThis ? (
                        <div className='text-muted-foreground flex h-full flex-col items-center justify-center gap-1 text-xs'>
                          <span className='border-primary h-4 w-4 animate-spin rounded-full border-2 border-t-transparent' />
                          上传中…
                        </div>
                      ) : hasImage ? (
                        <img
                          src={item.referenceImageUrl || item.url}
                          alt={item.name}
                          className='h-full w-full object-contain'
                        />
                      ) : (
                        <div className='text-muted-foreground flex h-full flex-col items-center justify-center gap-1 text-xs'>
                          <span>点击选择图片，或把图片拖到这里</span>
                          <span className='opacity-70'>（纯样式预设可不上传）</span>
                        </div>
                      )}
                      {!uploadingThis && (
                        <button
                          type='button'
                          className='bg-background/90 hover:bg-background absolute top-1.5 right-1.5 rounded px-2 py-0.5 text-xs'
                          onClick={(e) => {
                            e.stopPropagation()
                            updateCfg((prev) => ({
                              ...prev,
                              coverStyles: prev.coverStyles.filter((_, i) => i !== idx),
                            }))
                          }}
                        >
                          删除
                        </button>
                      )}
                    </div>
                    <div className='flex items-center gap-2'>
                      <Button
                        type='button'
                        size='sm'
                        variant='outline'
                        className='h-7 flex-1 text-xs'
                        disabled={uploadingThis}
                        onClick={() => pickCoverSlotFile(item.id)}
                      >
                        {uploadingThis ? '上传中…' : hasImage ? '更换图片' : '选择本地图片'}
                      </Button>
                      {hasImage && (
                        <Button
                          type='button'
                          size='sm'
                          variant='ghost'
                          className='h-7 text-xs'
                          onClick={() =>
                            updateCfg((prev) => ({
                              ...prev,
                              coverStyles: prev.coverStyles.map((x, i) =>
                                i === idx ? { ...x, url: '', referenceImageUrl: '' } : x
                              ),
                            }))
                          }
                        >
                          清除
                        </Button>
                      )}
                    </div>
                    <Input
                      className='h-7 text-xs'
                      value={item.name}
                      placeholder='风格名称'
                      onChange={(e) =>
                        updateCfg((prev) => {
                          const next = [...prev.coverStyles]
                          next[idx] = { ...item, name: e.target.value }
                          return { ...prev, coverStyles: next }
                        })
                      }
                    />
                    <Input
                      className='h-7 text-xs'
                      value={item.referenceImageUrl || item.url || ''}
                      placeholder='也可以粘贴外链（可选）'
                      onChange={(e) =>
                        updateCfg((prev) => {
                          const next = [...prev.coverStyles]
                          next[idx] = { ...item, url: e.target.value, referenceImageUrl: e.target.value }
                          return { ...prev, coverStyles: next }
                        })
                      }
                    />
                    <div className='grid grid-cols-2 gap-2'>
                      <Input
                        className='h-7 text-xs'
                        value={item.cover?.badge || ''}
                        placeholder='角标文字（如 避坑必看）'
                        onChange={(e) =>
                          updateCfg((prev) => {
                            const next = [...prev.coverStyles]
                            next[idx] = { ...item, cover: { ...item.cover, badge: e.target.value } }
                            return { ...prev, coverStyles: next }
                          })
                        }
                      />
                      <select
                        className='border-input bg-background h-7 rounded-md border px-2 text-xs'
                        value={item.cover?.layout || 'bottom_bold'}
                        onChange={(e) =>
                          updateCfg((prev) => {
                            const next = [...prev.coverStyles]
                            next[idx] = { ...item, cover: { ...item.cover, layout: e.target.value } }
                            return { ...prev, coverStyles: next }
                          })
                        }
                      >
                        {COVER_LAYOUTS.map((l) => (
                          <option key={l.id} value={l.id}>{l.label}</option>
                        ))}
                      </select>
                    </div>
                    <div className='grid grid-cols-2 gap-2'>
                      <Input
                        className='h-7 text-xs'
                        value={(item.tags || []).join(', ')}
                        placeholder='标签（逗号分隔）'
                        onChange={(e) =>
                          updateCfg((prev) => {
                            const next = [...prev.coverStyles]
                            next[idx] = { ...item, tags: splitCommaIds(e.target.value) }
                            return { ...prev, coverStyles: next }
                          })
                        }
                      />
                      <Input
                        className='h-7 text-xs'
                        type='number'
                        value={item.sortWeight ?? 180}
                        placeholder='排序权重（越大越前）'
                        onChange={(e) =>
                          updateCfg((prev) => {
                            const next = [...prev.coverStyles]
                            next[idx] = { ...item, sortWeight: Number(e.target.value) || 0 }
                            return { ...prev, coverStyles: next }
                          })
                        }
                      />
                    </div>
                  </div>
                  )
                })}
              </div>
            )}

            <input
              ref={coverSlotInputRef}
              type='file'
              accept='image/*'
              className='hidden'
              onChange={(e) => void uploadCoverForSlot(coverSlotTarget, e.target.files?.[0])}
            />

            <div className='space-y-1 pt-2'>
              <div className='text-xs font-medium'>下架/隐藏软件内置封面风格 ID（逗号分隔）</div>
              <Input
                className='h-8 text-xs'
                value={cfg.disabledCoverStyleIds.join(', ')}
                placeholder='例如：builtin:cover-style-03, builtin:cover-style-04'
                onChange={(e) =>
                  updateCfg((prev) => ({ ...prev, disabledCoverStyleIds: splitCommaIds(e.target.value) }))
                }
              />
            </div>
          </div>
        </div>
      )}

      {/* TAB 3: 公共素材库（全分类增删） */}
      {activeTab === 'assets' && (
        <div className='space-y-4'>
          <div className='space-y-3 rounded-lg border p-4'>
            <div className='flex flex-col items-start gap-2'>
              <div>
                <div className='text-sm font-medium'>公共素材库远程增删（同步到所有客户端）</div>
                <div className='text-muted-foreground text-xs'>
                  这里新增的素材会自动下载到客户端公共素材库；在这里删除的素材，客户端下次同步时会自动移除（不影响用户自己上传的本地素材）；
                  删除正在被旧作品使用的素材时，客户端只隐藏不删除本地原文件，旧作品不受影响。
                  封面图不放这里，统一去「封面风格」Tab 上传，那边会带上版式和配色。
                </div>
                <div className='text-muted-foreground rounded-md border border-dashed px-2 py-1.5 text-[11px]'>
                  当前清单状态：
                  {cfg.publicAssets.manifestState === 'active'
                    ? `完整有效清单（${cfg.publicAssets.items.length} 条 · 清单版本 ${cfg.publicAssets.manifestRevision || '-'}），客户端可安全做增量更新与清理`
                    : cfg.publicAssets.manifestState === 'cleared'
                      ? '主动清空（保存后的云端清单为空，客户端会按明确清空处理；被旧作品引用的原文件仍会保留）'
                      : cfg.publicAssets.manifestState === 'legacy'
                        ? '历史配置（客户端仅新增/更新，不清理本地缓存；重新保存一次即升级为完整清单）'
                        : '未配置（客户端不会清理本地缓存；首次保存后生效）'}
                  {cfg.revision ? ` · 配置修订号 r${cfg.revision}` : ''}
                </div>
                {cfg.publicAssets.items.some((x) => x.category === 'covers') && (
                  <div className='border-destructive/40 bg-destructive/5 flex flex-wrap items-center gap-2 rounded-md border px-2 py-1.5 text-[11px]'>
                    <span className='text-destructive'>
                      检测到 {cfg.publicAssets.items.filter((x) => x.category === 'covers').length} 条历史「封面底图」，
                      已不再作为独立分类展示，建议迁到「封面风格」后清除。
                    </span>
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      className='h-6 px-2 text-[11px]'
                      onClick={() =>
                        updateCfg((prev) => ({
                          ...prev,
                          publicAssets: {
                            ...prev.publicAssets,
                            items: prev.publicAssets.items.filter((x) => x.category !== 'covers'),
                          },
                        }))
                      }
                    >
                      清除历史封面底图
                    </Button>
                  </div>
                )}
              </div>
              <div className='flex flex-wrap items-center gap-2'>
                <input
                  ref={assetInputRef}
                  type='file'
                  accept={currentCatMeta.accept}
                  multiple
                  className='hidden'
                  onChange={(e) => void handleUploadPublicAssets(e.target.files)}
                />
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={uploading}
                  onClick={() => assetInputRef.current?.click()}
                >
                  {uploading ? '上传中…' : `上传到「${currentCatMeta.label}」`}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={() =>
                    updateCfg((prev) => ({
                      ...prev,
                      publicAssets: {
                        ...prev.publicAssets,
                        items: [
                          {
                            id: `${assetCategory}_${Date.now()}`,
                            category: assetCategory,
                            name: `新${currentCatMeta.label}`,
                            url: '',
                            tags: ['云端素材'],
                            note: '',
                          },
                          ...prev.publicAssets.items,
                        ],
                      },
                    }))
                  }
                >
                  手动填链接添加
                </Button>
              </div>
            </div>

            <div className='flex flex-wrap gap-1.5'>
              {ASSET_CATEGORIES.map((c) => {
                const cnt = cfg.publicAssets.items.filter((x) => x.category === c.id).length
                return (
                  <Button
                    key={c.id}
                    type='button'
                    size='sm'
                    variant={assetCategory === c.id ? 'default' : 'outline'}
                    onClick={() => setAssetCategory(c.id)}
                  >
                    {c.label} ({cnt})
                  </Button>
                )
              })}
            </div>

            {filteredAssets.length === 0 ? (
              <div className='text-muted-foreground rounded-md border border-dashed p-6 text-center text-xs'>
                「{currentCatMeta.label}」暂无云端托管素材，点上方按钮上传或填入直链
              </div>
            ) : (
              <div className='space-y-2'>
                {filteredAssets.map(({ item, globalIndex }) => {
                  const isImage = ['stickers', 'restyle_bg', 'restyle_outfit', 'covers'].includes(item.category)
                  const isAudio = ['music', 'sfx', 'emotions'].includes(item.category)
                  return (
                    <div
                      key={item.id}
                      className='grid grid-cols-1 items-center gap-2 rounded-md border p-2.5 md:grid-cols-12'
                    >
                      <div className='md:col-span-2'>
                        {isImage && item.url && (
                          <img src={item.url} alt={item.name} className='bg-muted h-14 w-full rounded object-contain' />
                        )}
                        {isAudio && item.url && (
                          <audio src={item.url} controls className='h-8 w-full' />
                        )}
                        {(!item.url || (!isImage && !isAudio)) && (
                          <div className='text-muted-foreground text-xs'>{currentCatMeta.label}</div>
                        )}
                      </div>
                      <div className='space-y-1 md:col-span-3'>
                        <Input
                          className='h-7 text-xs'
                          value={item.name}
                          placeholder='素材显示名称'
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.publicAssets.items]
                              next[globalIndex] = { ...item, name: e.target.value }
                              return { ...prev, publicAssets: { ...prev.publicAssets, items: next } }
                            })
                          }
                        />
                        <Input
                          className='h-7 text-xs'
                          value={(item.tags || []).join(', ')}
                          placeholder='标签（逗号分隔）'
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.publicAssets.items]
                              next[globalIndex] = { ...item, tags: splitCommaIds(e.target.value) }
                              return { ...prev, publicAssets: { ...prev.publicAssets, items: next } }
                            })
                          }
                        />
                      </div>
                      <div className='space-y-1 md:col-span-6'>
                        <Input
                          className='h-7 text-xs'
                          value={item.url}
                          placeholder='公网下载直链（https://...）'
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.publicAssets.items]
                              // 改直链视为同名素材内容更新：清掉旧内容版本，保存后由后端重新生成，客户端才会重新拉取
                              next[globalIndex] = {
                                ...item,
                                url: e.target.value,
                                contentVersion: undefined,
                                updatedAt: Date.now(),
                              }
                              return { ...prev, publicAssets: { ...prev.publicAssets, items: next } }
                            })
                          }
                        />
                        <div className='flex items-center gap-2'>
                          <Input
                            className='h-7 flex-1 text-xs'
                            value={item.note || ''}
                            placeholder='备注 / 适用场景'
                            onChange={(e) =>
                              updateCfg((prev) => {
                                const next = [...prev.publicAssets.items]
                                next[globalIndex] = { ...item, note: e.target.value }
                                return { ...prev, publicAssets: { ...prev.publicAssets, items: next } }
                              })
                            }
                          />
                          {item.contentVersion && (
                            <span className='text-muted-foreground shrink-0 text-[10px]' title='内容版本变化时客户端会重新下载'>
                              内容版本 {String(item.contentVersion).slice(0, 18)}
                            </span>
                          )}
                        </div>
                      </div>
                      <div className='flex justify-end md:col-span-1'>
                        <Button
                          type='button'
                          size='sm'
                          variant='outline'
                          onClick={() =>
                            updateCfg((prev) => ({
                              ...prev,
                              publicAssets: {
                                ...prev.publicAssets,
                                items: prev.publicAssets.items.filter((_, i) => i !== globalIndex),
                              },
                            }))
                          }
                        >
                          删除
                        </Button>
                      </div>
                    </div>
                  )
                })}
              </div>
            )}

            <div className='space-y-1 pt-2'>
              <div className='text-xs font-medium'>下架/隐藏软件内置素材 ID（逗号分隔）</div>
              <Input
                className='h-8 text-xs'
                value={cfg.publicAssets.disabledIds.join(', ')}
                placeholder='例如：builtin:sfx:old_whoosh.wav, builtin:music:story_hardship, builtin:emo-warm-chat'
                onChange={(e) =>
                  updateCfg((prev) => ({
                    ...prev,
                    publicAssets: { ...prev.publicAssets, disabledIds: splitCommaIds(e.target.value) },
                  }))
                }
              />
            </div>
          </div>
        </div>
      )}

      {/* TAB 4: 剪辑模板热更新 */}
      {activeTab === 'templates' && (
        <div className='space-y-4'>
          <div className='space-y-3 rounded-lg border p-4'>
            <div className='flex flex-col items-start gap-2'>
              <div>
                <div className='text-sm font-medium'>第 7 步剪辑模板热更新管理</div>
                <div className='text-muted-foreground text-xs'>
                  改造内置模板：到下面总表里点「覆盖这套」，会自动带上同 ID 和版本 2，改完保存就覆盖；
                  下发全新模板：点「新增空白模板」自己起 ID。客户端同步后立即生效。
                </div>
              </div>
              <div className='flex flex-wrap items-center gap-2'>
                <Button type='button' size='sm' variant='outline' onClick={addNewEditTemplate}>
                  新增空白模板
                </Button>
                <span className='text-muted-foreground text-xs'>
                  当前托管 {cfg.editTemplates.length} 条 · 覆盖内置{' '}
                  {
                    cfg.editTemplates.filter((t) =>
                      BUILTIN_EDIT_TEMPLATES.some((b) => b.id === String(t.id)),
                    ).length
                  }{' '}
                  条
                </span>
              </div>
            </div>


            <div className='space-y-2 pt-2'>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <div>
                  <div className='text-sm font-medium'>内置模板总表（16 套）</div>
                  <div className='text-muted-foreground text-xs'>
                    左边开关控制这套模板在客户端第 7 步是否显示；右边「覆盖」把它放进下面的托管列表，改完保存即替换这套内置模板。两件事在这一张表里完成。
                  </div>
                </div>
                <span className='text-muted-foreground text-[11px]'>
                  显示 {BUILTIN_EDIT_TEMPLATES.length - cfg.disabledTemplateIds.filter((id) => BUILTIN_EDIT_TEMPLATES.some((t) => t.id === id)).length} /{' '}
                  {BUILTIN_EDIT_TEMPLATES.length}
                </span>
              </div>
              <div className='divide-y overflow-hidden rounded-md border'>
                {BUILTIN_EDIT_TEMPLATES.map((tpl, i) => {
                  const disabled = cfg.disabledTemplateIds.includes(tpl.id)
                  const overriding = cfg.editTemplates.find((t) => String(t.id) === tpl.id)
                  const version = overriding ? Number(overriding.version || 1) : 0
                  return (
                    <div
                      key={tpl.id}
                      className={`flex flex-wrap items-center gap-x-2 gap-y-1 px-2.5 py-2 text-xs ${
                        disabled ? 'bg-destructive/5' : ''
                      }`}
                    >
                      <span className='text-muted-foreground w-6 shrink-0 text-[11px] tabular-nums'>
                        {String(i + 1).padStart(2, '0')}
                      </span>
                      <span className='min-w-0 flex-1 truncate'>{tpl.name}</span>
                      <span className='text-muted-foreground shrink-0 text-[10px]'>{tpl.id}</span>
                      <span
                        className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] ${
                          overriding
                            ? version >= 2
                              ? 'bg-primary/10 text-primary'
                              : 'bg-destructive/10 text-destructive'
                            : 'bg-muted text-muted-foreground'
                        }`}
                      >
                        {overriding ? `已覆盖 v${version}` : '内置原版'}
                      </span>
                      <label className='flex shrink-0 cursor-pointer items-center gap-1'>
                        <input
                          type='checkbox'
                          checked={disabled}
                          onChange={(e) =>
                            updateCfg((prev) => ({
                              ...prev,
                              disabledTemplateIds: e.target.checked
                                ? Array.from(new Set([...prev.disabledTemplateIds, tpl.id]))
                                : prev.disabledTemplateIds.filter((x) => x !== tpl.id),
                            }))
                          }
                        />
                        <span className={disabled ? 'text-destructive' : 'text-muted-foreground'}>
                          {disabled ? '已下架' : '显示中'}
                        </span>
                      </label>
                      {overriding ? (
                        <Button
                          type='button'
                          size='sm'
                          variant='outline'
                          className='h-6 shrink-0 px-2 text-[11px]'
                          onClick={() =>
                            templateCardRefs.current[tpl.id]?.scrollIntoView({
                              behavior: 'smooth',
                              block: 'center',
                            })
                          }
                        >
                          去编辑
                        </Button>
                      ) : (
                        <Button
                          type='button'
                          size='sm'
                          variant='outline'
                          className='h-6 shrink-0 px-2 text-[11px]'
                          onClick={() => addOverrideTemplate(tpl.id)}
                        >
                          覆盖这套
                        </Button>
                      )}
                    </div>
                  )
                })}
              </div>
            </div>
            {cfg.disabledTemplateIds.filter((id) => !BUILTIN_EDIT_TEMPLATES.some((t) => t.id === id)).length > 0 && (
              <div className='flex flex-wrap items-center gap-1.5 pt-1'>
                <span className='text-muted-foreground text-[11px]'>其他已下架 ID：</span>
                {cfg.disabledTemplateIds
                  .filter((id) => !BUILTIN_EDIT_TEMPLATES.some((t) => t.id === id))
                  .map((id) => (
                    <button
                      key={id}
                      type='button'
                      className='bg-muted hover:bg-destructive/10 rounded px-1.5 py-0.5 text-[11px]'
                      title='点击移除'
                      onClick={() =>
                        updateCfg((prev) => ({
                          ...prev,
                          disabledTemplateIds: prev.disabledTemplateIds.filter((x) => x !== id),
                        }))
                      }
                    >
                      {id} ×
                    </button>
                  ))}
              </div>
            )}
            {cfg.disabledTemplateIds.length > 0 && (
              <div className='flex justify-end pt-1'>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  className='h-7 text-xs'
                  onClick={() => updateCfg((prev) => ({ ...prev, disabledTemplateIds: [] }))}
                >
                  全部恢复显示
                </Button>
              </div>
            )}

            <div className='flex flex-wrap items-baseline justify-between gap-2 pt-1'>
              <div className='text-sm font-medium'>云端托管模板</div>
              <div className='text-muted-foreground text-[11px]'>
                这里就是实际下发给客户端的模板内容，改完点右上角「保存并发布」
              </div>
            </div>

            {cfg.editTemplates.length === 0 ? (
              <div className='text-muted-foreground rounded-md border border-dashed p-6 text-center text-xs'>
                暂无云端托管剪辑模板（当前客户端使用内置 16 套模板），可以点上面的「覆盖这套」改内置，或「新增空白模板」下发新模板
              </div>
            ) : (
              <div className='space-y-2'>
                {cfg.editTemplates.map((tpl, idx) => (
                  <div
                    key={String(tpl.id || idx)}
                    ref={(el) => {
                      templateCardRefs.current[String(tpl.id || idx)] = el
                    }}
                    className='space-y-2 rounded-md border p-3'
                  >
                    {(() => {
                      const builtin = BUILTIN_EDIT_TEMPLATES.find((b) => b.id === String(tpl.id || ''))
                      if (!builtin) return null
                      const v = Number(tpl.version || 1)
                      return (
                        <div className='flex flex-wrap items-center gap-2 text-[11px]'>
                          <span className='bg-primary/10 text-primary rounded px-1.5 py-0.5'>
                            覆盖内置 · {builtin.name}
                          </span>
                          <span className={v >= 2 ? 'text-muted-foreground' : 'text-destructive'}>
                            {v >= 2
                              ? `版本 ${v} ≥ 2，保存后即覆盖内置版本 1`
                              : '版本需 ≥ 2，否则不会覆盖内置版本 1'}
                          </span>
                        </div>
                      )
                    })()}
                    <div className='grid grid-cols-1 items-end gap-2 md:grid-cols-12'>
                      <div className='md:col-span-3'>
                        <div className='text-muted-foreground mb-1 text-[11px]'>模板名称（客户端卡片上显示）</div>
                        <Input
                          className='h-8 text-xs'
                          value={String(tpl.name || '')}
                          placeholder='例如：赤金品牌志'
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.editTemplates]
                              next[idx] = { ...tpl, name: e.target.value }
                              return { ...prev, editTemplates: next }
                            })
                          }
                        />
                      </div>
                      <div className='md:col-span-3'>
                        <div className='text-muted-foreground mb-1 text-[11px]'>
                          模板 ID（填内置 ID 即覆盖那套）
                        </div>
                        <Input
                          className='h-8 text-xs'
                          value={String(tpl.id || '')}
                          placeholder='例如：chijin_red'
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.editTemplates]
                              next[idx] = { ...tpl, id: e.target.value, slug: e.target.value }
                              return { ...prev, editTemplates: next }
                            })
                          }
                        />
                      </div>
                      <div className='md:col-span-4'>
                        <div className='text-muted-foreground mb-1 text-[11px]'>
                          渲染引擎（决定标题、字幕、版式长什么样）
                        </div>
                        <select
                          className='border-input bg-background h-8 w-full rounded-md border px-2 text-xs'
                          value={String(
                            (tpl.render as Record<string, unknown> | undefined)?.engineTheme || 'collage_vlog',
                          )}
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.editTemplates]
                              const prevRender = (tpl.render as Record<string, unknown> | undefined) ?? {}
                              next[idx] = { ...tpl, render: { ...prevRender, engineTheme: e.target.value } }
                              return { ...prev, editTemplates: next }
                            })
                          }
                        >
                          {ENGINE_THEMES.map((et) => (
                            <option key={et.id} value={et.id}>
                              {et.label}
                            </option>
                          ))}
                        </select>
                      </div>
                      <div className='md:col-span-2'>
                        <div className='text-muted-foreground mb-1 text-[11px]'>版本号（调大才覆盖）</div>
                        <Input
                          className='h-8 text-xs'
                          type='number'
                          value={Number(tpl.version || 1)}
                          placeholder='1'
                          onChange={(e) =>
                            updateCfg((prev) => {
                              const next = [...prev.editTemplates]
                              next[idx] = { ...tpl, version: Math.max(1, Number(e.target.value) || 1) }
                              return { ...prev, editTemplates: next }
                            })
                          }
                        />
                      </div>
                    </div>

                    <div className='flex flex-wrap items-center justify-between gap-2'>
                      <div className='text-muted-foreground text-[11px]'>
                        {(() => {
                          const engine = String(
                            (tpl.render as Record<string, unknown> | undefined)?.engineTheme || 'collage_vlog',
                          )
                          const theme = ENGINE_THEMES.find((et) => et.id === engine)
                          return theme ? `当前引擎：${theme.label} — ${theme.desc}` : `当前引擎：${engine}`
                        })()}
                      </div>
                      <div className='flex items-center gap-1.5'>
                        <Button
                          type='button'
                          size='sm'
                          variant='outline'
                          onClick={() => {
                            if (editingTplIdx === idx) {
                              setEditingTplIdx(null)
                            } else {
                              setEditingTplIdx(idx)
                              setEditingTplJson(JSON.stringify(tpl, null, 2))
                            }
                          }}
                        >
                          {editingTplIdx === idx ? '收起 JSON' : '编辑完整 JSON'}
                        </Button>
                        <Button
                          type='button'
                          size='sm'
                          variant='outline'
                          onClick={() => {
                            if (editingTplIdx === idx) setEditingTplIdx(null)
                            updateCfg((prev) => ({
                              ...prev,
                              editTemplates: prev.editTemplates.filter((_, i) => i !== idx),
                            }))
                          }}
                        >
                          删除
                        </Button>
                      </div>
                    </div>

                    {(() => {
                      const preview = ((tpl.preview as Record<string, unknown> | undefined) ?? {}) as Record<string, unknown>
                      const cover = String(preview.coverImageUrl || '')
                      const video = String(preview.previewVideoUrl || '')
                      const uploadingCover = templatePreviewUploading === `${idx}-cover`
                      const uploadingVideo = templatePreviewUploading === `${idx}-video`
                      return (
                        <div className='bg-muted/40 flex flex-wrap items-center gap-2 rounded-md p-2'>
                          <div className='bg-muted relative h-16 w-28 shrink-0 overflow-hidden rounded border'>
                            {cover ? (
                              <img src={cover} alt='模板预览封面' className='h-full w-full object-cover' />
                            ) : (
                              <div className='text-muted-foreground flex h-full flex-col items-center justify-center text-[10px] leading-tight'>
                                <span>无预览封面</span>
                                <span className='opacity-70'>仅渐变海报</span>
                              </div>
                            )}
                          </div>
                          <div className='flex flex-wrap items-center gap-1.5'>
                            <Button
                              type='button'
                              size='sm'
                              variant='outline'
                              className='h-7 text-xs'
                              disabled={uploadingCover}
                              onClick={() => pickTemplatePreview(idx, 'cover')}
                            >
                              {uploadingCover ? '上传中…' : cover ? '更换预览封面' : '上传预览封面'}
                            </Button>
                            {cover && (
                              <Button
                                type='button'
                                size='sm'
                                variant='ghost'
                                className='h-7 text-xs'
                                onClick={() =>
                                  updateCfg((prev) => {
                                    const next = [...prev.editTemplates]
                                    const nextTpl = { ...(next[idx] as Record<string, unknown>) }
                                    const nextPreview = { ...((nextTpl.preview as Record<string, unknown> | undefined) ?? {}) }
                                    delete nextPreview.coverImageUrl
                                    nextTpl.preview = nextPreview
                                    next[idx] = nextTpl
                                    return { ...prev, editTemplates: next }
                                  })
                                }
                              >
                                移除封面
                              </Button>
                            )}
                            <Button
                              type='button'
                              size='sm'
                              variant='outline'
                              className='h-7 text-xs'
                              disabled={uploadingVideo}
                              onClick={() => pickTemplatePreview(idx, 'video')}
                            >
                              {uploadingVideo ? '上传中…' : video ? '更换预览视频' : '上传预览视频'}
                            </Button>
                            {video && (
                              <>
                                <span className='text-muted-foreground text-[11px]'>已设置视频预览</span>
                                <Button
                                  type='button'
                                  size='sm'
                                  variant='ghost'
                                  className='h-7 text-xs'
                                  onClick={() =>
                                    updateCfg((prev) => {
                                      const next = [...prev.editTemplates]
                                      const nextTpl = { ...(next[idx] as Record<string, unknown>) }
                                      const nextPreview = { ...((nextTpl.preview as Record<string, unknown> | undefined) ?? {}) }
                                      delete nextPreview.previewVideoUrl
                                      nextTpl.preview = nextPreview
                                      next[idx] = nextTpl
                                      return { ...prev, editTemplates: next }
                                    })
                                  }
                                >
                                  移除视频
                                </Button>
                              </>
                            )}
                          </div>
                          <div className='text-muted-foreground text-[11px]'>
                            客户端第 7 步卡片优先显示这个封面/视频，没设置时用模板渐变色海报
                          </div>
                        </div>
                      )
                    })()}

                    {editingTplIdx === idx && (
                      <div className='space-y-2 pt-1'>
                        <textarea
                          className='border-input bg-background w-full rounded-md border p-2 font-mono text-xs'
                          rows={12}
                          value={editingTplJson}
                          onChange={(e) => setEditingTplJson(e.target.value)}
                        />
                        <div className='flex justify-end gap-2'>
                          <Button
                            type='button'
                            size='sm'
                            variant='outline'
                            onClick={() => setEditingTplIdx(null)}
                          >
                            取消
                          </Button>
                          <Button
                            type='button'
                            size='sm'
                            onClick={() => {
                              try {
                                const parsed = JSON.parse(editingTplJson)
                                updateCfg((prev) => {
                                  const next = [...prev.editTemplates]
                                  next[idx] = parsed
                                  return { ...prev, editTemplates: next }
                                })
                                setEditingTplIdx(null)
                                toast.success('模板 JSON 已更新，点顶部「保存并发布」生效')
                              } catch {
                                toast.error('JSON 格式有误，请检查括号与逗号')
                              }
                            }}
                          >
                            应用 JSON
                          </Button>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}

            <input
              ref={templateCoverInputRef}
              type='file'
              accept='image/*'
              className='hidden'
              onChange={(e) => void uploadTemplatePreview(e.target.files?.[0])}
            />
            <input
              ref={templateVideoInputRef}
              type='file'
              accept='video/*,.mp4,.mov,.webm'
              className='hidden'
              onChange={(e) => void uploadTemplatePreview(e.target.files?.[0])}
            />

          </div>
        </div>
      )}

      {/* TAB 5: 上游服务开关（即时生效） */}
      {activeTab === 'service-switches' && <ServiceSwitchesPanel />}
    </SettingsSection>
  )
}
