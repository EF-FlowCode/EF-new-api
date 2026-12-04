// eflow: 批量返还的条件表单（三种模式共用一份：时间范围在筛选/手动之间共享，
// 「包含客户端断开」和返还原因三种模式共用）。
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import {
  defaultRefundConditions,
  refundConditionsSchema,
  type RefundConditions,
} from '../lib/refund-conditions'
import { REFUND_EXCLUDE_GROUPS_KEY } from '../lib/refunds'

export function useRefundConditions() {
  const [defaultValues] = useState(() =>
    defaultRefundConditions(
      localStorage.getItem(REFUND_EXCLUDE_GROUPS_KEY) ?? ''
    )
  )
  const form = useForm<RefundConditions>({
    resolver: zodResolver(refundConditionsSchema),
    defaultValues,
  })

  // 校验是点按钮时按当前模式触发的；之后任何一处改动都先撤掉旧的校验提示，
  // 下次点按钮再重新校验，避免改完了还挂着过期的错误。
  useEffect(() => {
    const subscription = form.watch(() => form.clearErrors())
    return () => subscription.unsubscribe()
  }, [form])

  return form
}
