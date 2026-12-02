/**
 * Settings → Status: Host-local daily token history only.
 */

import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import type { UsageBuckets, UsageDayView, UsagePanelView } from '@deepseek-ai/dsh-api-session-controller/types'
import { Button, IconRefreshOutlineRegular } from '@deepseek-ai/dsh-client-ui-primitives/client'
import type { InjectFace, PropsLocale } from '@deepseek-ai/dsh-client-ui-slots/client'
import { formatTokens } from './usage-format.ts'
import type { UsageApi } from './usage-slots.ts'
import css from './UsagesSection.module.css'

/** Injected dependencies of {@link UsagesSection}. */
export interface UsagesSectionInjected {
  /** Host read used to load the local usage panel. */
  api: Pick<UsageApi, 'panel'>
}

export type UsagesSectionProps =
  Partial<InjectFace<UsagesSectionInjected>>
  & Partial<PropsLocale<'model'>>

const emptyBuckets = (): UsageBuckets => ({
  requests: 0,
  inputTokens: 0,
  outputTokens: 0,
  cacheReadTokens: 0,
  cacheWriteTokens: 0,
})

/** Billed tokens in one panel row. */
function panelTokens(buckets: UsageBuckets): number {
  return buckets.inputTokens + buckets.outputTokens + buckets.cacheReadTokens + buckets.cacheWriteTokens
}

function pad2(value: number): string {
  return value < 10 ? `0${String(value)}` : String(value)
}

/** Local calendar day `YYYY-MM-DD`. */
function localIsoDate(time = Date.now()): string {
  const date = new Date(time)
  return `${String(date.getFullYear())}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`
}

function addIsoDays(iso: string, delta: number): string {
  const [year = 0, month = 1, day = 1] = iso.split('-').map(part => Number(part))
  return localIsoDate(new Date(year, month - 1, day + delta).getTime())
}

/** Last `count` local calendar days, oldest first, filling missing host days with zeros. */
function fillRecentDays(days: readonly UsageDayView[], count: number, today: string): UsageDayView[] {
  const byDate = new Map(days.map(day => [day.date, day]))
  const filled: UsageDayView[] = []
  for (let offset = count - 1; offset >= 0; offset -= 1) {
    const date = addIsoDays(today, -offset)
    filled.push(byDate.get(date) ?? { date, ...emptyBuckets() })
  }
  return filled
}

function sumDays(days: readonly UsageDayView[], fromDate: string): UsageBuckets {
  return days.reduce<UsageBuckets>((totals, day) => {
    if (day.date < fromDate) return totals
    return {
      requests: totals.requests + day.requests,
      inputTokens: totals.inputTokens + day.inputTokens,
      outputTokens: totals.outputTokens + day.outputTokens,
      cacheReadTokens: totals.cacheReadTokens + day.cacheReadTokens,
      cacheWriteTokens: totals.cacheWriteTokens + day.cacheWriteTokens,
    }
  }, emptyBuckets())
}

async function loadPanel(api: Pick<UsageApi, 'panel'>): Promise<UsagePanelView> {
  const response = await api.panel()
  if (!response.ok) throw new Error(response.error)
  return response.value
}

function dayLabel(iso: string): string {
  const [, month, day] = iso.split('-')
  return `${day}/${month}`
}

/**
 * Render the Status settings section.
 * @param props - inject face + locale seat.
 */
