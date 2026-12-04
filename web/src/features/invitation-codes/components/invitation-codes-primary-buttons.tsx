import { Eraser, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { useInvitationCodes } from './invitation-codes-provider'

export function InvitationCodesPrimaryButtons() {
  const { t } = useTranslation()
  const { setOpen, setCurrentRow } = useInvitationCodes()
  return (
    <>
      <Button
        variant='outline'
        size='sm'
        className='text-destructive hover:text-destructive'
        onClick={() => setOpen('clear-invalid')}
      >
        <Eraser className='h-4 w-4' />
        {t('Clear invalid codes')}
      </Button>
      <Button
        size='sm'
        onClick={() => {
          setCurrentRow(null)
          setOpen('create')
        }}
      >
        <Plus className='h-4 w-4' />
        {t('Create code')}
      </Button>
    </>
  )
}
