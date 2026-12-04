import React, { useCallback, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { INVITATION_CODES_QUERY_KEY } from '../lib'
import type { InvitationCode } from '../types'

export type InvitationCodesDialogType =
  | 'create'
  | 'update'
  | 'usages'
  | 'delete'
  | 'clear-invalid'

type InvitationCodesContextType = {
  open: InvitationCodesDialogType | null
  setOpen: (type: InvitationCodesDialogType | null) => void
  /** 行操作针对的邀请码；弹窗关闭后保留，避免关闭动画期间内容闪空 */
  currentRow: InvitationCode | null
  setCurrentRow: (row: InvitationCode | null) => void
  /** 写操作成功后重新请求列表（当前页按当前参数刷新，其它页缓存一并作废） */
  refresh: () => Promise<void>
}

const InvitationCodesContext =
  React.createContext<InvitationCodesContextType | null>(null)

export function InvitationCodesProvider({
  children,
}: {
  children: React.ReactNode
}) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState<InvitationCodesDialogType | null>(null)
  const [currentRow, setCurrentRow] = useState<InvitationCode | null>(null)

  const refresh = useCallback(
    () =>
      queryClient.invalidateQueries({ queryKey: INVITATION_CODES_QUERY_KEY }),
    [queryClient]
  )

  return (
    <InvitationCodesContext
      value={{ open, setOpen, currentRow, setCurrentRow, refresh }}
    >
      {children}
    </InvitationCodesContext>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export function useInvitationCodes() {
  const context = React.useContext(InvitationCodesContext)
  if (!context) {
    throw new Error(
      'useInvitationCodes has to be used within <InvitationCodesProvider>'
    )
  }
  return context
}
