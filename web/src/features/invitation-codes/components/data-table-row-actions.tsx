import { Copy, History, MoreHorizontal, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { updateInvitationCode } from '../api'
import { INVITATION_CODE_STATUS, type InvitationCode } from '../types'
import { useInvitationCodes } from './invitation-codes-provider'

export function DataTableRowActions({ record }: { record: InvitationCode }) {
  const { t } = useTranslation()
  const { copyToClipboard } = useCopyToClipboard({ notify: false })
  const { setOpen, setCurrentRow, refresh } = useInvitationCodes()
  const isEnabled = record.status === INVITATION_CODE_STATUS.ENABLED

  const openDialog = (type: 'usages' | 'update' | 'delete') => {
    setCurrentRow(record)
    setOpen(type)
  }

  const handleCopy = async () => {
    if (await copyToClipboard(record.code)) {
      toast.success(t('Copied to clipboard'))
    } else {
      toast.error(t('Copy failed; please copy manually'))
    }
  }

  // 后端没有「只改状态」的接口，切换启用 / 禁用要把其余字段原样带回去
  const handleToggleStatus = async () => {
    try {
      await updateInvitationCode({
        id: record.id,
        name: record.name,
        max_uses: record.max_uses,
        owner_user_id: record.owner_user_id,
        expired_time: record.expired_time,
        status: isEnabled
          ? INVITATION_CODE_STATUS.DISABLED
          : INVITATION_CODE_STATUS.ENABLED,
      })
      toast.success(t('Operation succeeded'))
      void refresh()
    } catch (error) {
      toast.error(getRequestErrorMessage(error, t('Operation failed')))
    }
  }

  return (
    <div className='flex items-center gap-1'>
      <Button size='sm' variant='outline' onClick={() => void handleCopy()}>
        <Copy className='mr-1.5 h-3 w-3' />
        {t('Copy')}
      </Button>
      <Button size='sm' variant='ghost' onClick={() => openDialog('usages')}>
        <History className='mr-1.5 h-3 w-3' />
        {t('Usages')}
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button size='icon' variant='ghost' className='h-8 w-8'>
            <MoreHorizontal className='h-3.5 w-3.5' />
            <span className='sr-only'>{t('Open menu')}</span>
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end'>
          <DropdownMenuItem onClick={() => openDialog('update')}>
            {t('Edit')}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => void handleToggleStatus()}>
            {isEnabled ? t('Disable') : t('Enable')}
          </DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => openDialog('delete')}
            className='text-destructive focus:text-destructive'
          >
            <Trash2 className='mr-1.5 h-3 w-3' />
            {t('Delete')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}
