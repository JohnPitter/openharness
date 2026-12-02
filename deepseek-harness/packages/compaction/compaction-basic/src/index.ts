/**
 * Basic replay-aware compaction backend.
 *
 * @module @deepseek-ai/dsh-compaction-basic
 */

import { Context, Service } from '@deepseek-ai/cordis'
import z from '@deepseek-ai/schemastery'
import { CompactionEngine, ManualCompactionError } from '@deepseek-ai/dsh-compaction'
import type { CompactionResult, CompactionTrigger } from '@deepseek-ai/dsh-compaction'
import type { EpochHeader, Session, SessionSeq } from '@deepseek-ai/dsh-session'
import type { ProjectionHandle } from '@deepseek-ai/dsh-session-projection'
import { CONTEXT_WINDOW_EXCEEDED_CODE, LlmError } from '@deepseek-ai/dsh-llm'
import type { LlmCallConfig } from '@deepseek-ai/dsh-llm'
import { assertNever } from '@deepseek-ai/dsh-util-values'
import type { Agent, ModelSelection, PreStepDecision } from '@deepseek-ai/dsh-agent'
import type { CommandId } from '@deepseek-ai/dsh-commands/types'
// Type-only: makes the optional sibling service available to `ctx.get()`.
import type {} from '@deepseek-ai/dsh-compaction-tool-result-pruner'
import { MILESTONE_TITLES_PROJECTION_KEY, milestoneTitlesProjection } from '@deepseek-ai/dsh-tool-milestone'
import { answeredRouteProjectionDefinition } from './answered-route.ts'
import type { AnsweredRoute } from './answered-route.ts'
import {
  resolveCompactSpec,
  resolveConfig,
  resolveTargetPolicy,
  TargetPressureConfigError,
} from './config.ts'
import {
  assertNoActiveCompaction,
  compactSurfaceRegion,
  loggedSummarizerSpanBudget,
  pressureSummarizerSpanBudget,
  selectCompactableRange,
  summarizerSpanBudget,
} from './region.ts'

export {
  COMPACTION_OPERATION_TIMEOUT_MS,
  COMPACTION_TIMEOUT_CODE,
  SUMMARIZER_CONTEXT_WINDOW_FALLBACK,
  SUMMARIZER_ENVELOPE_RESERVE,
  SUMMARIZER_SPAN_CEILING,
} from './region.ts'
export { MAX_TOKENS_CODE } from './summarizer.ts'
import { summarizeWithLlm } from './summarizer.ts'
import type { SummarizationInput, SummaryResult, SummaryRoute } from './summarizer.ts'
import type {
  BasicCompactionConfig,
  ModelCompactPolicyConfig,
  ResolvedConfig,
} from './types.ts'
import type { CompactionUserSettings } from './user-settings.ts'
import {
  DEFAULT_COMPACTION_AUTO,
  overlayAutomaticEnabled,
  overlayThresholdRatio,
  readCompactionUserSettings,
  thresholdPercentSchema,
} from './user-settings.ts'

export type {
  BasicCompactionConfig,
  CompactionPolicyConfig,
  ModelCompactPolicyConfig,
  ResolvedCompactSpec,
  ResolvedConfig,
  ResolvedRetention,
  ResolvedTargetPolicy,
} from './types.ts'
export {
  COMPACTION_SETTINGS_NAMESPACE,
  COMPACTION_THRESHOLD_PERCENTS,
  DEFAULT_COMPACTION_AUTO,
  DEFAULT_COMPACTION_THRESHOLD_PERCENT,
  CompactionUserSettingsSchema,
  type CompactionThresholdPercent,
  type CompactionUserSettings,
  type CompactionUserSettingsSource,
} from './user-settings.ts'

/** Detach a route that names both provider and model; any other value is no route. */
function completeRoute(route: { provider?: string; model?: string } | undefined): SummaryRoute | undefined {
  if (route?.provider === undefined || route.provider.length === 0
    || route.model === undefined || route.model.length === 0) return undefined
  return { provider: route.provider, model: route.model }
}

