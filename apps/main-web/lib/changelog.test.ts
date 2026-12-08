import { expect, test } from 'bun:test'

import { parseChangelog } from './changelog'

test('a commit link followed by issue refs still parses', () => {
  const [release] = parseChangelog(
    [
      '## [1.2.3](https://x/compare) (2026-12-01)',
      '### Bug Fixes',
      '* **web-ui:** align the placeholder ([ca234d8](https://x/commit/ca234d8)), references [#999](https://x/issues/999)',
      '* plain fix ([95c110d](https://x/commit/95c110d))',
    ].join('\n')
  )
  const [withRef, plain] = release.groups[0].entries
  expect(withRef).toEqual({
    scope: 'web-ui',
    text: 'align the placeholder',
    commit: { hash: 'ca234d8', url: 'https://x/commit/ca234d8' },
  })
  expect(plain.text).toBe('plain fix')
  expect(release.date).toBe('2026-12-01')
})
