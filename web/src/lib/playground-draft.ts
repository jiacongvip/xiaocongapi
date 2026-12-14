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

For commercial licensing, please contact support@quantumnous.com
*/

export const PLAYGROUND_DRAFT_KEY = 'xiaocong.playground.draft'

function isLikelySecretPrompt(value: string): boolean {
  const text = value.trim()
  if (/^sk-[A-Za-z0-9_-]{16,}$/.test(text)) return true
  if (/^Bearer\s+\S+$/i.test(text)) return true
  return false
}

/** Persist a non-secret homepage prompt. Returns false when nothing was stored. */
export function writePlaygroundDraft(text: string): boolean {
  const value = text.trim()
  if (!value || isLikelySecretPrompt(value)) return false
  try {
    sessionStorage.setItem(PLAYGROUND_DRAFT_KEY, value)
    return true
  } catch {
    return false
  }
}

export function readPlaygroundDraft(): string | null {
  try {
    const raw = sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)
    if (!raw) return null
    const value = raw.trim()
    if (!value || isLikelySecretPrompt(value)) return null
    return value
  } catch {
    return null
  }
}

export function clearPlaygroundDraft(): void {
  try {
    sessionStorage.removeItem(PLAYGROUND_DRAFT_KEY)
  } catch {
    /* ignore quota or private-mode failures */
  }
}

/**
 * Fill the playground from a homepage draft only when the input is still empty.
 * Existing user edits are never replaced. The caller should clear storage after
 * a short timeout so React Strict Mode remounts can still read the same draft.
 */
export function mergePlaygroundDraft(currentText: string, draft: string | null): string {
  if (!draft) return currentText
  if (currentText.trim()) return currentText
  return draft
}
