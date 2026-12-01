// @vitest-environment jsdom
/** Sign in HTTP client: routes resolve against the document base, not the origin root. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import {
  CURSOR_OAUTH_HTTP_PREFIX,
  fetchOauthStatus,
  logoutOauth,
  OAUTH_HTTP_PREFIX,
  startOauthLogin,
} from '../src/client/oauth-client.ts'

const piAi = {
  authPath: '/home/pi-ai-oauth.json',
  providers: [{ id: 'claude-code', name: 'Claude Code', loggedIn: false, methods: ['browser'] }],
}
const cursor = {
  authPath: CURSOR_OAUTH_HTTP_PREFIX,
  providers: [{ id: 'cursor', name: 'Cursor', loggedIn: false, methods: ['browser'] }],
}

let base: HTMLBaseElement
let calls: { url: string, init?: RequestInit }[]

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } })
}

function serve(routes: Record<string, () => Response>): void {
  vi.stubGlobal('fetch', vi.fn(async (input: string, init?: RequestInit) => {
    calls.push({ url: input, ...init === undefined ? {} : { init } })
    const route = routes[input]
    return route === undefined ? json({ error: 'not found' }, 404) : route()
  }))
}

beforeEach(() => {
  calls = []
  base = document.createElement('base')
  base.href = 'http://127.0.0.1:1234/secret/'
  document.head.append(base)
})

afterEach(() => {
  base.remove()
  vi.unstubAllGlobals()
})

it('keeps the host route prefixes the plugins register', () => {
  expect(OAUTH_HTTP_PREFIX).toBe('/dsh-llm-pi-ai/oauth')
  expect(CURSOR_OAUTH_HTTP_PREFIX).toBe('/dsh-llm-cursor/oauth')
})

it('reads status under the page path prefix the shell proxy serves', async () => {
  serve({
    'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/status': () => json(piAi),
    'http://127.0.0.1:1234/secret/dsh-llm-cursor/oauth/status': () => json(cursor),
  })
  await expect(fetchOauthStatus()).resolves.toEqual({
    authPath: piAi.authPath,
    providers: [...piAi.providers, ...cursor.providers],
  })
  expect(calls.map(call => call.url).sort()).toEqual([
    'http://127.0.0.1:1234/secret/dsh-llm-cursor/oauth/status',
    'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/status',
  ])
})

it('reads status at the origin root when the page is served there', async () => {
  base.href = 'https://remote.example/'
  serve({ 'https://remote.example/dsh-llm-cursor/oauth/status': () => json(cursor) })
  await expect(fetchOauthStatus()).resolves.toEqual({ authPath: cursor.authPath, providers: cursor.providers })
})

it('reports no status when neither host route answers', async () => {
  serve({ 'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/status': () => { throw new Error('offline') } })
  await expect(fetchOauthStatus()).resolves.toBeUndefined()
})

it('falls back to the pi-ai prefix as the auth path when no route names one', async () => {
  serve({ 'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/status': () => json({ providers: [] }) })
  await expect(fetchOauthStatus()).resolves.toEqual({ authPath: OAUTH_HTTP_PREFIX, providers: [] })
})

it('starts and ends a pi-ai sign in under the prefix', async () => {
  const started = { ...piAi, command: { kind: 'success', text: 'Finish signing in.', openUrl: 'https://claude.ai/x' } }
  serve({
    'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/login': () => json(started),
    'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/logout': () => json(piAi),
  })
  await expect(startOauthLogin('openai-codex', 'device_code')).resolves.toEqual(started)
  await expect(startOauthLogin('claude-code')).resolves.toEqual(started)
  await expect(logoutOauth('claude-code')).resolves.toEqual(piAi)
  expect(calls.map(call => [call.init?.method, call.init?.body])).toEqual([
    ['POST', JSON.stringify({ provider: 'openai-codex', method: 'device_code' })],
    ['POST', JSON.stringify({ provider: 'claude-code' })],
    ['POST', JSON.stringify({ provider: 'claude-code' })],
  ])
})

it('routes Cursor sign in to its own prefix', async () => {
  serve({
    'http://127.0.0.1:1234/secret/dsh-llm-cursor/oauth/login': () => json(cursor),
    'http://127.0.0.1:1234/secret/dsh-llm-cursor/oauth/logout': () => json(cursor),
  })
  await expect(startOauthLogin('cursor')).resolves.toEqual(cursor)
  await expect(logoutOauth('cursor')).resolves.toEqual(cursor)
})

it('surfaces the host error text of a failed request', async () => {
  serve({
    'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/login': () =>
      json({ ...piAi, command: { kind: 'error', text: 'port 1455 busy' } }, 400),
    'http://127.0.0.1:1234/secret/dsh-llm-cursor/oauth/login': () => json({ error: 'unknown provider' }, 400),
    'http://127.0.0.1:1234/secret/dsh-llm-cursor/oauth/logout': () => json({}, 500),
  })
  await expect(startOauthLogin('claude-code')).rejects.toThrow('port 1455 busy')
  await expect(startOauthLogin('cursor')).rejects.toThrow('unknown provider')
  await expect(logoutOauth('cursor')).rejects.toThrow('oauth HTTP 500')
})

it('rejects a reply that is not a JSON object', async () => {
  serve({ 'http://127.0.0.1:1234/secret/dsh-llm-pi-ai/oauth/logout': () => json(null) })
  await expect(logoutOauth('claude-code')).rejects.toThrow('oauth: empty response')
})

it('keeps the absolute host route outside a document', async () => {
  serve({ '/dsh-llm-pi-ai/oauth/logout': () => json(piAi) })
  vi.stubGlobal('document', undefined)
  await expect(logoutOauth('claude-code')).resolves.toEqual(piAi)
  expect(calls[0]!.url).toBe('/dsh-llm-pi-ai/oauth/logout')
})
