import { cn } from '@/lib/utils'

/** 操作列统一用这个列 id，表格据此把它固定在右侧。 */
const ACTIONS_COLUMN_ID = 'actions'

// 固定单元格必须是实底色，否则下面滚过的内容会透出来；颜色与整行各状态保持一致。
const PINNED =
  'bg-background sticky end-0 z-[1] shadow-[inset_1px_0_0_var(--border)]'
const PINNED_ROW =
  '[tr:hover>&]:bg-[color-mix(in_srgb,var(--muted)_50%,var(--background))] [tr[data-state=selected]>&]:bg-muted'
// 与 DISABLED_ROW_DESKTOP 的灰底一致
const PINNED_DISABLED_ROW =
  'bg-[color-mix(in_srgb,var(--muted)_85%,var(--background))] [tr:hover>&]:bg-muted dark:bg-[color-mix(in_srgb,var(--color-zinc-700)_55%,var(--background))] dark:[tr:hover>&]:bg-[color-mix(in_srgb,var(--color-zinc-700)_70%,var(--background))]'

/**
 * eflow: 表格比内容区宽时会横向滚动，操作列固定在右侧，按钮不会被藏住。
 * 所有带操作列的表格的 TableHead / TableCell 都要用它，不要各写各的 sticky。
 */
export function pinnedActionsHead(columnId: string, className?: string) {
  return cn(className, columnId === ACTIONS_COLUMN_ID && PINNED)
}

export function pinnedActionsCell(
  columnId: string,
  options: { disabled?: boolean; className?: string } = {}
) {
  return cn(
    options.className,
    columnId === ACTIONS_COLUMN_ID && [
      PINNED,
      options.disabled ? PINNED_DISABLED_ROW : PINNED_ROW,
    ]
  )
}
