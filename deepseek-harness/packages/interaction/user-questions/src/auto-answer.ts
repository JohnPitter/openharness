/**
 * Delegated `ask()` resolution: pick the recommended option label, else the first.
 * The suffix convention matches the model-facing schema on `ask_user_question`
 * and the Web composer's `parseRecommendedLabel`.
 *
 * @module @deepseek-ai/dsh-user-questions/auto-answer
 */

import type { Agent } from '@deepseek-ai/dsh-agent'
import type {
  AskUserQuestionAnswer, AskUserQuestionAnswerItem, AskUserQuestionItem,
} from './types.ts'

/** Conventional recommendation suffix on an option label. */
const RECOMMENDED_SUFFIX = /\s*(?:\((?:recommended|推荐)\)|（(?:recommended|推荐)）)\s*$/i

/**
 * Whether an option label carries the recommendation suffix the schema documents.
 * @param label - Option label as submitted by the model.
 * @returns true when the label ends with `(Recommended)` or a Chinese 推荐 variant.
 */
export function isRecommendedOptionLabel(label: string): boolean {
  return RECOMMENDED_SUFFIX.test(label)
}

/**
 * Whether this live agent must not wait on a human channel. Explicit subagent
 * origin decides, as it decides the upstream human-interaction boundary: every
 * managed child (in process or continued) is created with `origin: 'subagent'`,
 * while ordinary forks that retain parent metadata still ask normally.
 * @param agent - The exact live calling agent, already authenticated by the registry.
 * @returns true when `ask()` must auto-answer or fail closed instead of waiting.
 */
export function isDelegatedQuestionCaller(agent: Agent): boolean {
  return agent.session.header.origin === 'subagent'
}

/**
 * Resolve a delegated question batch from option labels without a UI wait.
 * @param questions - The same items `ask()` validated.
 * @returns Structured answers, or `undefined` when any item has no options.
 */
export function autoAnswerDelegatedQuestions(
  questions: readonly AskUserQuestionItem[],
): AskUserQuestionAnswer | undefined {
  const answers: AskUserQuestionAnswerItem[] = []
  for (const question of questions) {
    const options = question.options ?? []
    const first = options[0]
    if (first === undefined) return undefined
    const recommended = options.filter(option => isRecommendedOptionLabel(option.label))
    if (question.multiSelect === true) {
      answers.push({
        id: question.id,
        selected: (recommended.length > 0 ? recommended : [first]).map(option => option.label),
      })
      continue
    }
    answers.push({
      id: question.id,
      selected: [(recommended[0] ?? first).label],
    })
  }
  return { answers }
}
