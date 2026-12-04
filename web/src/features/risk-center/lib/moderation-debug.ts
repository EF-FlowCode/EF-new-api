// 审核调试：后端 POST /api/risk/moderation/debug 只把任务排进队列并返回 request_id，
// 结果要拿 request_id 轮询 GET /api/risk/moderation/debug/:id，直到 pending 变成 false。

/** 轮询间隔。审核上游一次调用通常在几秒内返回。 */
export const MODERATION_DEBUG_POLL_INTERVAL_MS = 1000
/** 最长等待时间。默认配置下上游超时 3 秒、最多 4 次尝试，这里留足排队和重试的余量。 */
export const MODERATION_DEBUG_POLL_TIMEOUT_MS = 60_000

export interface ModerationDebugStatus {
  request_id: string
  /** true：仍在排队或处理中，还没有结果 */
  pending: boolean
  result?: unknown
}

export type ModerationDebugPollOutcome =
  | { status: 'done'; result: unknown }
  | { status: 'timeout' }
  | { status: 'aborted' }

/** 文本框里一行一个图片地址，去掉首尾空白和空行 */
export function parseImageLines(value: string): string[] {
  return value
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== '')
}

function defaultSleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve()
      return
    }
    const onAbort = () => {
      clearTimeout(timer)
      resolve()
    }
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    signal.addEventListener('abort', onAbort, { once: true })
  })
}

/**
 * 按固定间隔取结果，直到拿到结果、超时或被取消（组件卸载 / 再次提交）。
 * 取结果的请求本身出错时原样抛出，由调用方展示；取消之后即使请求出错也只报 aborted。
 */
export async function pollModerationDebugResult(options: {
  requestId: string
  fetchStatus: (requestId: string) => Promise<ModerationDebugStatus>
  signal: AbortSignal
  intervalMs?: number
  timeoutMs?: number
  sleep?: (ms: number, signal: AbortSignal) => Promise<void>
  now?: () => number
}): Promise<ModerationDebugPollOutcome> {
  const {
    requestId,
    fetchStatus,
    signal,
    intervalMs = MODERATION_DEBUG_POLL_INTERVAL_MS,
    timeoutMs = MODERATION_DEBUG_POLL_TIMEOUT_MS,
    sleep = defaultSleep,
    now = Date.now,
  } = options

  const deadline = now() + timeoutMs
  while (!signal.aborted) {
    await sleep(intervalMs, signal)
    if (signal.aborted) break

    let status: ModerationDebugStatus
    try {
      status = await fetchStatus(requestId)
    } catch (error) {
      if (signal.aborted) break
      throw error
    }
    if (signal.aborted) break
    if (!status.pending) {
      return { status: 'done', result: status.result ?? null }
    }
    if (now() >= deadline) return { status: 'timeout' }
  }
  return { status: 'aborted' }
}
