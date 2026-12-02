/** Browser conversation preferences. */
import type {} from '@deepseek-ai/dsh-settings'
import type { CompactionUserSettingsSource } from '@deepseek-ai/dsh-compaction-basic'

import type { Context } from '@deepseek-ai/cordis'
import z from '@deepseek-ai/schemastery'
import type { ConversationConfig } from './types.ts'
import { BUSY_ENTER_FIELD, TASK_COMPLETE_SOUND_FIELD } from './submission-settings.ts'

import { ConversationSettingsFields } from './submission-settings.ts'
import {
  COMPACTION_AUTO_FIELD, COMPACTION_THRESHOLD_FIELD, COMPACTION_THRESHOLD_PERCENTS, DEFAULT_COMPACTION_AUTO,
} from './compaction-settings.ts'

export {
  BUSY_ENTER_BEHAVIORS, BUSY_ENTER_FIELD, CONVERSATION_SETTINGS_NAMESPACE,
  DEFAULT_BUSY_ENTER_BEHAVIOR, DEFAULT_TASK_COMPLETE_SOUND, TASK_COMPLETE_SOUND_FIELD,
  TASK_COMPLETE_SOUNDS, type BusyEnterBehavior, type ConversationSettings,
  type TaskCompleteSound,
} from './submission-settings.ts'

/** Live preferences; the browser receives every field through its synced Config. */
export type Config = ConversationConfig

/** Live preferences projected to the browser. */
export const Config = z.object({
  [BUSY_ENTER_FIELD]: ConversationSettingsFields[BUSY_ENTER_FIELD].volatile(),
  [TASK_COMPLETE_SOUND_FIELD]: ConversationSettingsFields[TASK_COMPLETE_SOUND_FIELD].volatile(),
  [COMPACTION_AUTO_FIELD]: z.boolean().default(DEFAULT_COMPACTION_AUTO).volatile(),
  [COMPACTION_THRESHOLD_FIELD]: z.union(COMPACTION_THRESHOLD_PERCENTS.map(percent => z.const(percent))).volatile(),
  maxConcurrentFileUploads: z.natural().min(1).default(2).volatile(),
})

/** Register browser conversation preferences.
 * @param ctx Plugin context used for optional settings presentation.
 * @param config Live preferences; the compaction fields back `compactionUserSettings`.
 */
export function apply(ctx: Context, config?: Partial<Config>): void {
  ctx.inject(['settings'], (child) => { child.effect(() => child.settings.configure({ auto: false }, ctx.fiber)) })
  const source: CompactionUserSettingsSource = {
    read: () => {
      const auto = config?.compactionAuto?.get()
      const thresholdPercent = config?.compactionThresholdPercent?.get()
      return {
        ...auto === undefined ? {} : { auto },
        ...thresholdPercent === undefined ? {} : { thresholdPercent },
      }
    },
  }
  ctx.provide('compactionUserSettings', source)
}
