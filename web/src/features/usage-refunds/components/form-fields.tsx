// eflow: 批量返还条件表单共用的字段（react-hook-form，取外层 <Form> 的上下文）。
// 用法：<TextField<RefundConditions> name='filter.group' ... />，字段名由类型约束。
import type { ComponentProps } from 'react'
import type { FieldPath, FieldValues } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  useFormField,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { CompactDateTimeRangePicker } from '@/components/compact-date-time-range-picker'
import type { RefundRange } from '../lib/refund-requests'

const ITEM_CLASS = 'flex min-w-0 flex-col gap-2'

// 校验信息是 i18n key，这里翻译后显示。
export function FieldError() {
  const { t } = useTranslation()
  const { error, formMessageId } = useFormField()
  if (!error?.message) return null
  return (
    <p id={formMessageId} className='text-destructive text-sm'>
      {t(String(error.message))}
    </p>
  )
}

type TextFieldProps<T extends FieldValues> = {
  name: FieldPath<T>
  label: string
  // 值变化后的附加动作，例如作废已加载的候选项。
  onValueChange?: () => void
} & Pick<ComponentProps<typeof Input>, 'type' | 'placeholder'>

export function TextField<T extends FieldValues>({
  name,
  label,
  type = 'text',
  placeholder,
  onValueChange,
}: TextFieldProps<T>) {
  return (
    <FormField
      name={name as string}
      render={({ field }) => (
        <FormItem className={ITEM_CLASS}>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <Input
              {...field}
              type={type}
              min={0}
              step={1}
              placeholder={placeholder}
              onChange={(e) => {
                field.onChange(e.target.value)
                onValueChange?.()
              }}
            />
          </FormControl>
          <FieldError />
        </FormItem>
      )}
    />
  )
}

type TimeRangeFieldProps<T extends FieldValues> = {
  name: FieldPath<T>
  onValueChange?: () => void
}

// 起止时间（精确到秒，最多 31 天），用公共的日期时间范围选择器。
export function TimeRangeField<T extends FieldValues>({
  name,
  onValueChange,
}: TimeRangeFieldProps<T>) {
  const { t } = useTranslation()
  return (
    <FormField
      name={name as string}
      render={({ field }) => {
        const range = field.value as RefundRange
        return (
          <FormItem className={ITEM_CLASS}>
            <FormLabel>{t('Time range')}</FormLabel>
            <CompactDateTimeRangePicker
              start={range.start}
              end={range.end}
              onChange={(next: RefundRange) => {
                field.onChange(next)
                onValueChange?.()
              }}
            />
            <FieldError />
          </FormItem>
        )
      }}
    />
  )
}
