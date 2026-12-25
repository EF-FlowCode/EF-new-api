import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { createPortal } from 'react-dom'

// eflow: 标签组件把主按钮 / 摘要放进 AdminPage 标题行的插槽（portal）。
// 标题行只渲染当前标签提供的内容，切换标签时随标签卸载自动清空。

type SlotName = 'actions' | 'summary'
type Targets = Record<SlotName, HTMLElement | null>
type Ctx = { targets: Targets; setTarget: (name: SlotName, el: HTMLElement | null) => void }

const AdminActionsContext = createContext<Ctx | null>(null)

export function useAdminActionsTarget(): Ctx {
  const [targets, setTargets] = useState<Targets>({ actions: null, summary: null })
  // setTarget 必须引用稳定：AdminActionsSlot 的 ref 回调依赖它，
  // 否则每次渲染 ref 都换新函数 → 反复 detach/attach → setState 死循环。
  const setTarget = useCallback(
    (name: SlotName, el: HTMLElement | null) =>
      setTargets((prev) => (prev[name] === el ? prev : { ...prev, [name]: el })),
    []
  )
  return useMemo(() => ({ targets, setTarget }), [targets, setTarget])
}

export function AdminActionsProvider({ value, children }: { value: Ctx; children: ReactNode }) {
  return <AdminActionsContext.Provider value={value}>{children}</AdminActionsContext.Provider>
}

export function AdminActionsSlot({ name, className }: { name: SlotName; className?: string }) {
  const ctx = useContext(AdminActionsContext)
  const setTarget = ctx?.setTarget
  const ref = useCallback(
    (el: HTMLDivElement | null) => setTarget?.(name, el),
    [setTarget, name]
  )
  return <div ref={ref} className={className} />
}

function Portal({ name, children }: { name: SlotName; children: ReactNode }) {
  const ctx = useContext(AdminActionsContext)
  const target = ctx?.targets[name]
  return target ? createPortal(children, target) : null
}

/** 放进标题行右侧：最多 1 个主按钮 + 「⋯」菜单（AdminMoreMenu） */
export function AdminPageActions({ children }: { children: ReactNode }) {
  return <Portal name='actions'>{children}</Portal>
}

/** 标题后的一句动态摘要，如“75 个 · 启用 61” */
export function AdminPageSummary({ children }: { children: ReactNode }) {
  return <Portal name='summary'>{children}</Portal>
}