/**
 * The header a step on a newly selected route will request under, or undefined
 * when the selection keeps the latest durable route. The previous reasoning
 * effort never carries over; a previous output cap carries over only when the
 * caller set it, so the destination adapter materializes its own defaults.
 */
function switchedHeader(previous: EpochHeader | undefined, selection: Readonly<ModelSelection>): EpochHeader | undefined {
  if (previous === undefined || completeRoute(previous.config) === undefined) return undefined
  if (previous.config.provider === selection.provider && previous.config.model === selection.model) return undefined
  const config: LlmCallConfig = { ...previous.config, ...selection }
  if (selection.reasoningEffort === undefined) delete config.reasoningEffort
  if (previous.adapterDefaults?.maxTokens === true) delete config.maxTokens
  const header: EpochHeader = { ...previous, config }
  delete header.adapterDefaults
  return header
}

/** Resolve the exact provider/model durably routed for the latest request. */
function routedTarget(session: Session): SummaryRoute | undefined {
  return completeRoute(session.requestHeader()?.config)
}

/**
 * Output tokens the routed request reserves, which the provider charges to the
 * same window as the prompt. The effective envelope's own cap wins; otherwise
 * the adapter's per-request default, which the adapter materializes when that
 * envelope omits one. No declared cap means no reservation.
 */
function reservedCompletionTokens(header: EpochHeader, defaultMaxTokens: number | undefined): number {
  return header.config.maxTokens ?? defaultMaxTokens ?? 0
}

/**
 * Resolve the route that summarizes the conversation and selects its policy
 * override. The route that last answered already accepted this history; the
 * latest header may name a route whose only request overflowed.
 * @param agent - supplies the latest header and the live fallback options.
 * @param answered - route recorded on the latest assistant message; `null` before the first one.
 * @returns the first complete route among `answered`, the latest header, and the agent options.
 */
function conversationTarget(
  agent: Agent,
  answered: AnsweredRoute,
): SummaryRoute | undefined {
  return completeRoute(answered ?? undefined) ?? routedTarget(agent.session) ?? completeRoute(agent.options)
}

const thresholdRatioSchema = z.number()
const headroomTokensSchema = z.number().step(1).min(0)
const retainRatioSchema = z.number()
const retainTokensSchema = z.number().step(1).min(0)
const summarizationProviderSchema = z.string()
const summarizationModelSchema = z.string()
const maxTokensSchema = z.number().step(1).min(1)
const compactionRetriesSchema = z.number().step(1).min(0)
const maxOverflowRetriesSchema = z.number().step(1).min(0)
const summarizerSpanCeilingSchema = z.number().step(1).min(1)
const summarizerEnvelopeReserveSchema = z.number().step(1).min(0)

const modelPolicy: z<ModelCompactPolicyConfig> = z.object({
  provider: z.string().required(),
  model: z.string().required(),
  thresholdRatio: thresholdRatioSchema,
  headroomTokens: headroomTokensSchema,
  retainRatio: retainRatioSchema,
  retainTokens: retainTokensSchema,
  summarizationProvider: summarizationProviderSchema,
  summarizationModel: summarizationModelSchema,
  maxTokens: maxTokensSchema,
  compactionRetries: compactionRetriesSchema,
  maxOverflowRetries: maxOverflowRetriesSchema,
  summarizerSpanCeiling: summarizerSpanCeilingSchema,
  summarizerEnvelopeReserve: summarizerEnvelopeReserveSchema,
})

/**
 * Dependency-light compaction backend using `ctx.tokenMeter` for pressure,
 * retention, cited source events, and summary-convergence pricing.
 *
 * `summarize()` is the sole subclass customization hook; the replay and durable
 * mutation strategy stays fixed so every pricing decision uses the singleton
 * token meter.
 */
export class BasicCompactionEngine extends CompactionEngine {
  static inject = ['llm', 'tokenMeter', 'sessions', 'sessionProjections']

