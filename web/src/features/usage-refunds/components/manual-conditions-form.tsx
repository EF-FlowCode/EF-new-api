// eflow: 「手动返还」模式的条件表单——指定一个用户，加载其消费日志作为候选项。
// 任何条件一变，已加载的候选项和勾选立即作废（onConditionsChange），必须重新加载。
import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Textarea } from '@/components/ui/textarea'
import type { RefundConditions } from '../lib/refund-conditions'
import type { RefundCandidates } from '../lib/refunds'
import { FieldError, TextField, TimeRangeField } from './form-fields'

const MANUAL_FIELDS = [
  ['manual.user_id', 'User ID', 'number'],
  ['manual.username', 'Username', 'text'],
  ['manual.model_name', 'Model', 'text'],
] as const

type ManualConditionsFormProps = {
  candidates: RefundCandidates | null
  pickedCount: number
  eligibleCount: number
  onConditionsChange: () => void
  onLoad: () => void
}

export function ManualConditionsForm({
  candidates,
  pickedCount,
  eligibleCount,
  onConditionsChange,
  onLoad,
}: ManualConditionsFormProps) {
  const { t } = useTranslation()
  const { control } = useFormContext<RefundConditions>()

  return (
    <>
      <div className='grid min-w-0 gap-4 sm:grid-cols-2 lg:grid-cols-3'>
        <TimeRangeField<RefundConditions>
          name='range'
          onValueChange={onConditionsChange}
        />
        {MANUAL_FIELDS.map(([name, label, type]) => (
          <TextField<RefundConditions>
            key={name}
            name={name}
            label={t(label)}
            type={type}
            onValueChange={onConditionsChange}
          />
        ))}
      </div>
      <FormField
        control={control}
        name='manual.request_ids'
        render={({ field }) => (
          <FormItem className='flex min-w-0 flex-col gap-2'>
            <FormLabel>{t('Request ID')}</FormLabel>
            <FormControl>
              <Textarea
                {...field}
                placeholder={t(
                  'Optional. Paste one or more request IDs, e.g. the RequestID column copied from a usage export'
                )}
                onChange={(e) => {
                  field.onChange(e.target.value)
                  onConditionsChange()
                }}
                rows={3}
                className='font-mono text-xs'
              />
            </FormControl>
            <FieldError />
          </FormItem>
        )}
      />
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='text-muted-foreground text-sm'>
          {candidates
            ? `${candidates.username} (#${candidates.user_id}) · ${t('Selected')}: ${pickedCount} / ${eligibleCount}`
            : t('Exact username or user ID; at most 31 days')}
        </span>
        <Button type='button' variant='outline' onClick={onLoad}>
          {t('Load consumption logs')}
        </Button>
      </div>
      {!!candidates?.missing_request_ids?.length && (
        <Alert>
          <AlertDescription className='break-all'>
            {t(
              '{{count}} request IDs have no charged log for this user in the time range',
              { count: candidates.missing_request_ids.length }
            )}
            : {candidates.missing_request_ids.join(', ')}
          </AlertDescription>
        </Alert>
      )}
    </>
  )
}
