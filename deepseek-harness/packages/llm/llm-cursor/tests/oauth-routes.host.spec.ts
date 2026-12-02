/**
 * The Settings → Models sign-in routes (`/dsh-llm-cursor/oauth/*`) over a real
 * WebServer, browser Connection and launch-token authentication booted through
 * the vendored Loader: the web server's `required` policy runs the Host/Origin
 * fence and cookie check before the handler, and the handler admits only the
 * owner Peer.
 */

import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { request as httpRequest } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { afterEach, describe, expect, it } from 'vitest'
import { Context } from '@deepseek-ai/cordis'
import Loader from '@deepseek-ai/cordis-plugin-loader'
import Include from '@deepseek-ai/cordis-plugin-include'
import * as Connection from '@deepseek-ai/dsh-client-connection'
import * as Token from '@deepseek-ai/dsh-host-authentication-token'
import { BrowserAuth } from '@deepseek-ai/dsh-host-authentication-token/src/browser-auth.ts'
import LocalCredentials from '@deepseek-ai/dsh-credentials-local'
import HttpServer from '@deepseek-ai/dsh-host-webserver'
import LlmRuntime from '@deepseek-ai/dsh-llm'
import AuthorizationService from '@deepseek-ai/dsh-authorization'
import * as LlmCursor from '../src/index.ts'
import type { ModuleLoaderV2 } from '@deepseek-ai/cordis-plugin-loader'

declare module '@deepseek-ai/dsh-typert-protocol' {
  interface PrincipalMap {
    cursorOauthRouteTest: { readonly kind: 'cursor-oauth-route-test' }
  }
}

const ROUTE = '/dsh-llm-cursor/oauth'

/** A Loader module importer answering the given module names with source modules. */
function sourceModules(modules: ReadonlyMap<string, unknown>): ModuleLoaderV2 {
  return {
    version: 'v2',
    loadCache: new Map(),
    import: (specifier: string) => {
      if (!modules.has(specifier)) throw new Error(`unexpected Loader import: ${specifier}`)
      return Promise.resolve(modules.get(specifier))
    },
    register(): never { throw new Error('unexpected module hook registration') },
    getOrCreateModuleJob(): never { throw new Error('unexpected module job creation') },
    resolveSync(): never { throw new Error('unexpected synchronous module resolution') },
    load(): never { throw new Error('unexpected module load') },
  }
}

let root: string | undefined
let context: Context | undefined

afterEach(async () => {
  await context?.fiber.dispose()
  context = undefined
  if (root !== undefined) await rm(root, { recursive: true, force: true })
  root = undefined
})

async function boot(): Promise<{ ctx: Context; origin: string; cookie: string }> {
  root = await mkdtemp(join(tmpdir(), 'dsh-cursor-oauth-routes-'))
  const configPath = join(root, 'cordis.yml')
  await writeFile(configPath, [
    '- id: llm',
    "  name: 'test-llm-service'",
    "- name: '@deepseek-ai/dsh-credentials-local'",
    '  config:',
    `    path: ${JSON.stringify(join(root, '.credentials.yaml'))}`,
    '    watch: false',
    "- name: '@deepseek-ai/dsh-authorization'",
    "- name: '@deepseek-ai/dsh-host-webserver'",
    '  config:',
    "    host: '127.0.0.1'",
    '    port: 0',
    "- name: '@deepseek-ai/dsh-client-connection'",
    "- name: '@deepseek-ai/dsh-host-authentication-token'",
    '- id: llm-cursor',
    "  name: '@deepseek-ai/dsh-llm-cursor'",
    '',
  ].join('\n'))
  const ctx = new Context()
  context = ctx
  ctx.baseUrl = pathToFileURL(root).href + '/'
  await ctx.plugin(Loader)
  ctx.loader.builtins.include = Include
  ctx.loader.internal = sourceModules(new Map<string, unknown>([
    ['test-llm-service', LlmRuntime],
    ['@deepseek-ai/dsh-credentials-local', LocalCredentials],
    ['@deepseek-ai/dsh-authorization', AuthorizationService],
    ['@deepseek-ai/dsh-host-webserver', HttpServer],
    ['@deepseek-ai/dsh-client-connection', Connection],
    ['@deepseek-ai/dsh-host-authentication-token', Token],
    ['@deepseek-ai/dsh-llm-cursor', LlmCursor],
  ]))
  await ctx.loader.create({ name: 'cordis:include', config: { path: pathToFileURL(configPath).href } })
  await ctx.loader.await()
  const idle = [...ctx.loader.entries()].filter(entry => entry.fiber === undefined && !entry.disabled)
  expect(idle.map(entry => entry.options.name)).toEqual([])
  const origin = `http://127.0.0.1:${String(ctx.webServer.port)}`
  // `ctx` is the root this test created, so it is the context the token is minted on.
  const auth = await BrowserAuth.create(ctx, ctx.credentials, 30)
  const exchange = await fetch(auth.authenticatedUrl(origin), { redirect: 'manual' })
  const cookie = exchange.headers.get('set-cookie')?.split(';', 1)[0]
  if (cookie === undefined) throw new Error('the launch token did not mint a cookie')
  return { ctx, origin, cookie }
}