  static Config = z.object({
    thresholdRatio: thresholdRatioSchema,
    headroomTokens: headroomTokensSchema,
    retainRatio: retainRatioSchema,
    retainTokens: retainTokensSchema,
    summarizationProvider: summarizationProviderSchema,
    summarizationModel: summarizationModelSchema,
    maxTokens: maxTokensSchema,
    compactionRetries: compactionRetriesSchema,
    maxOverflowRetries: maxOverflowRetriesSchema,
    summarizerSpanCeiling: summarizerSpanCeilingSchema,
    summarizerEnvelopeReserve: summarizerEnvelopeReserveSchema,
    modelPolicies: z.array(modelPolicy),
    auto: z.boolean().volatile(),
    thresholdPercent: thresholdPercentSchema.volatile(),
  })

  /** Resolved and validated compaction configuration. */
  readonly config: ResolvedConfig
  /** Recorded milestone titles, when the host provides session projections. */
  private milestoneTitles: ProjectionHandle<readonly string[]> | undefined
  private readonly milestoneTitlesReady: Promise<ProjectionHandle<readonly string[]>>
  /** Resolved answered-route projection, once `Service.init` ran. */
  private answeredRouteHandle: ProjectionHandle<AnsweredRoute> | undefined
  /** Raw live fields the settings forms edit; read at event time. */
  private readonly liveFields: Pick<BasicCompactionConfig, 'auto' | 'thresholdPercent'>

  private readonly warnedPressureConfigTargets = new Set<string>()
  private readonly overflowRetries = new WeakMap<Agent, number>()
  private readonly overflowAgents = new WeakMap<Session, Agent>()
  /** Registered at construction; `summarize()` awaits it, so no read precedes readiness. */
  private readonly answeredRoute: Promise<ProjectionHandle<AnsweredRoute>>

  constructor(ctx: Context, config: BasicCompactionConfig = {}) {
    super(ctx)
    this.config = resolveConfig(config)
    this.liveFields = { auto: config.auto, thresholdPercent: config.thresholdPercent }
    this.answeredRoute = this.ctx.sessionProjections.register(answeredRouteProjectionDefinition)
    // OpenHarness: keep the handle for synchronous span budgeting; `Service.init` reports a failed registration.
    this.answeredRoute.then((handle) => { this.answeredRouteHandle = handle }, () => undefined)
    // OpenHarness: share the milestone-title projection so checkpoints keep the milestone index.
    this.milestoneTitlesReady = this.ctx.sessionProjections.register<typeof MILESTONE_TITLES_PROJECTION_KEY, readonly string[]>(
      milestoneTitlesProjection,
    )
    this._registerAutomaticCompaction()
  }

  /** Current volatile settings overlay. */
  private userSettings(): CompactionUserSettings {
    const own = readCompactionUserSettings(this.liveFields.auto, this.liveFields.thresholdPercent)
    const shared = this.ctx.get('compactionUserSettings')?.read()
    const auto = own.auto ?? shared?.auto
    const thresholdPercent = own.thresholdPercent ?? shared?.thresholdPercent
    return {
      ...auto === undefined ? {} : { auto },
      ...thresholdPercent === undefined ? {} : { thresholdPercent },
    }
  }

  /** Live `auto` wins when set; an unset volatile field means the default (on). */
  private automaticEnabled(): boolean {
    return overlayAutomaticEnabled(DEFAULT_COMPACTION_AUTO, this.userSettings())
  }

  /** Fail plugin activation when the answered-route or milestone-title projection cannot register. */
  protected async [Service.init](): Promise<void> {
    this.answeredRouteHandle = await this.answeredRoute
    this.milestoneTitles = await this.milestoneTitlesReady
  }

