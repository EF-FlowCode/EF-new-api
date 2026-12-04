// eflow: 「筛选条件」模式的条件表单——按时间范围和日志筛选项批量扫描。
import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Checkbox } from '@/components/ui/checkbox'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { RefundConditions } from '../lib/refund-conditions'
import { FieldError, TextField, TimeRangeField } from './form-fields'

const FILTER_FIELDS = [
  ['filter.group', 'Group', 'text'],
  ['filter.channel', 'Channel ID', 'number'],
  ['filter.username', 'Username', 'text'],
  ['filter.user_id', 'User ID', 'number'],
  ['filter.model_name', 'Model', 'text'],
  ['filter.token_name', 'Token name', 'text'],
  ['filter.request_id', 'Request ID', 'text'],
  ['filter.upstream_request_id', 'Upstream request ID', 'text'],
] as const

export function FilterConditionsForm() {
  const { t } = useTranslation()
  const { control } = useFormContext<RefundConditions>()
  const lowOutput = useWatch({ control, name: 'lowOutput' })

  return (
    <>
      <div className='grid min-w-0 gap-4 sm:grid-cols-2 lg:grid-cols-3'>
        <TimeRangeField<RefundConditions> name='range' />
        {FILTER_FIELDS.map(([name, label, type]) => (
          <TextField<RefundConditions>
            key={name}
            name={name}
            label={t(label)}
            type={type}
          />
        ))}
      </div>
      <FormField
        control={control}
        name='excludeGroups'
        render={({ field }) => (
          <FormItem className='flex min-w-0 flex-col gap-2'>
            <FormLabel>{t('Excluded groups')}</FormLabel>
            <FormControl>
              <Input
                {...field}
                placeholder='0_Tools_Knowledge_Base, 1_vip_typesafe'
              />
            </FormControl>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Separate with commas or spaces. Logs in these groups are left out of the scan; the list is remembered in this browser.'
              )}
            </p>
            <FieldError />
          </FormItem>
        )}
      />
      <FormField
        control={control}
        name='maxOutput'
        render={({ field }) => (
          <FormItem className='flex flex-col gap-2'>
            <div className='flex flex-wrap items-center gap-3'>
              <FormField
                control={control}
                name='lowOutput'
                render={({ field: toggle }) => (
                  <Label>
                    <Checkbox
                      checked={toggle.value}
                      onCheckedChange={(value) =>
                        toggle.onChange(value === true)
                      }
                    />
                    {t('Maximum output tokens')}
                  </Label>
                )}
              />
              <FormControl>
                <Input
                  {...field}
                  aria-label={t('Maximum output tokens')}
                  type='number'
                  min={0}
                  step={1}
                  disabled={!lowOutput}
                  className='w-28'
                />
              </FormControl>
            </div>
            <FieldError />
          </FormItem>
        )}
      />
    </>
  )
}
