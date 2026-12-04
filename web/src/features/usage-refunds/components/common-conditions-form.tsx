// eflow: 三种模式共用的条件——是否包含客户端断开的请求、返还原因。
import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Checkbox } from '@/components/ui/checkbox'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import type { RefundConditions } from '../lib/refund-conditions'

type CommonConditionsFormProps = {
  // 「包含客户端断开」会改变候选项的可返还状态，改动后已加载的候选项作废。
  onIncludeGoneChange: () => void
}

export function CommonConditionsForm({
  onIncludeGoneChange,
}: CommonConditionsFormProps) {
  const { t } = useTranslation()
  const { control } = useFormContext<RefundConditions>()

  return (
    <>
      <FormField
        control={control}
        name='includeGone'
        render={({ field }) => (
          <Label>
            <Checkbox
              checked={field.value}
              onCheckedChange={(value) => {
                field.onChange(value === true)
                onIncludeGoneChange()
              }}
            />
            {t('Include client disconnects')}
          </Label>
        )}
      />
      <FormField
        control={control}
        name='reason'
        render={({ field }) => (
          <FormItem className='flex flex-col gap-2'>
            <FormLabel>{t('Refund reason')}</FormLabel>
            <FormControl>
              <Textarea {...field} maxLength={150} rows={2} />
            </FormControl>
          </FormItem>
        )}
      />
    </>
  )
}