  /**
   * Register between-step pressure, model-switch pressure, and request-overflow
   * recovery. Pressure and overflow dispatch through `compactIfNeeded`; a model
   * switch prices the step's selected route at pre-step, before the claimed
   * input is committed to the step. All summaries use `summarize`.
   */
  private _registerAutomaticCompaction(): void {
    const { ctx } = this
    const logResult = (result: CompactionResult, trigger: string): void => {
      ctx.logger.info(
        `compaction (${trigger}): shadowed ${result.shadowedSeqs.length} surface nodes `
        + `(seqs ${result.shadowedRange.start}-${result.shadowedRange.end}, `
        + `~${result.shadowedTokenCount} tokens)`,
      )
    }

    ctx.on('agent/pre-step', async (
      { agent, signal, modelSelection },
      next,
    ): Promise<PreStepDecision> => {
      if (signal.aborted || !this.automaticEnabled()) return next()
      const switched = switchedHeader(agent.session.requestHeader(), modelSelection)
      if (switched !== undefined) {
        // The step's route is fixed here, and the claimed input is still
        // recoverable: a failure returns it to the queue instead of losing it
        // behind `step/start`. The previous route summarizes the history.
        try {
          const result = await this.compactPressure(agent, switched, signal, true)
          if (result !== null) logResult(result, 'model switch')
        } catch (error: unknown) {
          signal.throwIfAborted()
          const message = error instanceof Error ? error.message : String(error)
          throw new LlmError(
            `Cannot switch to ${modelSelection.provider}/${modelSelection.model}: context compaction failed: ${message}. `
            + 'The previous request model is preserved; retry or select a model with a larger context window.',
            'MODEL_SWITCH_COMPACTION_FAILED',
            { cause: error },
          )
        }
        return next()
      }
      try {
        const result = await this.compactIfNeeded(agent, 'pressure', signal)
        if (result !== null) logResult(result, 'step pressure')
      } catch (error: unknown) {
        if (error instanceof TargetPressureConfigError) {
          if (this.warnedPressureConfigTargets.has(error.targetKey)) return next()
          this.warnedPressureConfigTargets.add(error.targetKey)
        }
        const message = error instanceof Error ? error.message : String(error)
        ctx.logger.warn(`step compaction failed: ${message}; continuing the turn`)
      }
      return next()
    })
    ctx.on('agent/status', ({ agent, status }) => {
      if (status === 'idle') this.overflowRetries.delete(agent)
    })
    // A successful response starts a fresh overflow-recovery sequence even
    // when tool calls continue the same turn into another request.
    ctx.on('session/event', (session, event) => {
      if (event.type !== 'assistant/message') return
      const agent = this.overflowAgents.get(session)
      if (agent !== undefined) this.overflowRetries.delete(agent)
    })

    ctx.on('agent/request-error', async (
      { agent, failure, signal },
      next,
    ) => {
      if (!this.automaticEnabled()) return next()
      if (failure.code !== CONTEXT_WINDOW_EXCEEDED_CODE || signal.aborted) return next()
      this.overflowAgents.set(agent.session, agent)
      const target = routedTarget(agent.session)
      if (target === undefined) return next()
      const policy = resolveTargetPolicy(this.config, target)
      const retries = this.overflowRetries.get(agent) ?? 0
      if (retries >= policy.maxOverflowRetries) return next()

      const generation = agent.session.surface.replaceGeneration
      let result: CompactionResult | null
      try {
        result = await this.compactIfNeeded(agent, 'context-overflow', signal)
      } catch (recoveryError: unknown) {
        const message = recoveryError instanceof Error ? recoveryError.message : String(recoveryError)
        // A model-free prune can land before later summary work fails. That
        // durable reduction is sufficient retry proof; do not discard it just
        // because the optional second phase threw. Cancellation still wins.
        // oxlint-disable-next-line typescript/no-unnecessary-condition -- the signal can abort while recovery is awaited.
        if (!signal.aborted && agent.session.surface.replaceGeneration > generation) {
          ctx.logger.warn(
            `context-overflow compaction failed after durable surface progress: ${message}; `
            + 'retrying from the replacement surface',
          )
          this.overflowRetries.set(agent, retries + 1)
          return { kind: 'retry' }
        }
        ctx.logger.warn(
          // oxlint-disable-next-line typescript/no-unnecessary-condition -- the signal can abort while recovery is awaited.
          `context-overflow compaction failed: ${message}; ${signal.aborted
            ? 'cancellation prevents retry'
            : 'preserving the original request error'}`,
        )
        return next()
      }
      // oxlint-disable-next-line typescript/no-unnecessary-condition -- the signal can abort while compaction is awaited.
      if (signal.aborted
        || agent.session.surface.replaceGeneration <= generation) return next()
      if (result !== null) logResult(result, 'context overflow recovery')
      this.overflowRetries.set(agent, retries + 1)
      return { kind: 'retry' }
    })
  }

