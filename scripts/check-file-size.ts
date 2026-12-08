/// <reference types="bun" />

/**
 * Pre-commit check: staged files must stay under 5,000 tokens (bytes / 4).
 * Only a new file, or a file that crosses the limit in this commit, blocks;
 * files that were already over it can still take small edits.
 * Files that agents do not write by hand (lockfiles, codegen, cassettes,
 * binaries, built plugin bundles) are skipped.
 * Limits and skipped paths live in file-size-rules.ts.
 *
 *   bun run scripts/check-file-size.ts
 *
 * To check the working tree before staging, run `bun run check:file-size`.
 */

import {
  BYTES_PER_TOKEN,
  formatList,
  gitPaths,
  isIgnored,
  MAX_TOKENS,
  SPLIT_HELP,
  tokensOf,
  wasWithinLimit,
} from './file-size-rules.ts'

const raw = gitPaths(['diff', '--cached', '--name-status', '--diff-filter=ACMR', '-z'])
const staged: { file: string; prev: string }[] = []

for (let i = 0; i < raw.length;) {
  const status = raw[i++]
  if (status.startsWith('R') || status.startsWith('C')) {
    const prev = raw[i++]
    const file = raw[i++]
    if (file) staged.push({ file, prev })
  } else {
    const file = raw[i++]
    if (file) staged.push({ file, prev: file })
  }
}

const tooBig: { file: string; tokens: number }[] = []

for (const { file, prev } of staged) {
  if (isIgnored(file)) {
    continue
  }

  const tokens = tokensOf(`:${file}`)

  // A file already over the limit in either merge parent predates this commit.
  if (tokens > MAX_TOKENS && wasWithinLimit(prev)) {
    tooBig.push({ file, tokens })
  }
}

if (tooBig.length === 0) {
  process.exit(0)
}

console.error(`
Commit blocked: ${tooBig.length} staged file(s) are over ${MAX_TOKENS} tokens (bytes / ${BYTES_PER_TOKEN}).

${formatList(tooBig)}

${SPLIT_HELP}
`)

process.exit(1)
