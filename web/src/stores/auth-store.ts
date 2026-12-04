import { create } from 'zustand'

export type UserPermissions = {
  sidebar_settings?: boolean
  sidebar_modules?: Record<string, unknown>
}

export interface AuthUser {
  id: number
  username: string
  display_name?: string
  email?: string
  role: number
  status?: number
  group?: string
  quota?: number
  used_quota?: number
  request_count?: number
  aff_code?: string
  aff_count?: number
  aff_quota?: number
  aff_history_quota?: number
  inviter_id?: number
  github_id?: string
  oidc_id?: string
  wechat_id?: string
  telegram_id?: string
  linux_do_id?: string
  setting?: Record<string, unknown> | string
  stripe_customer?: string
  sidebar_modules?: string
  permissions?: UserPermissions
  /**
   * eflow: 账号触发了风控且用户还没确认过。只由 /api/user/self 返回，后端刻意不给
   * 时间和命中的规则；确认（POST /api/user/risk_warning/ack）后变回 false。
   */
  risk_warning_pending?: boolean
}

interface AuthState {
  auth: {
    user: AuthUser | null
    setUser: (user: AuthUser | null) => void
    reset: () => void
  }
}

export const useAuthStore = create<AuthState>()((set) => {
  // Restore user info from localStorage
  const initUser = (() => {
    try {
      if (typeof window !== 'undefined') {
        const saved = window.localStorage.getItem('user')
        return saved ? JSON.parse(saved) : null
      }
    } catch {
      // Clear dirty data when parsing fails; storage itself may be unavailable.
      try {
        if (typeof window !== 'undefined') {
          window.localStorage.removeItem('user')
        }
      } catch {
        /* empty */
      }
    }
    return null
  })()

  return {
    auth: {
      user: initUser,
      setUser: (user) =>
        set((state) => {
          // Persist user to localStorage; a disabled or full storage must not
          // stop the in-memory session from updating.
          try {
            if (typeof window !== 'undefined') {
              if (user) {
                window.localStorage.setItem('user', JSON.stringify(user))
              } else {
                window.localStorage.removeItem('user')
              }
            }
          } catch {
            /* empty */
          }
          return { ...state, auth: { ...state.auth, user } }
        }),
      reset: () =>
        set((state) => {
          try {
            if (typeof window !== 'undefined') {
              window.localStorage.removeItem('user')
            }
          } catch {
            /* empty */
          }
          return {
            ...state,
            auth: { ...state.auth, user: null },
          }
        }),
    },
  }
})
