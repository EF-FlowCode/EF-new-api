// eflow: 异常计费审核 tab。按 logs.billing_anomaly 列出计费用量不可靠的消费日志：
// 估算扣费（1/2）可勾选后转入批量返还预览；上游无用量（3）已按 0 结算免单，仅供审核。
// 「扣费但输出 ≤1」不看标记，用来找标记上线（2026-09-28）前的同类异常。
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatLogQuota } from '@/lib/format'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useBillingAnomalies } from '../hooks/use-billing-anomalies'
import {
  billingAnomalyConditionsSchema,
  defaultBillingAnomalyConditions,
  type BillingAnomalyFormValues,
} from '../lib/refund-conditions'
import { anomalyLabels } from '../lib/refund-labels'
import { ANOMALY_LOW_OUTPUT } from '../lib/refund-requests'
import { pickedAnomalyQuota, sortedLogIDs } from '../lib/refund-selection'
import { AnomalyItemsTable } from './anomaly-items-table'
import { AnomalyUsersTable } from './anomaly-users-table'
import { TextField, TimeRangeField } from './form-fields'

const ANOMALY_FIELDS = [
  ['user_id', 'User ID', 'number'],
  ['channel', 'Channel ID', 'number'],
  ['model_name', 'Model', 'text'],
] as const

interface BillingAnomalyPanelProps {
  disabled: boolean
  // Hands selected log IDs to the batch refund preview (client disconnects included).
  onRefund: (logIDs: number[]) => void
}

export function BillingAnomalyPanel({
  disabled,
  onRefund,
}: BillingAnomalyPanelProps) {
  const { t } = useTranslation()
  const [defaultValues] = useState(() => defaultBillingAnomalyConditions())
  const form = useForm<BillingAnomalyFormValues>({
    resolver: zodResolver(billingAnomalyConditionsSchema),
    defaultValues,
  })
  const [view, setView] = useState<'users' | 'items'>('items')
  const anomalies = useBillingAnomalies()
  const { data, loading, picked, refundable } = anomalies

  const drillIntoUser = (userID: number) => {
    form.setValue('user_id', String(userID))
    setView('items')
    anomalies.load(form.getValues(), String(userID))
  }

  return (
    <Form {...form}>
      <fieldset
        disabled={disabled || loading}
        className='flex min-w-0 flex-col gap-4'
      >
        <Alert>
          <AlertDescription className='break-words'>
            {t(
              'Estimated charges can be moved into a refund batch. Requests with no upstream usage were settled at zero and are listed for audit only.'
            )}
          </AlertDescription>
        </Alert>
        {anomalies.errorKey && (
          <Alert variant='destructive'>
            <AlertDescription className='break-words'>
              {t(anomalies.errorKey)}
            </AlertDescription>
          </Alert>
        )}
        <div className='grid min-w-0 gap-4 sm:grid-cols-2 lg:grid-cols-3'>
          <TimeRangeField<BillingAnomalyFormValues> name='range' />
          <FormField
            control={form.control}
            name='anomaly'
            render={({ field }) => (
              <FormItem className='flex min-w-0 flex-col gap-2'>
                <FormLabel>{t('Anomaly type')}</FormLabel>
                <Select value={field.value} onValueChange={field.onChange}>
                  <FormControl>
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value='0'>{t('All anomalies')}</SelectItem>
                      {Object.entries(anomalyLabels).map(([value, label]) => (
                        <SelectItem key={value} value={value}>
                          {t(label)}
                        </SelectItem>
                      ))}
                      <SelectItem value={ANOMALY_LOW_OUTPUT}>
                        {t('Charged with output ≤ 1 (incl. unflagged)')}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </FormItem>
            )}
          />
          {ANOMALY_FIELDS.map(([name, label, type]) => (
            <TextField<BillingAnomalyFormValues>
              key={name}
              name={name}
              label={t(label)}
              type={type}
            />
          ))}
        </div>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <Tabs
            value={view}
            onValueChange={(value) => setView(value as 'users' | 'items')}
          >
            <TabsList>
              <TabsTrigger value='items'>
                {t('Details')}
                {data ? ` (${data.items.length})` : ''}
              </TabsTrigger>
              <TabsTrigger value='users'>
                {t('By user')}
                {data ? ` (${data.users.length})` : ''}
              </TabsTrigger>
            </TabsList>
          </Tabs>
          <Button
            type='button'
            variant='outline'
            onClick={() =>
              void form.handleSubmit(
                (values) => anomalies.load(values),
                anomalies.dismissError
              )()
            }
          >
            {loading && <Loader2 className='size-3.5 animate-spin' />}
            {t('Query')}
          </Button>
        </div>

        {(data || loading) && view === 'users' && (
          <AnomalyUsersTable
            users={data?.users ?? []}
            loading={loading}
            onDrill={drillIntoUser}
          />
        )}

        {(data || loading) && view === 'items' && (
          <>
            <AnomalyItemsTable
              key={anomalies.loadSeq}
              items={anomalies.items}
              loading={loading}
              picked={picked}
              refundableCount={refundable.length}
              onToggle={anomalies.togglePick}
              onToggleAll={anomalies.pickAll}
            />
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <span className='text-muted-foreground text-sm'>
                {t('Selected')}: {picked.size} / {refundable.length} ·{' '}
                {formatLogQuota(pickedAnomalyQuota(refundable, picked))}
              </span>
              <Button
                type='button'
                disabled={!picked.size}
                onClick={() => onRefund(sortedLogIDs(picked))}
              >
                {t('Move to refund preview')}
              </Button>
            </div>
          </>
        )}
      </fieldset>
    </Form>
  )
}
