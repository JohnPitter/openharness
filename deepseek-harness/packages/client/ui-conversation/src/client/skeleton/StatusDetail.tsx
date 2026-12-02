/**
 * OpenHarness: the composer status row (statistics pills, context meter, quota
 * reading) as one hover and keyboard-focus target. Resting on any part of the
 * row for 200ms shows a single popover with every reading at once: the
 * Context section owned here, then the `conversation.input.meterDetail`
 * sections (account quota, session statistics).
 *
 * The popover is a `role="tooltip"` surface that ignores the pointer, so it
 * never takes a click from the pills or the meter. Any press or click inside
 * the row dismisses it until the pointer leaves (the row's own dialogs and
 * panels take over), as does Escape. An open row control
 * (`aria-expanded="true"`) keeps it closed. Over a reading whose text an
 * ellipsis cuts off, the reading's own full-text tooltip shows instead, so the
 * two bubbles never stack above the row. Touch input never shows it; keyboard
 * focus entering the row does. The popover repeats readings that stay
 * reachable without it (each control's accessible name and dialog, the visible
 * quota summary), so the row adds no accessibility-tree node of its own.
 */

import { useCallback, useEffect, useId, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import type { UseProjection } from '@deepseek-ai/dsh-api-session-controller/client'
// Type-only: the `contextPressure` projection key merge.
import type {} from '@deepseek-ai/dsh-token-meter/client'
import { pointerModality } from '@deepseek-ai/dsh-client-ui-primitives/client'
import type { ComposerBarProps, MeterDetailClasses } from '../contract/slots.ts'
import { contextOccupancy } from '../context-occupancy.ts'
import { formatTokens } from './ContextMeter.tsx'
import css from './StatusDetail.module.css'

/** Hover dwell before the popover shows; matches the dock readings' tooltips. */
export const STATUS_DETAIL_DELAY_MS = 200

/** The section skin handed to every `conversation.input.meterDetail` occupant. */
export const meterDetailClasses: MeterDetailClasses = {
  section: css.section ?? '',
  title: css.title ?? '',
  titleValue: css.titleValue ?? '',
  rule: css.rule ?? '',
  rows: css.rows ?? '',
  note: css.note ?? '',
}

/** The Context section: occupancy percent, a bar, and ~used / window tokens. */
export function ContextDetailSection({ useProjection, t }: {
  useProjection: UseProjection
  t: ComposerBarProps['t']
}): ReactNode {
  const context = contextOccupancy(useProjection('contextPressure'))
  if (context === null) return null
  return (
    <section className={css.section} data-status-detail="context">
      <div className={css.title}>
        <span>{t('statusDetail.context')}</span>
        <span className={css.titleValue}>{`${context.percent}%`}</span>
      </div>
      <div className={css.rule} aria-hidden />
      <div className={css.bar} aria-hidden>
        <div className={css.barFill} style={{ width: `${context.percent}%` }} />
      </div>
      <dl className={css.rows}>
        <dt>{t('statusDetail.contextUsed')}</dt>
        {/* `~`: usedTokens prefers the heuristically repriced projectedTokens. */}
        <dd>{`~${formatTokens(context.usedTokens, t)} / ${formatTokens(context.contextWindow, t)}`}</dd>
      </dl>
    </section>
  )
}

/**
 * Whether the row reading holding `node` is cut off by an ellipsis: that
 * reading (a direct child of the row) or an element inside it overflows
 * horizontally. Such readings show their own full-text tooltip.
 * @param row - the status row element.
 * @param node - the hovered or focused node inside the row.
 * @returns true while that reading is clipped.
 */
function clippedReading(row: HTMLElement, node: EventTarget | null): boolean {
  if (!(node instanceof Element) || node === row || !row.contains(node)) return false
  let reading: Element = node
  while (reading.parentElement !== null && reading.parentElement !== row) reading = reading.parentElement
  return [reading, ...reading.querySelectorAll('*')]
    .some(el => el instanceof HTMLElement && el.scrollWidth > el.clientWidth)
}

export interface StatusRowProps {
  /** The dock row's own class; the row keeps its layout, this component only adds behavior. */
  className: string | undefined
  useProjection: UseProjection
  t: ComposerBarProps['t']
  /** The owning bar's application-document portal, which holds the popover. */
  Portal: ReturnType<ComposerBarProps['useDocumentPortal']>
  /** The `conversation.input.meterDetail` sections, rendered only while the popover shows. */
  renderDetail: () => ReactNode
  /** The row's readings: statistics pills, context meter, quota summary. */
  children: ReactNode
}

/**
 * Render the dock row with its combined status popover.
 * @param props - row class, projection seat, locale seat, portal, section renderer, and row content.
 * @returns the row element plus the popover while shown.
 */
export function StatusRow({ className, useProjection, t, Portal, renderDetail, children }: StatusRowProps) {
  const [open, setOpen] = useState(false)
  const [suppressed, setSuppressed] = useState(false)
  const rowRef = useRef<HTMLDivElement | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  // Hover and focus are independent triggers: the popover hides only after both clear.
  const triggers = useRef({ hover: false, focus: false })
  // Set by a press, click, or Escape inside the row; cleared when the pointer or focus leaves.
  const held = useRef(false)
  const id = useId()
  const anchorName = `--dsh-status-row-${id.replace(/[^\w-]/g, '')}`

  const cancel = useCallback(() => {
    if (timer.current === null) return
    clearTimeout(timer.current)
    timer.current = null
  }, [])
  useEffect(() => cancel, [cancel])

  const show = (): void => {
    cancel()
    if (held.current) return
    timer.current = setTimeout(() => {
      timer.current = null
      // A row control with an open dialog or panel already owns the space above the row.
      if (held.current || rowRef.current?.querySelector('[aria-expanded="true"]') != null) return
      setOpen(true)
    }, STATUS_DETAIL_DELAY_MS)
  }
  const hide = (): void => {
    cancel()
    if (!triggers.current.hover && !triggers.current.focus) setOpen(false)
  }
  const dismiss = (): void => {
    cancel()
    held.current = true
    setOpen(false)
  }

  useEffect(() => {
    if (!open) return
    const onKeyDown = (event: KeyboardEvent): void => {
      if (event.key !== 'Escape') return
      held.current = true
      setOpen(false)
    }
    document.addEventListener('keydown', onKeyDown, true)
    return () => { document.removeEventListener('keydown', onKeyDown, true) }
  }, [open])

  const visible = open && !suppressed
  return (
    <div
      ref={rowRef}
      className={className}
      style={{ anchorName }}
      data-composer-dock
      data-status-row
      onPointerEnter={(e) => {
        if (e.pointerType === 'touch') return
        if (e.pointerType === 'mouse' && !window.matchMedia('(any-hover: hover)').matches) return
        triggers.current.hover = true
        held.current = false
        show()
      }}
      onPointerOver={(e) => { setSuppressed(clippedReading(e.currentTarget, e.target)) }}
      onPointerLeave={() => {
        triggers.current.hover = false
        held.current = false
        hide()
      }}
      onPointerDown={dismiss}
      onClick={dismiss}
      onFocus={(e) => {
        if (pointerModality()) return
        setSuppressed(clippedReading(e.currentTarget, e.target))
        triggers.current.focus = true
        show()
      }}
      onBlur={(e) => {
        if (e.relatedTarget instanceof Node && e.currentTarget.contains(e.relatedTarget)) return
        triggers.current.focus = false
        if (!triggers.current.hover) held.current = false
        hide()
      }}
    >
      {children}
      {visible && (
        <Portal>
          <div className={css.popover} style={{ positionAnchor: anchorName }} role="tooltip" data-status-detail-popover>
            <ContextDetailSection useProjection={useProjection} t={t} />
            {renderDetail()}
          </div>
        </Portal>
      )}
    </div>
  )
}
