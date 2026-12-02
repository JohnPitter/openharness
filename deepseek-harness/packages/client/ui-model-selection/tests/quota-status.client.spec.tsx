// @vitest-environment jsdom
/** Composer status-row quota readings: the compact lead-window summary and the popover section. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import type { AccountUsageView } from '@deepseek-ai/dsh-api-session-controller/types'
import type { ModelDirectoryState } from '../src/client/directory.ts'
import type { QuotaDetailProps, QuotaSummaryProps } from '../src/client/QuotaStatus.tsx'
import { orderedQuotaWindows, QuotaDetail, QuotaSummary } from '../src/client/QuotaStatus.tsx'
import { en, pt } from '../src/client/locales.ts'

afterEach(cleanup)

const CLASSES = { section: 'section', title: 'title', titleValue: 'value', rule: 'rule', rows: 'rows', note: 'note' }

const DIRECTORY: ModelDirectoryState = {
  current: { provider: 'openai-codex', model: 'gpt-5.5' },
  routable: true,
  currentMetering: 'requests',
  groups: [{ id: 'openai-codex', name: 'Codex', models: [{ id: 'gpt-5.5', name: 'GPT-5.5' }] }],
  failures: [],
  status: 'ready',
  pending: null,
  error: null,
}

const HOUR = 3_600

/** A Codex-style plan: a 5-hour window and a weekly window, both percent-only. */
function codexQuota(now = Math.floor(Date.now() / 1000)): AccountUsageView {
  return {
    supported: true,
    plan: 'Plus',
    windows: [
      { id: 'weekly', used: 0, limit: 100, percent: 0, windowMinutes: 10_080, resetsAt: now + 6 * 24 * HOUR },
      { id: 'rate', used: 12, limit: 100, percent: 12, windowMinutes: 300, resetsAt: now + 3 * HOUR },
    ],
  }
}

function translator(dictionary: Record<string, string>): QuotaSummaryProps['t'] {
  return (key: string, vars?: Record<string, unknown>): string => {
    let text = dictionary[key] ?? key
    for (const [name, value] of Object.entries(vars ?? {})) text = text.replaceAll(`{${name}}`, String(value))
    return text
  }
}

function inject(quota: AccountUsageView | Promise<AccountUsageView>, dictionary: Record<string, string> = en) {
  const loadAccountUsage = vi.fn(() => Promise.resolve(quota))
  return {
    directory: { getSnapshot: () => DIRECTORY, subscribe: () => () => {} },
    loadAccountUsage,
    t: translator(dictionary),
  }
}

function summary(quota: AccountUsageView, dictionary?: Record<string, string>) {
  const props: QuotaSummaryProps = { ...inject(quota, dictionary), className: 'reading' }
  return render(<QuotaSummary {...props} />)
}

function detail(quota: AccountUsageView, dictionary?: Record<string, string>) {
  const face = inject(quota, dictionary)
  const props: QuotaDetailProps = { ...face, classes: CLASSES }
  return { view: render(<QuotaDetail {...props} />), loadAccountUsage: face.loadAccountUsage }
}

describe('QuotaSummary', () => {
  it('shows the lead window as a compact labelled value in the owner style', async () => {
    summary(codexQuota())
    const reading = await screen.findByText(en['usage.quotaChipRate'].replace('{percent}', '12').replace('{hours}', '5'))
    expect(reading.className).toBe('reading')
  })

  it('reads in the active locale, like the sidebar chip', async () => {
    summary({ supported: true, windows: [{ id: 'weekly', used: 0, limit: 100, percent: 0 }] }, pt)
    expect(await screen.findByText('0% semanal')).toBeTruthy()
  })

  it('renders nothing without a usable quota', async () => {
    const view = summary({ supported: false })
    await Promise.resolve()
    expect(view.container.textContent).toBe('')
    view.unmount()
    const failed = summary({ supported: true, error: 'HTTP 401' })
    await Promise.resolve()
    expect(failed.container.textContent).toBe('')
  })
})

describe('QuotaDetail', () => {
  it('lists every window, shortest first, with percent used and reset', async () => {
    const { view, loadAccountUsage } = detail(codexQuota())
    const section = await vi.waitFor(() => {
      const found = view.container.querySelector('[data-status-detail="quota"]')
      if (found === null) throw new Error('quota section not rendered yet')
      return found
    })
    expect(loadAccountUsage).toHaveBeenCalledWith('openai-codex', expect.any(AbortSignal))
    expect(section.className).toBe('section')
    expect(section.querySelector('.title')?.textContent).toBe(`${en['usage.planQuota']}Plus`)
    expect([...section.querySelectorAll('dt')].map(cell => cell.textContent)).toEqual([
      en['usage.quotaRate'].replace('{hours}', '5'), en['usage.quotaWeekly'],
    ])
    expect([...section.querySelectorAll('dd')].map(cell => cell.textContent)).toEqual([
      `12%${en['usage.quotaReset'].replace('{when}', '3h')}`,
      `0%${en['usage.quotaReset'].replace('{when}', '6d')}`,
    ])
  })

  it('adds the request count of a request allotment and omits a missing reset', async () => {
    const { view } = detail({
      supported: true,
      windows: [{ id: 'requests', used: 70, limit: 200, percent: 35, windowMinutes: 300 }],
    })
    await vi.waitFor(() => { expect(view.container.querySelector('dd')).not.toBeNull() })
    expect(view.container.querySelector('dd')?.textContent).toBe('35%70 / 200')
    expect(view.container.querySelector('.value')).toBeNull()
  })

  it('renders nothing while the provider exposes no quota surface or the probe failed', async () => {
    const unsupported = detail({ supported: false }).view
    const failed = detail({ supported: true, error: 'HTTP 401' }).view
    const empty = detail({ supported: true, windows: [] }).view
    await Promise.resolve()
    for (const view of [unsupported, failed, empty]) expect(view.container.textContent).toBe('')
  })

  it('orders windows by span, then by reset', () => {
    const windows = orderedQuotaWindows({
      supported: true,
      windows: [
        { id: 'monthly', used: 1, limit: 100, percent: 1, resetsAt: 50 },
        { id: 'weekly', used: 1, limit: 100, percent: 1, resetsAt: 10 },
        { id: 'rate', used: 1, limit: 100, percent: 1, windowMinutes: 300 },
      ],
    })
    expect(windows.map(window => window.id)).toEqual(['rate', 'weekly', 'monthly'])
    expect(orderedQuotaWindows({ supported: true })).toEqual([])
  })
})
