import { ChevronDown, Globe, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useStatus } from '@/hooks/use-status'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { CopyButton } from '@/components/copy-button'
import { LoadingState } from '@/components/loading-state'
import { useApiInfo } from '@/features/dashboard/hooks/use-status-data'
import { resolveApiAddresses } from '../lib/api-addresses'
import { useApiKeys } from './api-keys-provider'

function ApiAddressesPopover() {
  const { t } = useTranslation()
  const { status, loading } = useStatus()
  const { items } = useApiInfo()
  const addresses = resolveApiAddresses({
    items,
    serverAddress: status?.server_address,
    origin: window.location.origin,
    t,
  })

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant='outline' size='sm'>
          <Globe aria-hidden='true' />
          {t('API Addresses')}
          <ChevronDown aria-hidden='true' />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align='end'
        className='max-h-[min(28rem,var(--radix-popover-content-available-height))] w-96 max-w-[calc(100vw-2rem)] overflow-y-auto p-3'
      >
        <p className='mb-2 text-sm font-medium'>{t('API Addresses')}</p>
        {loading ? (
          <LoadingState inline size='sm' message={t('Loading...')} />
        ) : (
          <ul className='space-y-1.5'>
            {addresses.map((address) => (
              <li
                key={address.url}
                className='bg-muted/50 flex items-start gap-2 rounded-md p-2'
              >
                <div className='min-w-0 flex-1 space-y-1'>
                  <p className='text-sm font-medium break-all'>
                    {address.route}
                  </p>
                  <code className='block text-xs break-all select-text'>
                    {address.url}
                  </code>
                  {address.description && (
                    <p className='text-muted-foreground text-xs break-words'>
                      {address.description}
                    </p>
                  )}
                </div>
                <CopyButton
                  value={address.url}
                  className='size-7'
                  iconClassName='size-3.5'
                  tooltip={t('Copy API URL')}
                  aria-label={`${t('Copy API URL')}: ${address.url}`}
                />
              </li>
            ))}
          </ul>
        )}
      </PopoverContent>
    </Popover>
  )
}

export function ApiKeysPrimaryButtons() {
  const { t } = useTranslation()
  const { setOpen } = useApiKeys()
  return (
    <div className='flex flex-wrap gap-2'>
      <ApiAddressesPopover />
      <Button size='sm' onClick={() => setOpen('create')}>
        <Plus className='h-4 w-4' />
        {t('Create API Key')}
      </Button>
    </div>
  )
}
