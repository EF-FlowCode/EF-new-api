import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  CalendarDays,
  Check,
  ChevronLeft,
  ChevronRight,
  Loader2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { formatQuotaWithCurrency } from '@/lib/currency'
import dayjs from '@/lib/dayjs'
import { toIntlLocale } from '@/lib/relative-time'
import { numberStat, quotaStat } from '@/lib/stat-value'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'
import { StatGroup } from '@/components/stat-group'
import { getCheckinStatus, performCheckin } from '../api'
import type { CheckinStats } from '../types'

// 签到按服务器日期（北京时间）计算，不随浏览器时区变化
const SERVER_TZ = 'Asia/Shanghai'

function useCheckinMonth(month: string, enabled = true) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  return useQuery({
    queryKey: ['checkin-status', userId, month],
    queryFn: async (): Promise<CheckinStats> => {
      const res = await getCheckinStatus(month)
      if (!res.success || !res.data) {
        throw new Error(res.message || 'Failed to fetch checkin status')
      }
      return res.data.stats
    },
    enabled,
    staleTime: 30_000,
    retry: false,
    meta: { handlesServerError: true },
  })
}

/** 每日签到：默认一行，月历按需展开。 */
export function CheckinCalendarCard() {
  const { t } = useTranslation()
  const today = dayjs().tz(SERVER_TZ).format('YYYY-MM-DD')
  const current = useCheckinMonth(today.slice(0, 7))
  const [calendarOpen, setCalendarOpen] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const stats = current.data
  const checkedToday = stats?.checked_in_today === true
  const todayAward = stats?.records?.find(
    (record) => record.checkin_date === today
  )?.quota_awarded

  const checkIn = async () => {
    setSubmitting(true)
    try {
      const res = await performCheckin()
      if (res.success && res.data) {
        toast.success(
          `${t('Check-in successful! Received')} ${formatQuotaWithCurrency(res.data.quota_awarded)}`
        )
        await current.refetch()
      } else {
        toast.error(res.message || t('Check-in failed'))
      }
    } catch (_error) {
      toast.error(t('Check-in failed'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className='overflow-hidden rounded-lg border'>
      <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-3 px-4 py-3 sm:px-5'>
        <div className='min-w-0'>
          <h2 className='text-base font-semibold'>{t('Daily Check-in')}</h2>
          {current.isPending && <Skeleton className='mt-1 h-5 w-48' />}
          {current.isError && !stats && (
            <InlineError
              className='mt-1'
              message={t('Failed to fetch checkin status')}
              onRetry={() => void current.refetch()}
              retrying={current.isFetching}
            />
          )}
          {stats && (
            <p className='text-muted-foreground mt-0.5 text-sm'>
              {checkedToday && todayAward !== undefined
                ? `${t('Today')} +${formatQuotaWithCurrency(todayAward)}`
                : t('Check in daily to receive random quota rewards')}
            </p>
          )}
        </div>
        {stats && (
          <div className='flex flex-wrap items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              aria-expanded={calendarOpen}
              onClick={() => setCalendarOpen((open) => !open)}
            >
              <CalendarDays />
              {calendarOpen ? t('Hide calendar') : t('View calendar')}
            </Button>
            <Button
              size='sm'
              disabled={submitting || checkedToday}
              onClick={() => void checkIn()}
            >
              {submitting && <Loader2 className='animate-spin' />}
              {checkedToday && <Check />}
              {checkedToday ? t('Checked in') : t('Check in now')}
            </Button>
          </div>
        )}
      </div>
      {calendarOpen && stats && <CheckinCalendar today={today} />}
    </section>
  )
}

function CheckinCalendar({ today }: { today: string }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const currentMonth = today.slice(0, 7)
  const [month, setMonth] = useState(currentMonth)
  const [selected, setSelected] = useState<string | null>(null)
  const query = useCheckinMonth(month)

  const awards = useMemo(
    () =>
      new Map(
        (query.data?.records ?? []).map((record) => [
          record.checkin_date,
          record.quota_awarded,
        ])
      ),
    [query.data?.records]
  )
  const monthlyQuota = [...awards.values()].reduce((sum, v) => sum + v, 0)
  const selectedAward = selected ? awards.get(selected) : undefined

  // 用 UTC 日期只做日历排版，避免浏览器时区影响
  const first = dayjs.utc(`${month}-01`)
  const leadingDays = first.day()
  const days = Array.from({ length: first.daysInMonth() }, (_, i) =>
    first.add(i, 'day').format('YYYY-MM-DD')
  )
  const weekday = new Intl.DateTimeFormat(locale, {
    weekday: 'short',
    timeZone: 'UTC',
  })
  // 2023-01-01 是星期日
  const weekDays = Array.from({ length: 7 }, (_, i) =>
    weekday.format(Date.UTC(2023, 0, 1 + i))
  )
  const monthTitle = new Intl.DateTimeFormat(locale, {
    year: 'numeric',
    month: 'long',
    timeZone: 'UTC',
  }).format(first.valueOf())

  const changeMonth = (offset: number) => {
    setMonth(first.add(offset, 'month').format('YYYY-MM'))
    setSelected(null)
  }

  return (
    <div className='grid gap-4 border-t p-4 sm:p-5 @3xl/content:grid-cols-2 @3xl/content:items-start'>
      <div className='min-w-0 space-y-2'>
        <div className='flex items-center justify-between gap-2'>
          <h3 className='text-sm font-medium'>{monthTitle}</h3>
          <div className='flex gap-1'>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={t('Previous month')}
              onClick={() => changeMonth(-1)}
            >
              <ChevronLeft />
            </Button>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={t('Next month')}
              disabled={month >= currentMonth}
              onClick={() => changeMonth(1)}
            >
              <ChevronRight />
            </Button>
          </div>
        </div>
        {query.isError && !query.data ? (
          <InlineError
            message={t('Failed to fetch checkin status')}
            onRetry={() => void query.refetch()}
            retrying={query.isFetching}
          />
        ) : (
          <div className='grid grid-cols-7 gap-1 text-center text-sm'>
            {weekDays.map((day) => (
              <div key={day} className='text-muted-foreground py-1 text-xs'>
                {day}
              </div>
            ))}
            {days.map((date, index) => (
              <CalendarDay
                key={date}
                date={date}
                isToday={date === today}
                checked={awards.has(date)}
                selected={date === selected}
                column={index === 0 ? leadingDays + 1 : undefined}
                onSelect={() => setSelected(date)}
              />
            ))}
          </div>
        )}
        {selected && selectedAward !== undefined && (
          <p role='status' className='text-sm'>
            {selected} · {t('Checked in')} +
            {formatQuotaWithCurrency(selectedAward)}
          </p>
        )}
      </div>

      <div className='min-w-0 space-y-3'>
        <StatGroup
          aria-label={t('Daily Check-in')}
          loading={query.isPending}
          error={query.isError && !query.data}
          onRetry={() => void query.refetch()}
          retrying={query.isFetching}
          items={[
            {
              key: 'month',
              label: monthTitle,
              value: quotaStat(monthlyQuota, i18n.language),
            },
            {
              key: 'total',
              label: t('Total earned'),
              value: quotaStat(query.data?.total_quota, i18n.language),
            },
          ]}
          secondary={[
            {
              key: 'count',
              label: t('Total check-ins'),
              value: numberStat(query.data?.total_checkins, i18n.language),
            },
          ]}
        />
        <p className='text-muted-foreground text-xs'>
          {t('Rewards will be added directly to your balance')}
        </p>
      </div>
    </div>
  )
}

function CalendarDay(props: {
  date: string
  isToday: boolean
  checked: boolean
  selected: boolean
  column?: number
  onSelect: () => void
}) {
  const { t } = useTranslation()
  const day = Number(props.date.slice(8))
  const style = props.column ? { gridColumnStart: props.column } : undefined
  const className = cn(
    'flex h-9 items-center justify-center rounded-md tabular-nums',
    props.isToday && 'border-primary border'
  )

  if (!props.checked) {
    return (
      <div className={cn(className, 'text-muted-foreground')} style={style}>
        {day}
      </div>
    )
  }
  return (
    <button
      type='button'
      style={style}
      aria-pressed={props.selected}
      aria-label={`${props.date} ${t('Checked in')}`}
      onClick={props.onSelect}
      className={cn(
        className,
        'bg-primary/10 text-primary focus-visible:ring-ring font-semibold outline-none focus-visible:ring-2',
        props.selected && 'bg-primary text-primary-foreground'
      )}
    >
      {day}
    </button>
  )
}
