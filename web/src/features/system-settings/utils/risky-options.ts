// eflow: 保存后立即生效、误操作会把人锁在外面或让对外行为突变的少数设置项。
// 保存这些项且值确实往危险方向变化时，先弹确认框写明后果（见 use-update-option）。
// 清单宁少勿滥：能立刻改回来、且不影响管理员自己登录的开关不放进来。

type RiskyDirection = 'enabled' | 'disabled'

type RiskyRule = {
  key: string
  /** 值变成哪个方向时需要确认。 */
  direction: RiskyDirection
  /** 后果说明，英文原文即 i18n key。 */
  consequence: string
}

const RISKY_RULES: RiskyRule[] = [
  {
    key: 'PasswordLoginEnabled',
    direction: 'disabled',
    consequence:
      'Password login will be turned off. Accounts without a linked third-party login, including administrators, will no longer be able to sign in.',
  },
  {
    key: 'RegisterEnabled',
    direction: 'disabled',
    consequence:
      'Registration will be closed. New users will not be able to sign up by any method.',
  },
  {
    key: 'SelfUseModeEnabled',
    direction: 'enabled',
    consequence:
      'Self-use mode will be turned on. Models without a configured price become available and are billed at the default ratio, and the sign-up link is hidden on the sign-in page.',
  },
  {
    key: 'SelfUseModeEnabled',
    direction: 'disabled',
    consequence:
      'Self-use mode will be turned off. Requests to models without a configured price will be rejected.',
  },
  {
    key: 'LogConsumeEnabled',
    direction: 'disabled',
    consequence:
      'Usage logging will be turned off. Requests will no longer be written to the usage log, leaving a gap in the audit trail that cannot be filled in later.',
  },
]

export type RiskyChange = { key: string; consequence: string }

type OptionUpdate = { key: string; value: unknown }
type SavedOption = { key: string; value: string }

function toBoolean(value: unknown): boolean {
  return value === true || value === 'true' || value === '1' || value === 1
}

/**
 * 从一次保存请求里挑出需要二次确认的改动。只有值相对当前已保存的值确实变了、
 * 且变化方向命中规则才算；当前值未知（设置还没加载到）时按「变了」处理。
 */
export function findRiskyChanges(
  updates: OptionUpdate[],
  saved: SavedOption[] | undefined
): RiskyChange[] {
  const savedByKey = new Map((saved ?? []).map((item) => [item.key, item]))

  return updates.flatMap((update) => {
    const next: RiskyDirection = toBoolean(update.value)
      ? 'enabled'
      : 'disabled'
    const current = savedByKey.get(update.key)
    if (current && toBoolean(current.value) === (next === 'enabled')) {
      return []
    }

    return RISKY_RULES.filter(
      (rule) => rule.key === update.key && rule.direction === next
    ).map((rule) => ({ key: rule.key, consequence: rule.consequence }))
  })
}

/** 用户在二次确认框里点了取消：保存没有发出，调用方不需要提示错误。 */
export class SaveCancelledError extends Error {
  constructor() {
    super('Save cancelled')
    this.name = 'SaveCancelledError'
  }
}

type PendingConfirmation = {
  changes: RiskyChange[]
  resolve: (confirmed: boolean) => void
}

/**
 * 二次确认的请求队列：保存逻辑调用 request() 等结果，页面上挂的确认框读 pending()
 * 并用 answer() 回答。没有任何确认框挂载时（不在系统设置页面里）直接放行。
 */
export function createRiskConfirmStore() {
  let pending: PendingConfirmation | null = null
  let hosts = 0
  const listeners = new Set<() => void>()
  const notify = () => listeners.forEach((listener) => listener())

  return {
    request(changes: RiskyChange[]): Promise<boolean> {
      if (hosts === 0) return Promise.resolve(true)
      // 上一个确认还没回答就来了新的：旧的按取消处理
      pending?.resolve(false)
      return new Promise<boolean>((resolve) => {
        pending = { changes, resolve }
        notify()
      })
    },
    answer(confirmed: boolean) {
      const current = pending
      if (!current) return
      pending = null
      current.resolve(confirmed)
      notify()
    },
    pending: () => pending?.changes ?? null,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    /** 确认框挂载时登记，返回卸载时调用的注销函数。 */
    registerHost() {
      hosts += 1
      return () => {
        hosts -= 1
        if (hosts === 0) {
          pending?.resolve(false)
          pending = null
        }
      }
    },
  }
}

export const riskConfirmStore = createRiskConfirmStore()
