import { expect, test } from 'bun:test'

import { elapsedPercent, timeAgo } from './date'

test('timeAgo names the largest whole unit', () => {
  expect(timeAgo(new Date(Date.now() - 5 * 60_000))).toBe('5 minutes ago')
})

test('an unparseable date does not throw', () => {
  expect(timeAgo(new Date(''))).toBe('')
  expect(elapsedPercent(new Date(''), new Date())).toBe(0)
})