export function UsagesSection(props: UsagesSectionProps): ReactNode {
  const api = props.api
  const t = props.t
  const [panel, setPanel] = useState<UsagePanelView | 'loading' | 'idle'>('idle')
  const [error, setError] = useState<string | undefined>(undefined)

  const refresh = useCallback(() => {
    if (api === undefined || t === undefined) return
    let cancelled = false
    setPanel('loading')
    setError(undefined)
    void loadPanel(api).then(
      (nextPanel) => {
        if (cancelled) return
        setPanel(nextPanel)
      },
      (err: unknown) => {
        if (cancelled) return
        setPanel({ days: [], models: [], totals: emptyBuckets() })
        setError(err instanceof Error ? err.message : String(err))
      },
    )
    return () => { cancelled = true }
  }, [api, t])

  useEffect(() => {
    const cancel = refresh()
    return () => { cancel?.() }
  }, [refresh])

  const today = localIsoDate()
  const weekFrom = addIsoDays(today, -6)
  const recentDays = useMemo(
    () => panel === 'loading' || panel === 'idle' ? [] : fillRecentDays(panel.days, 14, today),
    [panel, today],
  )
  const peakTokens = recentDays.reduce((peak, day) => Math.max(peak, panelTokens(day)), 0)

  if (api === undefined || t === undefined) return null

  const loading = panel === 'loading' || panel === 'idle'
  const view = panel === 'loading' || panel === 'idle' ? undefined : panel
  const todayBuckets = view === undefined ? emptyBuckets() : (view.days.find(day => day.date === today) ?? emptyBuckets())
  const weekBuckets = view === undefined ? emptyBuckets() : sumDays(view.days, weekFrom)
  const allBuckets = view === undefined ? emptyBuckets() : view.totals

  return (
    <div className={css.section}>
      <div className={css.header}>
        <div className={css.heading}>
          <h2 className={css.title}>{t('usages.title')}</h2>
          <p className={css.intro}>{t('usages.intro')}</p>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          icon={<IconRefreshOutlineRegular size={14} />}
          disabled={loading}
          onClick={() => { refresh() }}
        >
          {t('usages.refresh')}
        </Button>
      </div>

      {error !== undefined && (
        <p className={css.error} role="alert">{error}</p>
      )}

      {loading ? (
        <p className={css.hint}>{t('usages.loading')}</p>
      ) : (
        <>
          <ul className={css.stats}>
            <li className={css.stat}>
              <span className={css.statLabel}>{t('usages.today')}</span>
              <strong className={css.statValue}>{formatTokens(panelTokens(todayBuckets))}</strong>
              <span className={css.statMeta}>{t('usages.requests', { count: String(todayBuckets.requests) })}</span>
            </li>
            <li className={css.stat}>
              <span className={css.statLabel}>{t('usages.week')}</span>
              <strong className={css.statValue}>{formatTokens(panelTokens(weekBuckets))}</strong>
              <span className={css.statMeta}>{t('usages.requests', { count: String(weekBuckets.requests) })}</span>
            </li>
            <li className={css.stat}>
              <span className={css.statLabel}>{t('usages.all')}</span>
              <strong className={css.statValue}>{formatTokens(panelTokens(allBuckets))}</strong>
              <span className={css.statMeta}>{t('usages.requests', { count: String(allBuckets.requests) })}</span>
            </li>
          </ul>

          <section className={css.block}>
            <h3 className={css.blockTitle}>{t('usages.byDay')}</h3>
            {view !== undefined && panelTokens(view.totals) === 0 && view.totals.requests === 0 ? (
              <p className={css.hint}>{t('usages.emptyHistory')}</p>
            ) : (
              <ol className={css.bars} aria-label={t('usages.byDay')}>
                {recentDays.map((day) => {
                  const tokens = panelTokens(day)
                  const height = peakTokens === 0 ? 0 : Math.max(tokens === 0 ? 0 : 8, Math.round(tokens / peakTokens * 96))
                  return (
                    <li key={day.date} className={css.barCol} title={`${day.date} · ${formatTokens(tokens)}`}>
                      <span className={css.bar} style={{ height: `${String(height)}px` }} />
                      <span className={css.barLabel}>{dayLabel(day.date)}</span>
                    </li>
                  )
                })}
              </ol>
            )}
          </section>

          <section className={css.block}>
            <h3 className={css.blockTitle}>{t('usages.models')}</h3>
            {view === undefined || view.models.length === 0 ? (
              <p className={css.hint}>{t('usages.emptyHistory')}</p>
            ) : (
              <ol className={css.models} aria-label={t('usages.models')}>
                {view.models.map(model => (
                  <li key={`${model.provider}/${model.model}`} className={css.modelRow}>
                    <div className={css.modelHead}>
                      <span className={css.modelName}>{model.model}</span>
                      <span className={css.providerId}>{model.provider}</span>
                    </div>
                    <dl className={css.modelStats}>
                      <div className={css.row}>
                        <dt>{t('usages.tokensLabel')}</dt>
                        <dd>{formatTokens(panelTokens(model))}</dd>
                      </div>
                      <div className={css.row}>
                        <dt>{t('usages.input')}</dt>
                        <dd>{formatTokens(model.inputTokens + model.cacheReadTokens + model.cacheWriteTokens)}</dd>
                      </div>
                      <div className={css.row}>
                        <dt>{t('usages.output')}</dt>
                        <dd>{formatTokens(model.outputTokens)}</dd>
                      </div>
                      <div className={css.row}>
                        <dt>{t('usages.requestsLabel')}</dt>
                        <dd>{String(model.requests)}</dd>
                      </div>
                    </dl>
                  </li>
                ))}
              </ol>
            )}
          </section>
        </>
      )}
    </div>
  )
}
