import type { AxiosError } from 'axios'

import type { Models } from '../models'

import {
  clearAuthTokens,
  getStoredAccessToken,
  getStoredRefreshToken,
} from '../../auth/token-storage'
import { refreshAccessToken } from '../client-fetch'
import { SERVER_URL } from '../server-url'

/**
 * The events a copilot turn streams, in the shape the server's SSE handler
 * writes (apps/server internal/mailagent/agent.go). `payload` carries the
 * bound conversation on "conversation" and a proposed action on "action".
 */
export type AgentStreamEvent = {
  type: 'conversation' | 'status' | 'tool' | 'message' | 'action' | 'error' | 'done'
  name?: string
  text?: string
  payload?: Models.AgentAction | { id: string } | unknown
}

/**
 * Trade the stored refresh token for a fresh pair using client-fetch's shared
 * single-flight refresh so concurrent API calls never race on token rotation.
 */
async function refreshedAccessToken(): Promise<string | null> {
  if (!getStoredRefreshToken()) return null
  try {
    return await refreshAccessToken()
  } catch (error) {
    // Only a refused refresh token ends the session; a network blip or a 502
    // leaves the user signed in (the stream then fails with its own message).
    if ((error as AxiosError).response?.status === 401) {
      clearAuthTokens()
      if (window.location.pathname !== '/sign-in') {
        window.location.assign('/sign-in')
      }
    }
    return null
  }
}

/**
 * Stream one copilot turn. Server-sent events need a POST with an
 * Authorization header, so this is a fetch with a ReadableStream — the axios
 * instance has no stream support and EventSource cannot send either. An
 * expired access token is refreshed once before giving up. Throws before the
 * stream opens (validation, auth); after it opens, failures arrive as `error`
 * events.
 */
export async function streamAgentChat(
  body: {
    conversation_id?: string
    email_account_id?: string
    mail_id?: string
    /** The persona the turn speaks as; absent means the built-in one. */
    agent_bot_id?: string
    /** The key of a skill invoked with a /command. */
    skill?: string
    message: string
  },
  onEvent: (event: AgentStreamEvent) => void,
  signal?: AbortSignal
): Promise<void> {
  const open = async (token: string) =>
    fetch(`${SERVER_URL}/v1/agent/chat`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify(body),
      signal,
    })

  let res = await open(getStoredAccessToken() ?? '')
  if (res.status === 401) {
    const token = await refreshedAccessToken()
    if (token) res = await open(token)
  }
  if (!res.ok || !res.body) {
    // The API's JSON envelope with the failure message, when there is one.
    let message = `The agent could not start (HTTP ${res.status})`
    try {
      const body = (await res.json()) as { message?: string }
      if (body.message) message = body.message
    } catch {
      // A non-JSON failure keeps the generic message.
    }
    throw new Error(message)
  }

  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  const emitBlock = (block: string) => {
    const lines = block.split('\n')
    let type = ''
    let data = ''
    for (const line of lines) {
      if (line.startsWith('event: ')) type = line.slice(7).trim()
      if (line.startsWith('data: ')) data = line.slice(6)
    }
    if (type === '' || data === '') return
    try {
      onEvent(JSON.parse(data) as AgentStreamEvent)
    } catch {
      // A malformed event is skipped; the stream carries on.
    }
  }

  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true }).replaceAll('\r\n', '\n')
      // SSE events are separated by a blank line.
      let boundary: number
      while ((boundary = buffer.indexOf('\n\n')) !== -1) {
        const block = buffer.slice(0, boundary)
        buffer = buffer.slice(boundary + 2)
        emitBlock(block)
      }
    }
    buffer += decoder.decode().replaceAll('\r\n', '\n')
    if (buffer.trim() !== '') emitBlock(buffer)
  } finally {
    reader.releaseLock()
  }
}
