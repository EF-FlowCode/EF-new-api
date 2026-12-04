/**
 * eflow: local queue for channel tests that hit a concurrency-limited service.
 *
 * cc-probe runs at most CC_PROBE_MAX_CONCURRENT (default 2) Claude Code clients
 * and answers 429 beyond that, so Claude Code tests wait here (shown as
 * "Queued") instead of being fired all at once.
 */
export const CLAUDE_CODE_TEST_CONCURRENCY = 2

/**
 * cc-probe rejects tests beyond its limit with this text (wrapped as
 * 「Claude Code 测试服务返回 429: …」). It means "not run yet", not a channel
 * failure — callers should queue and retry instead of reporting it.
 */
export function isClaudeCodeProbeBusy(message?: string): boolean {
  return !!message && message.includes('too many concurrent probes')
}

export type TestSlots = { running: number; waiters: Array<() => void> }

export function createTestSlots(): TestSlots {
  return { running: 0, waiters: [] }
}

export function acquireSlot(slots: TestSlots, limit: number): Promise<void> {
  if (slots.running < limit) {
    slots.running += 1
    return Promise.resolve()
  }
  // releaseSlot hands its slot straight to the next waiter (FIFO).
  return new Promise((resolve) => slots.waiters.push(resolve))
}

export function releaseSlot(slots: TestSlots) {
  const next = slots.waiters.shift()
  if (next) {
    next()
  } else {
    slots.running = Math.max(0, slots.running - 1)
  }
}

/** Wake every waiter (they must check for cancellation themselves). */
export function drainSlots(slots: TestSlots) {
  slots.waiters.splice(0).forEach((resolve) => resolve())
}
