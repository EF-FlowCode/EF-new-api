import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'

function readSource(relativePath: string): string {
  return readFileSync(new URL(relativePath, import.meta.url), 'utf8')
}

function exportedFunction(source: string, name: string): string {
  const start = source.indexOf(`export async function ${name}(`)
  assert.notEqual(start, -1, `missing ${name}`)
  const nextExport = source.indexOf('\nexport ', start + 1)
  return source.slice(start, nextExport === -1 ? undefined : nextExport)
}

describe('paginated request ownership contract', () => {
  it('gives every independently paginated data flow its own latest-request slot', () => {
    // 风险中心的五张分页表已改用 useServerTable：各占一个 query key 和一组 URL
    // 参数前缀，过期请求由 React Query 取消，AbortSignal 透传到各自的列表接口。
    const riskTables = [
      [
        'distribution/subjects-table.tsx',
        'RiskSubject',
        'subjects',
        'subjects',
        'fetchSubjects',
      ],
      [
        'distribution/incidents-table.tsx',
        'RiskIncident',
        'distribution-incidents',
        'distributionIncidents',
        'fetchIncidents',
      ],
      [
        'moderation/moderation-incidents-table.tsx',
        'ModerationIncident',
        'moderation-incidents',
        'moderationIncidents',
        'fetchModerationIncidents',
      ],
      [
        'enforcement/enforcement-counters-table.tsx',
        'EnforcementCounter',
        'enforcement-counters',
        'enforcementCounters',
        'fetchEnforcementCounters',
      ],
      [
        'enforcement/enforcement-incidents-table.tsx',
        'EnforcementIncident',
        'enforcement-incidents',
        'enforcementIncidents',
        'fetchEnforcementIncidents',
      ],
    ] as const

    for (const [file, rowType, queryName, paramPrefix, fetcher] of riskTables) {
      const source = readSource(`../../features/risk-center/components/${file}`)
      assert.match(source, new RegExp(`useServerTable<${rowType}>\\(`))
      assert.match(
        source,
        new RegExp(`queryKey: \\['risk-center', '${queryName}'\\]`)
      )
      assert.match(source, new RegExp(`paramPrefix: '${paramPrefix}'`))
      assert.match(
        source,
        new RegExp(`${fetcher}\\(\\s*\\{[^}]*\\},\\s*signal\\s*\\)`)
      )
    }
  })

  it('keeps the same guarantees for lists built on the server table kit', () => {
    // 充值账单已改用 useServerTable：每组查询参数各占一个 query key，
    // 过期请求由 React Query 取消且不会覆盖新结果；补单后刷新的是当前参数。
    const serverTable = readSource('./use-server-table.ts')
    const topupTable = readSource(
      '../../features/topup-history/components/topup-history-table.tsx'
    )

    assert.match(serverTable, /queryKey: \[\.\.\.queryKey, params\]/)
    assert.match(
      serverTable,
      /queryFn: \(\{ signal \}\) => queryFn\(params, signal\)/
    )
    assert.match(topupTable, /useServerTable<TopupRecord>\(/)
    assert.match(topupTable, /fetchTopups\(\s*\{[^}]*\},\s*signal\s*\)/)
    assert.match(topupTable, /await controller\.refresh\(\)/)

    // 邀请码管理页同样改用 useServerTable；写操作在表格之外的弹窗里，
    // 成功后按查询 key 前缀作废缓存，当前页按当前参数重新取数。
    const invitationTable = readSource(
      '../../features/invitation-codes/components/invitation-codes-table.tsx'
    )
    const invitationProvider = readSource(
      '../../features/invitation-codes/components/invitation-codes-provider.tsx'
    )
    assert.match(invitationTable, /useServerTable<InvitationCode>\(/)
    assert.match(invitationTable, /queryKey: INVITATION_CODES_QUERY_KEY,/)
    assert.match(
      invitationTable,
      /fetchInvitationCodes\(\s*\{[^}]*\},\s*signal\s*\)/
    )
    assert.match(
      invitationProvider,
      /invalidateQueries\(\{ queryKey: INVITATION_CODES_QUERY_KEY \}\)/
    )
  })

  it('passes an AbortSignal through every protected list API', () => {
    const invitationApi = readSource('../../features/invitation-codes/api.ts')
    const riskApi = readSource('../../features/risk-center/api.ts')
    const topupApi = readSource('../../features/topup-history/api.ts')
    const protectedApis = [
      [invitationApi, 'fetchInvitationCodes'],
      [topupApi, 'fetchTopups'],
      [riskApi, 'fetchSubjects'],
      [riskApi, 'fetchIncidents'],
      [riskApi, 'fetchModerationIncidents'],
      [riskApi, 'fetchEnforcementCounters'],
      [riskApi, 'fetchEnforcementIncidents'],
    ] as const

    for (const [source, name] of protectedApis) {
      const functionSource = exportedFunction(source, name)
      assert.match(functionSource, /signal\?: AbortSignal/)
      assert.match(
        functionSource,
        /\.\.\.CALLER_HANDLED_REQUEST_CONFIG,\s*signal/
      )
    }
  })

  it('keeps the page-range correction callback referentially stable', () => {
    const source = readSource('../../hooks/use-table-url-state.ts')

    assert.match(source, /const ensurePageInRange = useCallback\(/)
    assert.match(source, /\[navigate, resolvedPaginationCfg, search\]/)
  })
})
