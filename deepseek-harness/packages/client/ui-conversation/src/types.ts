/** Conversation plugin configuration shared by the Host and Client faces; types only. */
import type { Volatile } from '@deepseek-ai/cordis'
import type { BusyEnterBehavior, TaskCompleteSound } from './submission-settings.ts'
import type { CompactionThresholdPercent } from './compaction-settings.ts'

/** Live preferences; the browser receives every field through its synced Config. */
export interface ConversationConfig {
  /** Enter key behavior while a turn is running. */
  busyEnter: Volatile<BusyEnterBehavior>
  /** Maximum generic-file uploads allowed to run concurrently in browser Workers. */
  maxConcurrentFileUploads: Volatile<number>
  /** OpenHarness desktop completion wav while a root task finishes. */
  taskCompleteSound: Volatile<TaskCompleteSound>
  /** Automatic compaction switch shared by every preset's compaction-basic; unset means on. */
  compactionAuto?: Volatile<boolean | undefined>
  /** Pressure-compaction threshold percent; unset keeps each engine's `thresholdRatio`. */
  compactionThresholdPercent?: Volatile<CompactionThresholdPercent | undefined>
}
