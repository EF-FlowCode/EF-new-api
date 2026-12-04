import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { formatTimestampToDate } from '@/lib/format'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { fetchInvitationCodeUsages } from '../api'
import type { InvitationCode, InvitationCodeUsage } from '../types'

type UsagesDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  record: InvitationCode | null
}

export function UsagesDialog({
  open,
  onOpenChange,
  record,
}: UsagesDialogProps) {
  const { t } = useTranslation()
  const [loading, setLoading] = useState(false)
  const [usages, setUsages] = useState<InvitationCodeUsage[]>([])

  useEffect(() => {
    if (!open || !record) return
    // async fetch 之前的合法同步 loading
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setLoading(true)
    fetchInvitationCodeUsages(record.id)
      .then((data) => setUsages(data))
      .catch((e) =>
        toast.error(getRequestErrorMessage(e, t('Failed to load usages')))
      )
      .finally(() => setLoading(false))
  }, [open, record, t])

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>{t('Usage history')}</DialogTitle>
          <DialogDescription>
            {record ? t('Code: {{code}}', { code: record.code }) : ''}
          </DialogDescription>
        </DialogHeader>
        <div className='max-h-[60vh] overflow-y-auto'>
          {loading ? (
            <Skeleton className='h-32 w-full' />
          ) : usages.length === 0 ? (
            <div className='text-muted-foreground py-8 text-center text-sm'>
              {t('No usage records')}
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className='w-24'>{t('User ID')}</TableHead>
                  <TableHead>{t('Username')}</TableHead>
                  <TableHead className='w-44'>{t('Used at')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {usages.map((u) => (
                  <TableRow key={u.id}>
                    <TableCell className='font-mono'>{u.user_id}</TableCell>
                    <TableCell>{u.username || '—'}</TableCell>
                    <TableCell className='text-muted-foreground text-xs'>
                      {formatTimestampToDate(u.used_time)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
