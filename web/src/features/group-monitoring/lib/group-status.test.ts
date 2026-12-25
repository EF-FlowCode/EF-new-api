import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { GroupSummary, MonitoringModel } from '../types'
import {
  appendLatestSample,
  compareGroups,
  groupLevel,
  groupSections,
  matchGroups,
  mergeAutoExpanded,
  sortModels,
  summarizeGroups,
} from './group-status.ts'

const group = (
  group_name: string,
  availability_rate: number,
  is_online = true
): GroupSummary => ({ group_name, availability_rate, is_online })

const model = (model_name: string, success_rate = 100): MonitoringModel => ({
  model_name,
  group: 'g',
  success_rate,
  avg_ttft_ms: 0,
  avg_latency_ms: 0,
  avg_tps: 0,
  series: [],
})

const names = (groups: GroupSummary[]) => groups.map((g) => g.group_name)

test('group status separates issues, healthy groups and missing samples', () => {
  assert.equal(groupLevel(group('a', 99)), 'healthy')
  assert.equal(groupLevel(group('a', 95)), 'mild')
  assert.equal(groupLevel(group('a', 94.9)), 'partial')
  assert.equal(groupLevel(group('a', 79.9)), 'severe')
  assert.equal(groupLevel(group('a', 0)), 'outage')
  // 最近一次统计全部失败，即使窗口内平均值还高也是故障
  assert.equal(groupLevel(group('a', 98, false)), 'outage')
  // 没有请求时后端返回 -1 和 is_online=false，不能当成故障
  assert.equal(groupLevel(group('a', -1, false)), 'none')
})

test('summary counts and average ignore groups without samples', () => {
  assert.deepEqual(
    summarizeGroups([
      group('ok', 100),
      group('mild', 96),
      group('bad', 50),
      group('idle', -1, false),
    ]),
    { abnormal: 1, normal: 2, noData: 1, average: 82 }
  )
  assert.equal(summarizeGroups([group('idle', -1)]).average, null)
})

test('sorting puts the worst groups first and groups without samples last', () => {
  const groups = [
    group('idle', -1, false),
    group('g10', 100),
    group('g2', 100),
    group('offline', 97, false),
    group('low', 60),
  ]
  const sorted = (mode: Parameters<typeof compareGroups>[2]) =>
    names([...groups].sort((a, b) => compareGroups(a, b, mode)))
  assert.deepEqual(sorted('status'), ['offline', 'low', 'g2', 'g10', 'idle'])
  assert.deepEqual(sorted('availability'), [
    'low',
    'offline',
    'g2',
    'g10',
    'idle',
  ])
  assert.deepEqual(sorted('name'), ['g2', 'g10', 'idle', 'low', 'offline'])
})

test('models below 95% come first, the rest stay in name order', () => {
  const sorted = sortModels([
    model('b', 99),
    model('c', 80),
    model('a', 96),
    model('d', 10),
  ])
  assert.deepEqual(
    sorted.map((m) => m.model_name),
    ['d', 'c', 'a', 'b']
  )
})

test('search matches group names and model names', () => {
  const groups = [group('vip_claude', 100), group('free', 100), group('x', 100)]
  const models = {
    vip_claude: [model('claude-opus'), model('gpt-5')],
    free: [model('GPT-5-mini'), model('gemini')],
  }
  const search = (keyword: string) =>
    matchGroups(groups, models, keyword).map((match) => [
      match.group.group_name,
      match.models?.map((m) => m.model_name),
      match.modelHit,
    ])

  assert.deepEqual(search(' gpt '), [
    ['vip_claude', ['gpt-5'], true],
    ['free', ['GPT-5-mini'], true],
  ])
  // 分组名命中时保留它的全部模型
  assert.deepEqual(search('VIP'), [
    ['vip_claude', ['claude-opus', 'gpt-5'], false],
  ])
  assert.deepEqual(search('claude'), [
    ['vip_claude', ['claude-opus', 'gpt-5'], true],
  ])
  assert.deepEqual(search('missing'), [])
  assert.equal(search('').length, 3)
  // 模型数据没到时仍能搜分组，且不冒充「没有模型」
  assert.deepEqual(matchGroups(groups, undefined, 'free')[0].models, undefined)
})

test('groups with issues expand by default and stay expanded after recovery', () => {
  const first = mergeAutoExpanded(new Set(), [group('a', 50), group('b', 100)])
  assert.deepEqual([...first], ['a'])
  assert.equal(mergeAutoExpanded(first, [group('a', 100)]), first)
  assert.deepEqual([...mergeAutoExpanded(first, [group('b', 90)])], ['a', 'b'])
})

test('sections follow the configured order and keep uncategorized last', () => {
  const matches = matchGroups(
    ['a', 'b', 'c', 'd'].map((name) => group(name, 100)),
    {},
    ''
  )
  const sections = groupSections(
    matches,
    { a: 'Zeta', b: 'Alpha', c: ' First ' },
    ['First', 'Empty', 'First']
  )
  assert.deepEqual(
    sections.map((s) => [s.category, s.items.map((i) => i.group.group_name)]),
    [
      ['First', ['c']],
      ['Alpha', ['b']],
      ['Zeta', ['a']],
      ['', ['d']],
    ]
  )
})

test('polling extends the timeline and asks for a reload after a gap', () => {
  const history = {
    intervalMinutes: 5,
    history: [{ recorded_at: 1000, availability_rate: 100 }],
  }
  const at = (updated_at: number) => ({ ...group('a', 50), updated_at })

  assert.equal(appendLatestSample(history, at(1000)), history)
  assert.equal(appendLatestSample(history, group('a', 50)), history)
  assert.deepEqual(
    appendLatestSample(history, at(1300))?.history.map((point) => [
      point.recorded_at,
      point.availability_rate,
    ]),
    [
      [1000, 100],
      [1300, 50],
    ]
  )
  assert.equal(appendLatestSample(history, at(1900)), null)
})
