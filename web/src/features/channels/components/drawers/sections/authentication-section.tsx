import { useState } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import {
  Copy,
  Eye,
  KeyRound,
  Link2,
  Loader2,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { ADD_MODE_OPTIONS, FIELD_DESCRIPTIONS } from '../../../constants'
import { getKeyPromptForType, type ChannelFormValues } from '../../../lib'
import { CodexOAuthDialog } from '../../dialogs/codex-oauth-dialog'
import { SectionCard } from './section-card'

type AuthenticationSectionProps = {
  isEditing: boolean
  isMultiKeyChannel: boolean
  isBatchMode: boolean
  channelId: number | null
  channelKey: string | null
  isRevealingKey: boolean
  onRevealKey: () => void
  onCopyKey: () => void
  onDeduplicateKeys: () => void
  isCodexCredentialRefreshing: boolean
  onRefreshCodexCredential: () => void
}

export function AuthenticationSection({
  isEditing,
  isMultiKeyChannel,
  isBatchMode,
  channelId,
  channelKey,
  isRevealingKey,
  onRevealKey,
  onCopyKey,
  onDeduplicateKeys,
  isCodexCredentialRefreshing,
  onRefreshCodexCredential,
}: AuthenticationSectionProps) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const [codexOAuthDialogOpen, setCodexOAuthDialogOpen] = useState(false)
  const currentType = useWatch({ control: form.control, name: 'type' })
  const awsKeyType = useWatch({ control: form.control, name: 'aws_key_type' })
  const keyMode = useWatch({ control: form.control, name: 'key_mode' })
  const multiKeyMode = useWatch({
    control: form.control,
    name: 'multi_key_mode',
  })
  const multiKeyType = useWatch({
    control: form.control,
    name: 'multi_key_type',
  })

  return (
    <SectionCard
      title={t('Authentication')}
      icon={<KeyRound className='h-4 w-4' />}
    >
      {!isEditing && (
        <FormField
          control={form.control}
          name='multi_key_mode'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Add Mode')}</FormLabel>
              <Select onValueChange={field.onChange} value={field.value}>
                <FormControl>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  {ADD_MODE_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {t(option.label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.BATCH_ADD)}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      <FormField
        control={form.control}
        name='key'
        render={({ field }) => {
          const keyPlaceholder = (() => {
            if (isEditing) {
              return t('Leave empty to keep existing key')
            }
            if (currentType === 33) {
              if (awsKeyType === 'api_key') {
                return isBatchMode
                  ? t('Enter API Key, one per line, format: APIKey|Region')
                  : t('Enter API Key, format: APIKey|Region')
              }
              return isBatchMode
                ? t(
                    'Enter key, one per line, format: AccessKey|SecretAccessKey|Region'
                  )
                : t('Enter key, format: AccessKey|SecretAccessKey|Region')
            }
            if (isBatchMode) {
              return t('Enter one key per line for batch creation')
            }
            return t(getKeyPromptForType(currentType))
          })()
          return (
            <FormItem>
              <FormLabel>{t('API Key *')}</FormLabel>
              <FormControl>
                <Textarea
                  placeholder={keyPlaceholder}
                  rows={isBatchMode ? 8 : 4}
                  {...field}
                />
              </FormControl>
              <div className='text-muted-foreground text-sm'>
                <div className='flex flex-col gap-2'>
                  <span>
                    {isEditing ? (
                      <>
                        {t(
                          'Enter new key to update, or leave empty to keep current key'
                        )}
                        {isMultiKeyChannel && (
                          <span className='text-warning mt-1 block'>
                            {t('Multi-key channel: Keys will be')}{' '}
                            {keyMode === 'replace'
                              ? t('replaced')
                              : t('appended')}
                          </span>
                        )}
                      </>
                    ) : isBatchMode ? (
                      t('Enter one API key per line for batch creation')
                    ) : (
                      t(FIELD_DESCRIPTIONS.KEY)
                    )}
                  </span>
                  {isBatchMode && (
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={onDeduplicateKeys}
                      className='w-fit'
                    >
                      <Trash2 className='mr-2 h-4 w-4' />
                      {t('Remove Duplicates')}
                    </Button>
                  )}
                </div>
              </div>
              {isEditing && (
                <div className='mt-4 space-y-3 rounded-lg border border-dashed p-4'>
                  <div className='flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between'>
                    <div>
                      <p className='text-sm font-medium'>{t('Current key')}</p>
                      <p className='text-muted-foreground text-xs'>
                        {t('Verification required to reveal the saved key.')}
                      </p>
                    </div>
                    <div className='flex items-center gap-2'>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={onRevealKey}
                        disabled={isRevealingKey}
                      >
                        {isRevealingKey ? (
                          <Loader2 className='mr-2 h-4 w-4 animate-spin' />
                        ) : (
                          <Eye className='mr-2 h-4 w-4' />
                        )}
                        {t('Reveal key')}
                      </Button>
                      <Button
                        type='button'
                        variant='ghost'
                        size='sm'
                        onClick={onCopyKey}
                        disabled={!channelKey}
                      >
                        <Copy className='mr-2 h-4 w-4' />
                        {t('Copy')}
                      </Button>
                    </div>
                  </div>
                  <Input
                    readOnly
                    value={channelKey ?? ''}
                    placeholder={t('Hidden — verify to reveal')}
                    className='font-mono'
                  />
                </div>
              )}
              <FormMessage />
            </FormItem>
          )
        }}
      />

      {currentType === 57 && (
        <div className='bg-muted/20 space-y-3 rounded-lg border p-4'>
          <div className='flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between'>
            <div className='space-y-0.5'>
              <div className='text-sm font-semibold'>
                {t('Codex Authorization')}
              </div>
              <div className='text-muted-foreground text-xs'>
                {t('Codex channels use an OAuth JSON credential as the key.')}
              </div>
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => setCodexOAuthDialogOpen(true)}
              >
                <Link2 className='mr-2 h-4 w-4' />
                {t('Authorize')}
              </Button>
              {isEditing && channelId && (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={onRefreshCodexCredential}
                  disabled={isCodexCredentialRefreshing}
                >
                  {isCodexCredentialRefreshing ? (
                    <Loader2 className='mr-2 h-4 w-4 animate-spin' />
                  ) : (
                    <RefreshCw className='mr-2 h-4 w-4' />
                  )}
                  {isCodexCredentialRefreshing
                    ? t('Refreshing...')
                    : t('Refresh credential')}
                </Button>
              )}
            </div>
          </div>
          <Alert>
            <AlertDescription>
              {t(
                'If authorization succeeds, the generated JSON will be inserted into the key field. You still need to save the channel to persist it.'
              )}
            </AlertDescription>
          </Alert>
        </div>
      )}

      <CodexOAuthDialog
        open={codexOAuthDialogOpen}
        onOpenChange={setCodexOAuthDialogOpen}
        onKeyGenerated={(key) => {
          form.setValue('key', key, { shouldDirty: true })
        }}
      />

      {isEditing && isMultiKeyChannel && (
        <FormField
          control={form.control}
          name='key_mode'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Key Update Mode')}</FormLabel>
              <Select onValueChange={field.onChange} value={field.value}>
                <FormControl>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value='append'>
                    {t('Append to existing keys')}
                  </SelectItem>
                  <SelectItem value='replace'>
                    {t('Replace all existing keys')}
                  </SelectItem>
                </SelectContent>
              </Select>
              <FormDescription>
                {field.value === 'replace'
                  ? t('Replace mode: Will completely replace all existing keys')
                  : t(
                      'Append mode: New keys will be added to the end of the existing key list'
                    )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {(isMultiKeyChannel ||
        (!isEditing && multiKeyMode === 'multi_to_single')) && (
        <FormField
          control={form.control}
          name='multi_key_type'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Multi-Key Strategy')}</FormLabel>
              <Select onValueChange={field.onChange} value={field.value}>
                <FormControl>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value='random'>{t('Random')}</SelectItem>
                  <SelectItem value='polling'>{t('Polling')}</SelectItem>
                </SelectContent>
              </Select>
              <FormDescription>
                {multiKeyType === 'polling' ? (
                  <span className='text-warning'>
                    {t(
                      'Polling mode requires Redis and memory cache, otherwise performance will be significantly degraded'
                    )}
                  </span>
                ) : (
                  t('Randomly select a key from the pool for each request')
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}
    </SectionCard>
  )
}
