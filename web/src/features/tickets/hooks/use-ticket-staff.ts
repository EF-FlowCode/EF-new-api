import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { fetchTicketStaff } from '../api'
import { indexTicketStaff } from '../lib/ticket-assignment'
import type { TicketStaffUser } from '../types'

export const TICKET_STAFF_QUERY_KEY = ['tickets', 'staff'] as const

const EMPTY_STAFF: TicketStaffUser[] = []

export type TicketStaffState = {
  /** 可指派的负责人，后端按角色从高到低、ID 从小到大排好 */
  staff: TicketStaffUser[]
  staffById: ReadonlyMap<number, TicketStaffUser>
  isLoading: boolean
  isError: boolean
}

/**
 * eflow: 工单负责人列表。列表页和详情页共用一份缓存，列表每行的负责人名字都从这里查，
 * 不逐行请求。只在管理端启用；加载失败时不打断页面，负责人退化为显示 #ID。
 */
export function useTicketStaff(enabled: boolean): TicketStaffState {
  const query = useQuery({
    queryKey: TICKET_STAFF_QUERY_KEY,
    queryFn: ({ signal }) => fetchTicketStaff(signal),
    enabled,
    staleTime: 5 * 60 * 1000,
    retry: false,
    meta: { handlesServerError: true },
  })
  const staff = query.data ?? EMPTY_STAFF
  const staffById = useMemo(() => indexTicketStaff(staff), [staff])

  return {
    staff,
    staffById,
    isLoading: enabled && query.isLoading,
    isError: query.isError,
  }
}
