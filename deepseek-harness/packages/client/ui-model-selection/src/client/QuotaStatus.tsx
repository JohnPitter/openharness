/**
 * Composer status-row quota readings for the staged provider, from the same
 * live probe as the sidebar chip and the inner quota ring:
 *
 * - `QuotaSummary` (`conversation.input.meterSummary`): the lead window as a
 *   compact labelled value after the context percentage (`0% weekly`).
 * - `QuotaDetail` (`conversation.input.meterDetail`): every window of the
 *   plan — label, percent used, request counts, and reset — as one section of
 *   the status-row popover.
 *
 * Both render nothing while the provider exposes no quota surface, the probe
 * is in flight, or the last probe failed.
 */

import type { ReactNode } from 'react'
import { Fragment, useSyncExternalStore } from 'react'
import type { AccountUsageView, AccountUsageWindowView } from '@deepseek-ai/dsh-api-session-controller/types'
import type { InjectFace, OwnerOf, PropsLocale } from '@deepseek-ai/dsh-client-ui-slots/client'
import { formatQuotaCount, formatResetWhen } from './usage-format.ts'
import { leadQuotaWindow, quotaChipSegment, useProviderQuota } from './usage-quota-live.ts'
import { quotaWindowLabel } from './usage-quota.tsx'
import type { QuotaRingInjected } from './usage-slots.ts'

// Only the owner share is read: the session seats of the runtime share stay unused.
export type QuotaSummaryProps =
  OwnerOf<'conversation.input.meterSummary'>
  & InjectFace<QuotaRingInjected>
  & PropsLocale<'model'>

export type QuotaDetailProps =
  OwnerOf<'conversation.input.meterDetail'>
  & InjectFace<QuotaRingInjected>
  & PropsLocale<'model'>

/** The staged provider's latest quota view, refreshed by the shared probe cache. */
function useStagedQuota({ directory, loadAccountUsage }: QuotaRingInjected): AccountUsageView | undefined {
  const directorySnap = useSyncExternalStore(
    listener => directory.subscribe(listener),
    () => directory.getSnapshot(),
  )
  return useProviderQuota(directorySnap.current?.provider, loadAccountUsage)
}

/**
 * Windows in reading order: shortest disclosed span first (5h before weekly
 * before monthly), then earliest reset.
 * @param quota - a loaded, supported view without an error.
 * @returns the ordered windows.
 */
export function orderedQuotaWindows(quota: AccountUsageView): AccountUsageWindowView[] {
  const span = (window: AccountUsageWindowView): number => window.windowMinutes ?? Number.POSITIVE_INFINITY
  const reset = (window: AccountUsageWindowView): number => window.resetsAt ?? Number.POSITIVE_INFINITY
  return [...quota.windows ?? []].sort((a, b) => span(a) - span(b) || reset(a) - reset(b))
}

/**
 * Render the lead window as a compact labelled value beside the context meter.
 * @param props - summary owner class plus the quota inject face.
 * @returns the reading, or nothing while unusable.
 */
export function QuotaSummary(props: QuotaSummaryProps): ReactNode {
  const { className, t } = props
  const quota = useStagedQuota(props)
  const lead = leadQuotaWindow(quota)
  if (lead === undefined) return null
  return <span className={className} data-quota-summary>{quotaChipSegment(lead, t)}</span>
}

/**
 * Render every quota window of the staged provider as a popover section.
 * @param props - the popover's section classes plus the quota inject face.
 * @returns the section, or nothing while unusable.
 */
export function QuotaDetail(props: QuotaDetailProps): ReactNode {
  const { classes, t } = props
  const quota = useStagedQuota(props)
  if (leadQuotaWindow(quota) === undefined || quota === undefined) return null
  const windows = orderedQuotaWindows(quota)
  return (
    <section className={classes.section} data-status-detail="quota">
      <div className={classes.title}>
        <span>{t('usage.planQuota')}</span>
        {quota.plan !== undefined && <span className={classes.titleValue}>{quota.plan}</span>}
      </div>
      <div className={classes.rule} aria-hidden />
      <dl className={classes.rows}>
        {windows.map((window) => {
          const reset = formatResetWhen(window.resetsAt)
          const notes = [
            // Request allotments also show the raw count; percent-only windows report limit 100.
            ...window.limit === 100 ? [] : [t('usage.quotaValue', {
              used: formatQuotaCount(window.used),
              limit: formatQuotaCount(window.limit),
            })],
            ...reset === undefined ? [] : [t('usage.quotaReset', { when: reset })],
          ]
          return (
            <Fragment key={window.id}>
              <dt>{quotaWindowLabel(window, t)}</dt>
              <dd>
                {t('usage.quotaPercent', { percent: String(window.percent) })}
                {notes.length > 0 && <span className={classes.note}>{notes.join(' · ')}</span>}
              </dd>
            </Fragment>
          )
        })}
      </dl>
    </section>
  )
}
