import z from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { TopupHistory } from '@/features/topup-history'

const topupHistorySearchSchema = z.object({
  page: z.number().int().positive().optional().catch(1),
  pageSize: z.number().int().positive().optional().catch(20),
  filter: z.string().optional().catch(''),
  userId: z.number().int().positive().optional().catch(undefined),
  status: z
    .enum(['success', 'pending', 'failed', 'expired'])
    .optional()
    .catch(undefined),
  startTime: z.number().int().positive().optional().catch(undefined),
  endTime: z.number().int().positive().optional().catch(undefined),
  // 直接打开开票面板（工单页的「申请发票」链接到这里）
  invoice: z.boolean().optional().catch(undefined),
})

export const Route = createFileRoute('/_authenticated/topup-history/')({
  validateSearch: topupHistorySearchSchema,
  component: TopupHistory,
})
