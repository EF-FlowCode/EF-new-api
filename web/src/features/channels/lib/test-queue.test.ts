import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  acquireSlot,
  createTestSlots,
  drainSlots,
  isClaudeCodeProbeBusy,
  releaseSlot,
} from './test-queue'

const tick = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('channel test queue', () => {
  test('runs at most `limit` tests and starts waiters in FIFO order', async () => {
    const slots = createTestSlots()
    const started: string[] = []
    const run = (name: string) =>
      acquireSlot(slots, 2).then(() => {
        started.push(name)
      })

    void run('a')
    void run('b')
    void run('c')
    void run('d')
    await tick()
    assert.deepEqual(started, ['a', 'b'])
    assert.equal(slots.running, 2)

    releaseSlot(slots)
    await tick()
    assert.deepEqual(started, ['a', 'b', 'c'])
    assert.equal(slots.running, 2, 'slot is handed over, not freed')

    releaseSlot(slots)
    releaseSlot(slots)
    releaseSlot(slots)
    await tick()
    assert.deepEqual(started, ['a', 'b', 'c', 'd'])
    assert.equal(slots.running, 0)
  })

  test('drain wakes every waiter so a closed dialog can cancel them', async () => {
    const slots = createTestSlots()
    await acquireSlot(slots, 1)
    let woken = 0
    void acquireSlot(slots, 1).then(() => woken++)
    void acquireSlot(slots, 1).then(() => woken++)
    drainSlots(slots)
    await tick()
    assert.equal(woken, 2)
    assert.equal(slots.waiters.length, 0)
  })

  test('recognizes the cc-probe busy response only', () => {
    assert.equal(
      isClaudeCodeProbeBusy(
        'Claude Code 测试服务返回 429: {"error":"too many concurrent probes"}'
      ),
      true
    )
    assert.equal(isClaudeCodeProbeBusy('Claude Code 测试服务返回 401'), false)
    assert.equal(isClaudeCodeProbeBusy(undefined), false)
  })
})
