declare module '@ui-preview-runtime' {
  import type { AxiosInstance } from 'axios'
  import type { ReactNode } from 'react'

  export const IS_UI_PREVIEW: boolean
  export const UI_PREVIEW_BANNER: string
  export const DEMO_API_KEY: string
  export function installUiPreviewApi(api?: AxiosInstance | unknown): void
  export function seedUiPreviewAuth(): void
  export function seedUiPreviewConfig(): void
  export function ensurePreviewConsoleSession(): void
  export function shouldSuppressPreviewToasts(): boolean
  export function UiPreviewBanner(): ReactNode
  export function previewPathname(url?: string): string
  export function resolvePreviewApi(
    method: string,
    url: string,
    body?: unknown
  ): Record<string, unknown>
}
