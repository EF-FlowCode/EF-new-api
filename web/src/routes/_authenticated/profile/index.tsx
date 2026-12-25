import z from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { Profile } from '@/features/profile'
import { PROFILE_TABS } from '@/features/profile/constants'

const profileSearchSchema = z.object({
  tab: z.enum(PROFILE_TABS).optional().catch(undefined),
})

export const Route = createFileRoute('/_authenticated/profile/')({
  validateSearch: profileSearchSchema,
  component: Profile,
})
