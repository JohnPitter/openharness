// @vitest-environment jsdom
/** The composer status row: one hover/focus popover with context, quota, and session readings. */

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render } from '@testing-library/react'
import { makeTranslate } from '@deepseek-ai/dsh-client-test-runtime'
import { createDocumentPortal } from '@deepseek-ai/dsh-client-ui-renderer/src/client/document-portal.tsx'
import { en as commonEn } from '@deepseek-ai/dsh-client-locale/src/locales/index.ts'
import type { ContextMeterProps } from '../src/client/skeleton/ContextMeter.tsx'
import {
  ContextDetailSection, meterDetailClasses, STATUS_DETAIL_DELAY_MS, StatusRow, type StatusRowProps,
} from '../src/client/skeleton/StatusDetail.tsx'
import { en, pt } from '../src/client/locales.ts'

const Portal = createDocumentPortal(document)
const t = makeTranslate(en, commonEn) as ContextMeterProps['t']

function projections(values: Record<string, unknown>): StatusRowProps['useProjection'] {
  return (key: string) => values[key]
}

const PRESSURE = { contextPressure: { pressureTokens: 23_000, contextWindow: 512_000 } }

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(any-hover: hover)', media: query }))
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function row(options: {
  values?: Record<string, unknown>
  renderDetail?: () => React.ReactNode
  children?: React.ReactNode
} = {}) {
  const renderDetail = vi.fn(options.renderDetail ?? (() => (
    <section className={meterDetailClasses.section} data-testid="quota">plan quota</section>
  )))
  const view = render(
    <StatusRow
      className="dock"
      useProjection={projections(options.values ?? PRESSURE)}
      t={t}
      Portal={Portal}
      renderDetail={renderDetail}
    >
      {options.children ?? (
        <>
          <button type="button" aria-expanded={false}>pill</button>
          <span>meter</span>
        </>
      )}
    </StatusRow>,
  )
  const target = view.container.querySelector<HTMLElement>('[data-status-row]')!
  return { view, target, renderDetail }
}

function hover(target: HTMLElement, pointerType = 'mouse'): void {
  fireEvent.pointerEnter(target, { pointerType })
  act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS) })
}

function popover(): HTMLElement | null {
  return document.querySelector<HTMLElement>('[data-status-detail-popover]')
}

describe('StatusRow', () => {
  it('shows context and every contributed section together on hover anywhere in the row', () => {
    const { view, target, renderDetail } = row()
    // Sections mount only while the popover shows.
    expect(renderDetail).not.toHaveBeenCalled()
    fireEvent.pointerEnter(target, { pointerType: 'mouse' })
    act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS - 1) })
    expect(popover()).toBeNull()
    act(() => { vi.advanceTimersByTime(1) })
    const shown = popover()!
    expect(shown.getAttribute('role')).toBe('tooltip')
    // Portaled out of the composer, so the dock's clipping cannot crop it.
    expect(view.container.contains(shown)).toBe(false)
    expect(shown.querySelector('[data-status-detail="context"]')?.textContent)
      .toBe(`${en['statusDetail.context']}4%${en['statusDetail.contextUsed']}~23K / 512K`)
    expect(shown.textContent).toContain('plan quota')
    fireEvent.pointerLeave(target, { pointerType: 'mouse' })
    expect(popover()).toBeNull()
  })

  it('yields to the row controls: a press or click dismisses it until the pointer leaves', () => {
    const { view, target } = row()
    hover(target)
    expect(popover()).not.toBeNull()
    const pill = view.getByRole('button', { name: 'pill' })
    fireEvent.pointerDown(pill)
    expect(popover()).toBeNull()
    // Still inside the row: moving over another reading does not bring it back.
    fireEvent.pointerEnter(view.getByText('meter'), { pointerType: 'mouse', relatedTarget: pill })
    act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS) })
    expect(popover()).toBeNull()
    fireEvent.pointerLeave(target, { pointerType: 'mouse' })
    hover(target)
    expect(popover()).not.toBeNull()
    fireEvent.click(view.getByRole('button', { name: 'pill' }))
    expect(popover()).toBeNull()
  })

  it('stays closed while a row control has its dialog open', () => {
    const { target } = row({ children: <button type="button" aria-expanded>open pill</button> })
    hover(target)
    expect(popover()).toBeNull()
  })

  it('leaves a reading cut off by an ellipsis to its own full-text tooltip', () => {
    const { view, target } = row({
      children: (
        <>
          <span data-testid="pill"><span data-testid="label">1 turns 1 steps · 20 tok/s</span></span>
          <span data-testid="meter">4%</span>
        </>
      ),
    })
    const label = view.getByTestId('label')
    Object.defineProperty(label, 'scrollWidth', { configurable: true, value: 120 })
    Object.defineProperty(label, 'clientWidth', { configurable: true, value: 60 })
    hover(target)
    fireEvent.pointerOver(label, { pointerType: 'mouse' })
    expect(popover()).toBeNull()
    fireEvent.pointerOver(view.getByTestId('meter'), { pointerType: 'mouse' })
    expect(popover()).not.toBeNull()
    // The row's own surface between readings is not a reading.
    fireEvent.pointerOver(target, { pointerType: 'mouse' })
    expect(popover()).not.toBeNull()
  })

  it('ignores touch and hover-less pointers', () => {
    const { target } = row()
    hover(target, 'touch')
    expect(popover()).toBeNull()
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: false, media: query }))
    hover(target, 'mouse')
    expect(popover()).toBeNull()
  })

  it('shows on keyboard focus inside the row and hides when focus leaves it or on Escape', () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    try {
      const { view } = row()
      fireEvent.keyDown(document.body, { key: 'Tab' })
      const pill = view.getByRole('button', { name: 'pill' })
      fireEvent.focus(pill)
      act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS) })
      expect(popover()).not.toBeNull()
      // Focus moving to another reading of the same row keeps it.
      fireEvent.blur(pill, { relatedTarget: view.getByText('meter') })
      expect(popover()).not.toBeNull()
      fireEvent.keyDown(document, { key: 'Escape' })
      expect(popover()).toBeNull()
      fireEvent.blur(pill, { relatedTarget: outside })
      fireEvent.focus(pill)
      act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS) })
      expect(popover()).not.toBeNull()
      fireEvent.blur(pill, { relatedTarget: outside })
      expect(popover()).toBeNull()
    } finally {
      outside.remove()
    }
  })

  it('does not show on focus that follows a pointer press', () => {
    const { view } = row()
    const pill = view.getByRole('button', { name: 'pill' })
    fireEvent.pointerDown(window, { pointerType: 'mouse' })
    fireEvent.focus(pill)
    act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS) })
    expect(popover()).toBeNull()
  })

  it('cancels a pending show when the row unmounts', () => {
    const { view, target } = row()
    fireEvent.pointerEnter(target, { pointerType: 'mouse' })
    view.unmount()
    act(() => { vi.advanceTimersByTime(STATUS_DETAIL_DELAY_MS) })
    expect(popover()).toBeNull()
  })
})

describe('ContextDetailSection', () => {
  it('renders nothing until both pressure and capacity are known', () => {
    const view = render(<ContextDetailSection useProjection={projections({})} t={t} />)
    expect(view.container.textContent).toBe('')
  })

  it('reads in the active locale', () => {
    const tPt = makeTranslate(pt, commonEn) as ContextMeterProps['t']
    const view = render(<ContextDetailSection useProjection={projections(PRESSURE)} t={tPt} />)
    expect(view.container.textContent).toBe('Contexto4%Usado~23K / 512K')
  })
})
