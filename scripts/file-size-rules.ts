/// <reference types="bun" />

/**
 * Rules shared by the file-size checks: the pre-commit hook
 * (check-file-size.ts, staged files) and the on-demand command
 * (check-file-size-all.ts, the working tree). Edit limits and skipped paths
 * here so both checks stay in step.
 */

export const MAX_TOKENS = 5000

export const BYTES_PER_TOKEN = 4

const IGNORED_PATHS = [
  /(^|\/)(bun\.lockb?|package-lock\.json|pnpm-lock\.yaml|yarn\.lock|Cargo\.lock|uv\.lock|poetry\.lock|go\.sum)$/,
  /\.lock$/,
  /(^|\/)(generated|__generated__|cassettes|patches|node_modules|dist|\.agents)\//,
  /\.(generated|gen|min)\.[a-z]+$/,
  /\.(snap|svg|map|pdf|docx|png|jpe?g|gif|webp|ico|icns|mp4|mov|woff2?|ttf|otf|zip|gz)$/i,
  /(^|\/)(CHANGELOG|LICENSE|ISSUES|REPORT|THIRD_PARTY_NOTICES)\.md$/,
  /(^|\/)(design|graft)\//,
]

export const isIgnored = (file: string) => IGNORED_PATHS.some((pattern) => pattern.test(file))

export const git = (args: string[]) =>
  Bun.spawnSync(['git', ...args], { stderr: 'pipe', stdout: 'pipe' })

/** NUL-separated git output (from a `-z` command) as a list of paths. */
export const gitPaths = (args: string[]) => git(args).stdout.toString().split('\0').filter(Boolean)

export const toTokens = (bytes: number) => Math.ceil(bytes / BYTES_PER_TOKEN)

/** Tokens of a git object such as ":file" or "HEAD:file"; 0 when it is missing. */
export const tokensOf = (object: string) => {
  const result = git(['cat-file', '-s', object])

  return result.exitCode === 0 ? toTokens(Number(result.stdout.toString())) : 0
}

/** True when the file was within the limit before this change (in HEAD and, mid-merge, MERGE_HEAD). */
export const wasWithinLimit = (file: string) =>
  tokensOf(`HEAD:${file}`) <= MAX_TOKENS && tokensOf(`MERGE_HEAD:${file}`) <= MAX_TOKENS

export const formatList = (files: { file: string; tokens: number }[]) =>
  files.map(({ file, tokens }) => `  - ${file} (~${tokens} tokens)`).join('\n')

export const SPLIT_HELP = `Big files are hard for agents to read and edit. Split each one:

  1. Read the file. Find 2-4 parts that each do one job
     (for example: types, helpers, one feature, one route group).
  2. Create a new file next to it for each part. Name it for its job,
     for example "chat-prompt-tools.ts". Do not use "part2" or "utils".
  3. Move the code to the new files. Do not rewrite it.
  4. Keep the old file as the entry point. Import from the new files and
     re-export only what other files already import, so callers do not change.
  5. Tests, MDX, and Markdown: split by describe block or by heading into
     files of the same kind.
  6. Run "bun x tsc --noEmit" and "bun test" for the touched package.
  7. Run "git add" on the new files and the old file. Commit again.

Do not bypass this check with "--no-verify". If a file is not agent-written
(codegen, fixtures, data), add its path to IGNORED_PATHS in
scripts/file-size-rules.ts.`
