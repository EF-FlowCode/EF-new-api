// eflow: 批量返还页的勾选集合运算、结果筛选和按钮可用条件，全部是纯函数。
import type { RefundMode } from './refund-requests'
import type {
  BillingAnomalyItem,
  RefundCandidate,
  RefundItem,
  RefundView,
} from './refunds'

// log_id -> amount typed in the display currency; '' returns the full charge.
export type RefundPicks = Record<number, string>

export function eligibleCandidates(items: RefundCandidate[]) {
  return items.filter((item) => item.status === 'eligible')
}

export function togglePick(
  picks: RefundPicks,
  logID: number,
  checked: boolean
): RefundPicks {
  const next = { ...picks }
  if (checked) next[logID] = next[logID] ?? ''
  else delete next[logID]
  return next
}

// 全选只覆盖可返还的记录，已填的金额保留；取消全选清空。
export function selectAllPicks(
  picks: RefundPicks,
  eligible: RefundCandidate[],
  checked: boolean
): RefundPicks {
  return checked
    ? Object.fromEntries(
        eligible.map((item) => [item.log_id, picks[item.log_id] ?? ''])
      )
    : {}
}

export function setPickAmount(
  picks: RefundPicks,
  logID: number,
  text: string
): RefundPicks {
  return { ...picks, [logID]: text }
}

// Pasted request IDs are the operator's pick list: preselect the eligible ones.
export function preselectPicks(
  items: RefundCandidate[],
  requestIDs: string[]
): RefundPicks {
  if (!requestIDs.length) return {}
  return Object.fromEntries(
    eligibleCandidates(items).map((item) => [item.log_id, ''])
  )
}

export function isAllPicked(picks: RefundPicks, eligible: RefundCandidate[]) {
  return eligible.length > 0 && Object.keys(picks).length === eligible.length
}

export function filterRefundItems(items: RefundItem[], itemFilter: string) {
  return items.filter(
    (item) =>
      itemFilter === 'all' ||
      (itemFilter === 'eligible'
        ? item.status === 'eligible'
        : item.status !== 'eligible')
  )
}

// 有可返还记录时默认看可返还的，否则直接看被跳过的原因。
export function defaultItemFilter(view: Pick<RefundView, 'count'>) {
  return view.count ? 'eligible' : 'skipped'
}

// 只有仍是预览状态且有可返还记录的批次才出现确认勾选和执行按钮。
export function canExecuteRefund(
  view: Pick<RefundView, 'status' | 'count'> | null
) {
  return view?.status === 'preview' && view.count > 0
}

// 异常计费模式要先从列表转入记录，才出现原因输入和预览按钮。
export function showsPreviewControls(mode: RefundMode, anomalyCount: number) {
  return mode !== 'anomalies' || anomalyCount > 0
}

export function isPreviewDisabled(input: {
  busy: boolean
  reason: string
  mode: RefundMode
  pickedCount: number
}) {
  return (
    input.busy ||
    !input.reason.trim() ||
    (input.mode === 'manual' && !input.pickedCount)
  )
}

export function toggleLogID(
  picked: ReadonlySet<number>,
  logID: number,
  checked: boolean
) {
  const next = new Set(picked)
  if (checked) next.add(logID)
  else next.delete(logID)
  return next
}

export function sortedLogIDs(picked: ReadonlySet<number>) {
  return [...picked].sort((a, b) => a - b)
}

export function pickedAnomalyQuota(
  refundable: BillingAnomalyItem[],
  picked: ReadonlySet<number>
) {
  return refundable
    .filter((item) => picked.has(item.log_id))
    .reduce((sum, item) => sum + item.quota, 0)
}

// ---------------------------------------------------------------------------
// 结果区状态：当前批次 / 历史批次列表 / 结果筛选 / 「已确认」勾选
// ---------------------------------------------------------------------------

export type RefundScreenState = {
  view: RefundView | null
  historyOpen: boolean
  itemFilter: string
  confirmed: boolean
  // 每次展示批次都加一，结果表用它重置本地分页。
  viewSeq: number
}

export type RefundScreenAction =
  | { type: 'show-view'; view: RefundView }
  | { type: 'show-history' }
  | { type: 'back' }
  | { type: 'set-item-filter'; itemFilter: string }
  | { type: 'set-confirmed'; confirmed: boolean }

export const initialRefundScreen: RefundScreenState = {
  view: null,
  historyOpen: false,
  itemFilter: 'eligible',
  confirmed: false,
  viewSeq: 0,
}

export function refundScreenReducer(
  state: RefundScreenState,
  action: RefundScreenAction
): RefundScreenState {
  switch (action.type) {
    case 'show-view':
      // 任何一次展示批次（预览、执行结果、刷新、从历史打开）都撤销「已确认」，
      // 要执行必须对着当前这份数据重新勾选。
      return {
        view: action.view,
        historyOpen: false,
        itemFilter: defaultItemFilter(action.view),
        confirmed: false,
        viewSeq: state.viewSeq + 1,
      }
    case 'show-history':
      return { ...state, view: null, historyOpen: true }
    case 'back':
      return { ...state, view: null, historyOpen: false }
    case 'set-item-filter':
      return { ...state, itemFilter: action.itemFilter }
    case 'set-confirmed':
      return { ...state, confirmed: action.confirmed }
  }
}
