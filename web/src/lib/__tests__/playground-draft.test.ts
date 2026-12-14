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

import { afterEach, describe, expect, test } from 'vitest'

import {
  PLAYGROUND_DRAFT_KEY,
  clearPlaygroundDraft,
  mergePlaygroundDraft,
  readPlaygroundDraft,
  writePlaygroundDraft,
} from '../playground-draft'

afterEach(() => {
  sessionStorage.removeItem(PLAYGROUND_DRAFT_KEY)
})

describe('playground homepage draft', () => {
  test('stores a trimmed non-secret prompt and can read it back', () => {
    expect(writePlaygroundDraft('  list models  ')).toBe(true)
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBe('list models')
    expect(readPlaygroundDraft()).toBe('list models')
  })

  test('does not store a blank prompt', () => {
    expect(writePlaygroundDraft('   ')).toBe(false)
    expect(readPlaygroundDraft()).toBeNull()
  })

  test('does not store an API-key shaped value', () => {
    expect(writePlaygroundDraft('sk-abcdefghijklmnopqrstuvwxyz0123')).toBe(false)
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBeNull()
  })

  test('merge keeps text the user is already editing', () => {
    expect(mergePlaygroundDraft('already typing', 'from home')).toBe(
      'already typing'
    )
    expect(mergePlaygroundDraft('   ', 'from home')).toBe('from home')
    expect(mergePlaygroundDraft('', null)).toBe('')
  })

  test('clear removes a previously stored draft', () => {
    writePlaygroundDraft('hello')
    clearPlaygroundDraft()
    expect(readPlaygroundDraft()).toBeNull()
  })
})