  /**
   * Summarize the replayed conversation region through a direct one-shot
   * `ctx.llm.stream()` call whose prefix reuses the conversation's own system
   * prompt, tools, and messages so the provider's KV cache is not invalidated.
   * Without a configured summary target the call goes to the route recorded
   * on the latest assistant message, then the latest request header, then the
   * agent options. A model selected for a later request is not used.
   * Override this sole hook for a template or remote summarizer.
   * @param input - replayed conversation prefix (system, tools, and leading messages) to condense.
   * @param agent - supplies the session history, fallback model, and session id.
   * @param signal - optional cancellation forwarded to the adapter.
   * @returns safe text summary blocks and the exact auxiliary call envelope and output.
   */
  protected async summarize(
    input: SummarizationInput,
    agent: Agent,
    signal?: AbortSignal,
  ): Promise<SummaryResult> {
    const target = conversationTarget(agent, (await this.answeredRoute).stateOf(agent.session))
    const config = target === undefined
      ? this.config
      : resolveTargetPolicy(this.config, target)
    const milestoneTitles = this.milestoneTitles?.stateOf(agent.session) ?? []
    return summarizeWithLlm(this.ctx, { ...config, milestoneTitles }, input, agent, target, signal)
  }

  /**
   * OpenHarness: cap the summarized span by the window of the route that will
   * summarize it. The recorded `request/context` window governs unless the
   * route that last answered differs from the logged request (a switch whose
   * only request overflowed); then that route's own window does. The common
   * case stays synchronous so admission ordering is unchanged.
   * @param agent - supplies the session, its answered route, and its latest header.
   * @param signal - cancellation forwarded to model resolution.
   * @returns the safe span budget in tokens; zero selects no range.
   */
  private summarySpanBudget(agent: Agent, signal?: AbortSignal): number | Promise<number> {
    const answered = completeRoute(this.answeredRouteHandle?.stateOf(agent.session) ?? undefined)
    const logged = routedTarget(agent.session)
    const target = conversationTarget(agent, answered ?? null)
    const policy = target === undefined ? this.config : resolveTargetPolicy(this.config, target)
    const recorded = (): number => loggedSummarizerSpanBudget(
      agent.session, policy.maxTokens, policy.summarizerEnvelopeReserve, policy.summarizerSpanCeiling,
    )
    if (answered === undefined || logged === undefined
      || (answered.provider === logged.provider && answered.model === logged.model)) return recorded()
    return this.ctx.llm.resolveModelInfo(answered.provider, answered.model, signal).then((info) => {
      const window = info.context?.contextWindow
      return typeof window === 'number' && Number.isFinite(window)
        ? summarizerSpanBudget(window, policy.maxTokens, policy.summarizerEnvelopeReserve, policy.summarizerSpanCeiling)
        : recorded()
    }, () => recorded())
  }

