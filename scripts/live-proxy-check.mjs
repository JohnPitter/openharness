#!/usr/bin/env node
// Boot a staged dsh-runtime on a throwaway DSH_HOME and run the live proxy
// tests (internal/harnessproxy TestLive*, internal/remote TestLive*) against it.
//
//   node scripts/live-proxy-check.mjs [--runtime dsh-runtime]
//
// The launch URL is handed to `go test` through OPENHARNESS_LIVE_HARNESS_URL
// and never printed. The real %LOCALAPPDATA%\openharness is never touched.
import { spawn, spawnSync } from 'node:child_process'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const repo = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const { values } = parseArgs({ options: { runtime: { type: 'string', default: join(repo, 'dsh-runtime') } } })
const runtime = resolve(values.runtime)
const home = await mkdtemp(join(tmpdir(), 'openharness-live-proxy-'))
const child = spawn(process.execPath, [join(runtime, 'lib', 'bin.js'), 'web', '--no-open', '--host', '127.0.0.1', '--port', '0'], {
  cwd: runtime, env: { ...process.env, DSH_HOME: home }, stdio: ['ignore', 'pipe', 'pipe'],
})
child.stderr.resume()
let status = 1
try {
  const url = await new Promise((ok, fail) => {
    let out = ''
    const timer = setTimeout(() => fail(new Error('dsh web did not print its URL within 120s')), 120_000)
    child.stdout.on('data', (chunk) => {
      out += chunk.toString()
      const match = /dsh web: (http:\/\/\S+)/.exec(out)
      if (match) { clearTimeout(timer); ok(match[1]) }
    })
    child.once('exit', (code) => fail(new Error(`dsh web exited with ${String(code)}`)))
  })
  console.log('live-proxy-check: harness is up on a throwaway DSH_HOME')
  const run = spawnSync('go', ['test', '-count=1', '-v', '-run', 'TestLive', './internal/harnessproxy/', './internal/remote/'], {
    cwd: repo, stdio: 'inherit', timeout: 300_000, env: { ...process.env, OPENHARNESS_LIVE_HARNESS_URL: url },
  })
  status = run.status ?? 1
} finally {
  child.kill()
  await new Promise((r) => setTimeout(r, 1000))
  await rm(home, { recursive: true, force: true, maxRetries: 5 })
}
process.exit(status)
