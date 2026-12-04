import { isWorkspaceId, type WorkspaceId } from './workspace-resolution'

// eflow: “上一次所在的工作区”的记录。内存里一份（供 useSyncExternalStore 订阅），
// sessionStorage 里一份（刷新后仍在；按标签页隔离，关掉标签页就忘）。
// 浏览器禁用存储时只剩内存那份，不报错。

const STORAGE_KEY = 'eflow:sidebar-workspace'

type WorkspaceStorage = Pick<Storage, 'getItem' | 'setItem'>

export type WorkspaceMemory = {
  get: () => WorkspaceId | null
  set: (workspaceId: WorkspaceId) => void
  subscribe: (listener: () => void) => () => void
}

export function createWorkspaceMemory(
  getStorage: () => WorkspaceStorage | null
): WorkspaceMemory {
  let loaded = false
  let current: WorkspaceId | null = null
  const listeners = new Set<() => void>()

  const load = () => {
    if (loaded) return
    loaded = true
    try {
      const stored = getStorage()?.getItem(STORAGE_KEY)
      if (isWorkspaceId(stored)) current = stored
    } catch {
      // 存储不可用：按没有记录处理
    }
  }

  return {
    get: () => {
      load()
      return current
    },
    set: (workspaceId) => {
      load()
      if (current === workspaceId) return
      current = workspaceId
      try {
        getStorage()?.setItem(STORAGE_KEY, workspaceId)
      } catch {
        // 存储不可用：只记在内存里
      }
      listeners.forEach((listener) => listener())
    },
    subscribe: (listener) => {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
  }
}

export const workspaceMemory = createWorkspaceMemory(() =>
  typeof window === 'undefined' ? null : window.sessionStorage
)