  /**
   * Compact for replayed step-boundary pressure or one provider-confirmed context
   * overflow. Both triggers price the latest durable routed request envelope.
   * Overflow bypasses the pressure threshold; when the last `request/context`
   * record carries a window, the summarized span is capped so the auxiliary call
   * fits. A zero safe span budget produces no range and therefore no auxiliary
   * LLM request. Pressure uses the same envelope-aware cap when it is positive
   * and leaves the span uncapped when that budget is zero, so a small advertised
   * capacity can still reduce below threshold. A positive cap is also bounded by
   * `SUMMARIZER_SPAN_CEILING` so a 1M window does not send a half-window request.
   * A positive cap is forwarded so overflow retries can shrink the span. When
   * retries land replacements that remain above threshold, this method returns
   * the latest result instead of throwing so a later step can continue. A
   * live `thresholdPercent` Config field overlays `thresholdRatio` for
   * pressure; it does not change overflow.
   * @param agent - agent whose latest durable routed request is measured.
   * @param trigger - normal step-boundary pressure or context-overflow recovery.
   * @param signal - live turn cancellation signal forwarded to summarization.
   * @returns the latest summary compaction result, or `null` when no summary ran.
   */
  override async compactIfNeeded(
    agent: Agent,
    trigger: CompactionTrigger,
    signal: AbortSignal,
  ): Promise<CompactionResult | null> {
    const header = agent.session.requestHeader()
    const target = routedTarget(agent.session)
    if (header === undefined || target === undefined) return null
    switch (trigger) {
      case 'pressure':
        return this.compactPressure(agent, header, signal, false)
      case 'context-overflow': {
        this.ctx.get('toolResultPruner')?.pruneSession(agent.session)
        const measurement = this.ctx.tokenMeter.measure(agent.session)
        // Cap the span from the summarizing route's window so the auxiliary call
        // fits; overflow and output-cap retries halve this budget.
        const pendingOverflowBudget = this.summarySpanBudget(agent, signal)
        const overflowSpanBudget = typeof pendingOverflowBudget === 'number' ? pendingOverflowBudget : await pendingOverflowBudget
        const range = selectCompactableRange(agent.session, measurement, 0, overflowSpanBudget)
        if (range === null) return null
        return this.compactRegion(range.start, range.end, agent, signal, overflowSpanBudget)
      }
      /* v8 ignore next -- closed-union exhaustiveness guard */
      default:
        assertNever(trigger, 'compaction trigger')
    }
  }

  /** Price the proposed header; switch checks require history below its threshold. */
  private async compactPressure(
    agent: Agent,
    header: EpochHeader,
    signal: AbortSignal,
    requireBelowThreshold: boolean,
  ): Promise<CompactionResult | null> {
    const target = header.config
    const policy = resolveTargetPolicy(this.config, target)
    const meter = this.ctx.tokenMeter
    let measurement = meter.measure(agent.session, header)
    const prune = this.ctx.get('toolResultPruner')
    const overlay = this.userSettings()
    const info = await this.ctx.llm.resolveModelInfo(target.provider, target.model, signal)
    assertNoActiveCompaction(agent.session, 'automatic pressure compaction')
    const targetKey = `${target.provider}/${target.model}`
    if (info.context === undefined) {
      throw new TargetPressureConfigError(
        targetKey,
        `compaction-basic: no context capacity for ${targetKey}; `
        + 'configure contextWindow on that adapter model',
      )
    }
    const spec = resolveCompactSpec(
      { ...policy, thresholdRatio: overlayThresholdRatio(policy.thresholdRatio, overlay) },
      info.context.contextWindow,
      reservedCompletionTokens(header, info.defaultMaxTokens),
    )
    if (measurement.totalTokens < spec.thresholdTokens) return null

    // Once pressure qualifies, land the model-free pass before choosing a
    // summary range, then remeasure through the singleton replay fold.
    if (prune !== undefined) {
      prune.pruneSession(agent.session)
      measurement = meter.measure(agent.session, header)
    }
    if (measurement.totalTokens < spec.thresholdTokens) return null

    const spanBudget = pressureSummarizerSpanBudget(
      info.context.contextWindow, policy.maxTokens, policy.summarizerEnvelopeReserve, policy.summarizerSpanCeiling,
    )
    let result: CompactionResult | null = null
    for (let attempt = 0; attempt <= spec.compactionRetries; attempt += 1) {
      const range = selectCompactableRange(agent.session, measurement, spec.retainTokens, spanBudget)
      if (range === null) {
        if (!requireBelowThreshold) return result
        throw new Error(
          'no safe compaction range can reduce context below threshold '
          + `(${measurement.totalTokens} estimated tokens >= threshold ${spec.thresholdTokens})`,
        )
      }
      result = await this.compactRegion(range.start, range.end, agent, signal, spanBudget)
      measurement = meter.measure(agent.session, header)
      if (measurement.totalTokens < spec.thresholdTokens) return result
    }

    if (requireBelowThreshold) {
      throw new Error(
        `compaction still above threshold after ${spec.compactionRetries + 1} compaction attempts `
        + `(${measurement.totalTokens} estimated tokens >= threshold ${spec.thresholdTokens})`,
      )
    }
    // A ceiling-capped span can land a useful checkpoint without clearing the
    // threshold in this step; the next pre-step continues from the replacement.
    return result
  }