/** Raw request, so a test can send any Host/Origin/Fetch-Metadata header. */
function send(origin: string, method: string, path: string, headers: Record<string, string>): Promise<{ status: number; body: string }> {
  const url = new URL(path, origin)
  return new Promise((resolve, reject) => {
    const req = httpRequest({ host: url.hostname, port: url.port, method, path: url.pathname, headers }, (res) => {
      let body = ''
      res.setEncoding('utf8')
      res.on('data', (chunk: string) => { body += chunk })
      res.on('end', () => { resolve({ status: res.statusCode ?? 0, body }) })
    })
    req.on('error', reject)
    req.end(method === 'POST' ? JSON.stringify({ provider: 'cursor' }) : undefined)
  })
}

describe('llm-cursor OAuth routes behind the web server auth policy', () => {
  it('answers the owner and refuses missing cookies, foreign origins and cross-site requests', { timeout: 60_000 }, async () => {
    const { origin, cookie } = await boot()
    const happy = await send(origin, 'GET', `${ROUTE}/status`, { cookie })
    expect(happy.status).toBe(200)
    expect(JSON.parse(happy.body)).toHaveProperty('providers')

    expect((await send(origin, 'GET', `${ROUTE}/status`, {})).status).toBe(401)
    expect((await send(origin, 'POST', `${ROUTE}/logout`, { 'content-type': 'application/json', origin })).status).toBe(401)
    expect((await send(origin, 'POST', `${ROUTE}/logout`, { cookie, 'content-type': 'application/json', origin: 'https://evil.example' })).status).toBe(403)
    expect((await send(origin, 'GET', `${ROUTE}/status`, { cookie, host: 'evil.example' })).status).toBe(403)
    expect((await send(origin, 'GET', `${ROUTE}/status`, { cookie, 'sec-fetch-site': 'cross-site', 'sec-fetch-mode': 'cors' })).status).toBe(403)
    expect((await send(origin, 'POST', `${ROUTE}/login`, { cookie, 'content-type': 'application/json', 'sec-fetch-site': 'cross-site' })).status).toBe(403)
  })

  it('refuses an authenticated Peer that is not the owner', { timeout: 60_000 }, async () => {
    const { ctx, origin, cookie } = await boot()
    const guest = ctx.connection.createPeer({ principal: { kind: 'cursor-oauth-route-test' } })
    // Admit every request as the guest ahead of the browser Connection.
    ctx.on('webserver/authorize', () => ({ kind: 'allow', peer: guest }), true)
    expect((await send(origin, 'GET', `${ROUTE}/status`, { cookie })).status).toBe(403)
    expect((await send(origin, 'POST', `${ROUTE}/logout`, { cookie, 'content-type': 'application/json', origin })).status).toBe(403)
  })
})
