import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  parseImageLines,
  pollModerationDebugResult,
  type ModerationDebugStatus,
} from './moderation-debug'

// 假时钟：每次 sleep 把时间往前拨，不真的等待
function fakeClock() {
  let current = 0
  return {
    now: () => current,
    sleep: async (ms: number) => {
      current += ms
    },
  }
}

describe('parseImageLines', () => {
  test('splits by line and drops blank lines and surrounding spaces', () => {
    assert.deepEqual(
      parseImageLines(
        ' https://a.example/1.png \r\n\n   \nhttps://a.example/2.png\n'
      ),
      ['https://a.example/1.png', 'https://a.example/2.png']
    )
  })

  test('returns an empty array for blank input', () => {
    assert.deepEqual(parseImageLines(''), [])
    assert.deepEqual(parseImageLines('  \n \n'), [])
  })
})

describe('pollModerationDebugResult', () => {
  test('keeps polling while pending and returns the result once ready', async () => {
    const clock = fakeClock()
    const replies: ModerationDebugStatus[] = [
      { request_id: 'r1', pending: true },
      { request_id: 'r1', pending: true },
      { request_id: 'r1', pending: false, result: { flagged: true } },
    ]
    const asked: string[] = []
    const outcome = await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async (id) => {
        asked.push(id)
        return replies.shift() as ModerationDebugStatus
      },
      signal: new AbortController().signal,
      intervalMs: 1000,
      timeoutMs: 60_000,
      ...clock,
    })
    assert.deepEqual(outcome, { status: 'done', result: { flagged: true } })
    assert.deepEqual(asked, ['r1', 'r1', 'r1'])
    assert.equal(clock.now(), 3000)
  })

  test('waits one interval before the first request', async () => {
    const clock = fakeClock()
    let timeAtFirstRequest = -1
    await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => {
        if (timeAtFirstRequest < 0) timeAtFirstRequest = clock.now()
        return { request_id: 'r1', pending: false, result: null }
      },
      signal: new AbortController().signal,
      intervalMs: 1000,
      ...clock,
    })
    assert.equal(timeAtFirstRequest, 1000)
  })

  test('gives up with timeout when the result never arrives', async () => {
    const clock = fakeClock()
    let calls = 0
    const outcome = await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => {
        calls += 1
        return { request_id: 'r1', pending: true }
      },
      signal: new AbortController().signal,
      intervalMs: 1000,
      timeoutMs: 5000,
      ...clock,
    })
    assert.deepEqual(outcome, { status: 'timeout' })
    assert.equal(calls, 5)
  })

  test('stops without another request once aborted', async () => {
    const clock = fakeClock()
    const controller = new AbortController()
    let calls = 0
    const outcome = await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => {
        calls += 1
        controller.abort()
        return { request_id: 'r1', pending: true }
      },
      signal: controller.signal,
      intervalMs: 1000,
      timeoutMs: 60_000,
      ...clock,
    })
    assert.deepEqual(outcome, { status: 'aborted' })
    assert.equal(calls, 1)
  })

  test('does not request at all when aborted before starting', async () => {
    const controller = new AbortController()
    controller.abort()
    let calls = 0
    const outcome = await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => {
        calls += 1
        return { request_id: 'r1', pending: true }
      },
      signal: controller.signal,
      ...fakeClock(),
    })
    assert.deepEqual(outcome, { status: 'aborted' })
    assert.equal(calls, 0)
  })

  test('a result that arrives after abort is discarded', async () => {
    const controller = new AbortController()
    const outcome = await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => {
        controller.abort()
        return { request_id: 'r1', pending: false, result: { flagged: false } }
      },
      signal: controller.signal,
      ...fakeClock(),
    })
    assert.deepEqual(outcome, { status: 'aborted' })
  })

  test('request errors propagate, unless the poll was already aborted', async () => {
    await assert.rejects(
      pollModerationDebugResult({
        requestId: 'r1',
        fetchStatus: async () => {
          throw new Error('boom')
        },
        signal: new AbortController().signal,
        ...fakeClock(),
      }),
      /boom/
    )

    const controller = new AbortController()
    const outcome = await pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => {
        controller.abort()
        throw new Error('boom')
      },
      signal: controller.signal,
      ...fakeClock(),
    })
    assert.deepEqual(outcome, { status: 'aborted' })
  })

  test('the real timer wakes up immediately on abort', async () => {
    const controller = new AbortController()
    const started = Date.now()
    const pending = pollModerationDebugResult({
      requestId: 'r1',
      fetchStatus: async () => ({ request_id: 'r1', pending: true }),
      signal: controller.signal,
      intervalMs: 60_000,
    })
    controller.abort()
    assert.deepEqual(await pending, { status: 'aborted' })
    assert.ok(Date.now() - started < 5000)
  })
})
