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

import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { describe, expect, test, vi } from 'vitest'

import { getDefaultTimeRange } from '../../lib/utils'
import { CompactDateTimeRangePicker } from '../compact-date-time-range-picker'

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

function renderPicker(
  onChange = vi.fn(),
  range: { start?: Date; end?: Date } = {
    start: new Date('2026-11-10T10:00:00'),
    end: new Date('2026-11-10T12:00:00'),
  }
) {
  render(
    <I18nextProvider i18n={i18n}>
      <CompactDateTimeRangePicker
        start={range.start}
        end={range.end}
        onChange={onChange}
      />
    </I18nextProvider>
  )
  return onChange
}

describe('usage log date range picker', () => {
  test('does not apply a range when the end time is before the start time', async () => {
    const user = userEvent.setup()
    const onChange = renderPicker()
    await user.click(screen.getByRole('button', { name: /2026-11-10/ }))
    const start = screen.getByLabelText('Start Time')
    const end = screen.getByLabelText('End Time')
    await user.clear(start)
    await user.type(start, '2026-11-10T18:00:00')
    await user.clear(end)
    await user.type(end, '2026-11-10T09:00:00')
    expect(screen.getByRole('alert')).toHaveTextContent(
      'End time must be after start time'
    )
    expect(screen.getByRole('button', { name: 'Confirm' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(onChange).not.toHaveBeenCalled()
  })

  test('Clear restores the same default range used by the filter reset', async () => {
    const user = userEvent.setup()
    const onChange = renderPicker()
    const before = Date.now()
    await user.click(screen.getByRole('button', { name: /2026-11-10/ }))
    await user.click(screen.getByRole('button', { name: 'Clear' }))
    const after = Date.now()
    expect(onChange).toHaveBeenCalledTimes(1)
    const applied = onChange.mock.calls[0][0] as { start: Date; end: Date }
    const expected = getDefaultTimeRange()
    expect(applied.start.getHours()).toBe(0)
    expect(applied.start.getMinutes()).toBe(0)
    expect(applied.end.getTime()).toBeGreaterThanOrEqual(before)
    expect(applied.end.getTime()).toBeLessThanOrEqual(after + 3600 * 1000 + 50)
    expect(applied.end.getTime()).toBeGreaterThan(applied.start.getTime())
    expect(Math.abs(applied.start.getTime() - expected.start.getTime())).toBeLessThan(2000)
  })
})