  /**
   * Compact one inclusive positional range from the agent-owned surface using
   * the effective token meter for all retention and shrink pricing.
   * @param start - inclusive first surface-node seq.
   * @param end - inclusive last surface-node seq.
   * @param agent - owner of the target session, used by the summarizer.
   * @param signal - optional summarization cancellation signal.
   * @returns the successful durable compaction result.
   */
  override async compactRegion(
    start: SessionSeq,
    end: SessionSeq,
    agent: Agent,
    signal?: AbortSignal,
    maxSpanTokens?: number,
  ): Promise<CompactionResult> {
    return compactSurfaceRegion(
      this.regionDependencies(),
      agent.session,
      start,
      end,
      agent,
      {
        owner: 'current-turn',
        stability: 'whole-surface',
        ...maxSpanTokens === undefined ? {} : { maxSpanTokens },
      },
      signal,
    )
  }

  /**
   * Force one useful idle-session compaction below the pressure threshold, and
   * resolve only after its standalone marker pair is durably checkpointed.
   * Prunes oversized tool results first, then caps the summarizer span from the
   * recorded request window.
   * @param agent - idle agent whose next-turn admission this call reserves.
   * @param signal - cancellation scoped to this compaction request.
   * @param sourceCommandId - initiating command identity for presentation correlation.
   * @returns the committed result, or `null` when no safe useful range exists.
   */
  override compactNow(
    agent: Agent,
    signal: AbortSignal,
    sourceCommandId?: CommandId,
  ): Promise<CompactionResult | null> {
    signal.throwIfAborted()
    try {
      return agent.runMaintenance(async (agentSignal) => {
        const operationSignal = AbortSignal.any([agentSignal, signal])
        try {
          operationSignal.throwIfAborted()
          const prune = this.ctx.get('toolResultPruner')
          if (prune !== undefined) prune.pruneSession(agent.session)
          const pendingSpanBudget = this.summarySpanBudget(agent, operationSignal)
          // Await only a switched route's window so the common path keeps its admission ordering.
          const spanBudget = typeof pendingSpanBudget === 'number' ? pendingSpanBudget : await pendingSpanBudget
          const range = selectCompactableRange(
            agent.session,
            this.ctx.tokenMeter.measure(agent.session),
            0,
            spanBudget,
          )
          if (range === null) return null
          return await compactSurfaceRegion(
            this.regionDependencies(),
            agent.session,
            range.start,
            range.end,
            agent,
            {
              owner: null,
              stability: 'selected-span',
              maxSpanTokens: spanBudget,
              ...sourceCommandId === undefined ? {} : { sourceCommandId },
              flush: async () => {
                await this.ctx.sessions.flush(agent.session)
              },
            },
            operationSignal,
          )
        } catch (error: unknown) {
          if (agentSignal.aborted && operationSignal.reason === agentSignal.reason) {
            throw new ManualCompactionError(
              'cancelled',
              'manual compaction was cancelled',
              { cause: error },
            )
          }
          operationSignal.throwIfAborted()
          throw error
        }
      })
    } catch (error: unknown) {
      throw new ManualCompactionError(
        'busy',
        'manual compaction requires an idle agent with no waking queued work',
        { cause: error },
      )
    }
  }

  /** Bind the effective token meter and dynamically dispatched summarizer hook. */
  private regionDependencies(): Parameters<typeof compactSurfaceRegion>[0] {
    return {
      meter: this.ctx.tokenMeter,
      summarize: (input, owner, abort) => this.summarize(input, owner, abort),
      recover: (error, agent, sourceEventSeqs, signal) => this.ctx.waterfall('compaction/summary-error', {
        session: agent.session,
        sourceEventSeqs,
        error,
        ...signal === undefined ? {} : { signal },
      }, () => false),
    }
  }
}

export default BasicCompactionEngine
