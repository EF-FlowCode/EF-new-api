import { useFormContext, useWatch } from 'react-hook-form'
import { Server } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { FIELD_DESCRIPTIONS, FIELD_PLACEHOLDERS } from '../../../constants'
import type { ChannelFormValues } from '../../../lib'
import { SectionCard } from './section-card'

/**
 * Name, status and the OpenAI organization. The channel type is chosen in the
 * provider picker (drawer header → Change provider), not here.
 */
export function BasicInfoSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })

  return (
    <SectionCard
      title={t('Basic Information')}
      icon={<Server className='h-4 w-4' />}
    >
      <FormField
        control={form.control}
        name='name'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Name *')}</FormLabel>
            <FormControl>
              <Input placeholder={t(FIELD_PLACEHOLDERS.NAME)} {...field} />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name='status'
        render={({ field }) => (
          <FormItem className='flex items-center justify-between rounded-lg border px-4 py-3'>
            <div className='space-y-0.5'>
              <FormLabel>{t('Enabled')}</FormLabel>
              <FormDescription className='text-xs'>
                {t('Enable or disable this channel')}
              </FormDescription>
            </div>
            <FormControl>
              <Switch
                checked={field.value === 1}
                onCheckedChange={(checked) => field.onChange(checked ? 1 : 2)}
              />
            </FormControl>
          </FormItem>
        )}
      />

      {currentType === 1 && (
        <FormField
          control={form.control}
          name='openai_organization'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('OpenAI Organization')}</FormLabel>
              <FormControl>
                <Input placeholder={t('org-...')} {...field} />
              </FormControl>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.OPENAI_ORG)}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}
    </SectionCard>
  )
}
