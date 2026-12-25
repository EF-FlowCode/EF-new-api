// eflow: 导出对话框 —— 点「导出」后弹出，选报账时间段与分组再导。
// 时间段（含本月/上月/近 7·30 天快捷）和分组在这里独立选，默认带入筛选栏当前值；
// 其余筛选（模型/Token/类型）仍沿用筛选栏。超级管理员另有用户 ID 与渠道 ID：
// 用户留空导出全部用户，渠道留空不限渠道。渠道只对超级管理员开放。
import { useEffect, useState } from 'react'
import { Loader2, Mail } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import dayjs from '@/lib/dayjs'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { CompactDateTimeRangePicker } from '@/components/compact-date-time-range-picker'
import { LogGroupFilter } from '../log-group-filter'

// 对话框里选定的导出范围。userId / channel 只有超级管理员会填，其余情况为 null。
export interface ExportLogsSelection {
  start: Date
  end: Date
  group: string
  userId: number | null
  channel: number | null
}

interface ExportLogsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  defaultStart?: Date
  defaultEnd?: Date
  defaultGroup?: string
  logGroups: string[]
  sensitiveVisible: boolean
  exporting: boolean
  onConfirm: (selection: ExportLogsSelection) => void
  // eflow: 离线导出（后台异步发邮件）。可选——传了才显示「离线导出」按钮。
  offlineExporting?: boolean
  onConfirmOffline?: (selection: ExportLogsSelection, email: string) => void
  // eflow: 仅超级管理员可导出他人 / 全部用户并按渠道筛；为 true 才显示用户 ID 与渠道 ID 输入，
  // 默认带入筛选栏的值。
  canExportOthers?: boolean
  defaultUserId?: string
  defaultChannel?: string
}

// 留空合法；填了必须是正整数。
function parseOptionalId(raw: string): {
  valid: boolean
  value: number | null
} {
  const trimmed = raw.trim()
  if (!trimmed) return { valid: true, value: null }
  if (!/^\d+$/.test(trimmed) || Number(trimmed) <= 0) {
    return { valid: false, value: null }
  }
  return { valid: true, value: Number(trimmed) }
}

export function ExportLogsDialog({
  open,
  onOpenChange,
  defaultStart,
  defaultEnd,
  defaultGroup,
  logGroups,
  sensitiveVisible,
  exporting,
  onConfirm,
  offlineExporting,
  onConfirmOffline,
  canExportOthers,
  defaultUserId,
  defaultChannel,
}: ExportLogsDialogProps) {
  const { t } = useTranslation()
  const { auth } = useAuthStore()
  const [start, setStart] = useState<Date | undefined>(defaultStart)
  const [end, setEnd] = useState<Date | undefined>(defaultEnd)
  const [group, setGroup] = useState<string>('')
  // eflow: 离线导出收件邮箱，默认预填绑定邮箱；不填则后端回落到绑定邮箱。
  const [email, setEmail] = useState<string>('')
  const [userId, setUserId] = useState<string>('')
  const [channel, setChannel] = useState<string>('')

  useEffect(() => {
    // 打开对话框时把各项重置成外部默认值——合法的 prop→state 同步
    if (open) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setStart(defaultStart)
      setEnd(defaultEnd)
      setGroup(defaultGroup || '')
      setEmail(auth.user?.email || '')
      setUserId(defaultUserId || '')
      setChannel(defaultChannel || '')
    }
  }, [
    open,
    defaultStart,
    defaultEnd,
    defaultGroup,
    auth.user?.email,
    defaultUserId,
    defaultChannel,
  ])

  const setMonth = (offset: number) => {
    const base = dayjs().add(offset, 'month')
    setStart(base.startOf('month').toDate())
    setEnd(base.endOf('month').toDate())
  }
  const setRecentDays = (days: number) => {
    setEnd(dayjs().toDate())
    setStart(dayjs().subtract(days, 'day').startOf('day').toDate())
  }

  const parsedUserId = parseOptionalId(userId)
  const parsedChannel = parseOptionalId(channel)
  const canConfirm =
    !!start &&
    !!end &&
    start.getTime() <= end.getTime() &&
    (!canExportOthers || (parsedUserId.valid && parsedChannel.valid))

  const selection = (): ExportLogsSelection | null => {
    if (!start || !end) return null
    return {
      start,
      end,
      group,
      userId: canExportOthers ? parsedUserId.value : null,
      channel: canExportOthers ? parsedChannel.value : null,
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('Export usage logs')}</DialogTitle>
          <DialogDescription>
            {t(
              'Select a time range and group to export. Model, token and type filters in the bar still apply.'
            )}{' '}
            {t(
              'The export includes the billing process, top-up details and session fingerprints for verification.'
            )}
          </DialogDescription>
        </DialogHeader>
        <div className='space-y-3'>
          <div className='flex flex-wrap gap-1.5'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-7'
              onClick={() => setMonth(0)}
            >
              {t('Current month')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-7'
              onClick={() => setMonth(-1)}
            >
              {t('Previous month')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-7'
              onClick={() => setRecentDays(7)}
            >
              {t('7 Days')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-7'
              onClick={() => setRecentDays(30)}
            >
              {t('30 Days')}
            </Button>
          </div>
          <CompactDateTimeRangePicker
            start={start}
            end={end}
            onChange={({ start: s, end: e }) => {
              setStart(s)
              setEnd(e)
            }}
          />
          <LogGroupFilter
            value={group}
            onValueChange={setGroup}
            logGroups={logGroups}
            sensitiveVisible={sensitiveVisible}
          />
          {canExportOthers && (
            <div className='grid grid-cols-2 gap-2'>
              <div className='space-y-1.5'>
                <Input
                  type='text'
                  inputMode='numeric'
                  value={userId}
                  onChange={(e) => setUserId(e.target.value)}
                  placeholder={t('User ID (leave blank for all users)')}
                  aria-label={t('User ID')}
                  aria-invalid={!parsedUserId.valid}
                  className='h-9'
                />
                {!parsedUserId.valid && (
                  <p className='text-destructive text-xs'>
                    {t('Invalid filter ID')}
                  </p>
                )}
              </div>
              <div className='space-y-1.5'>
                <Input
                  type='text'
                  inputMode='numeric'
                  value={channel}
                  onChange={(e) => setChannel(e.target.value)}
                  placeholder={t('Channel ID (leave blank for all channels)')}
                  aria-label={t('Channel ID')}
                  aria-invalid={!parsedChannel.valid}
                  className='h-9'
                />
                {!parsedChannel.valid && (
                  <p className='text-destructive text-xs'>
                    {t('Invalid filter ID')}
                  </p>
                )}
              </div>
            </div>
          )}
          {onConfirmOffline && (
            <div className='border-border/60 bg-muted/20 space-y-1.5 rounded-md border p-2.5'>
              <div className='text-muted-foreground flex items-center gap-1.5 text-xs'>
                <Mail className='size-3.5' />
                {t(
                  'Offline export runs in the background and emails you a download link valid for 24 hours'
                )}
              </div>
              <Input
                type='email'
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder={t('Leave blank to use your bound email')}
                className='h-9'
              />
            </div>
          )}
        </div>
        <DialogFooter>
          <Button
            variant='outline'
            onClick={() => onOpenChange(false)}
            disabled={exporting || offlineExporting}
          >
            {t('Cancel')}
          </Button>
          {onConfirmOffline && (
            <Button
              variant='secondary'
              onClick={() => {
                const s = selection()
                if (s) onConfirmOffline(s, email.trim())
              }}
              disabled={!canConfirm || exporting || offlineExporting}
            >
              {offlineExporting ? (
                <Loader2 className='size-3.5 animate-spin' />
              ) : (
                <Mail className='size-3.5' />
              )}
              {t('Offline export to email')}
            </Button>
          )}
          <Button
            onClick={() => {
              const s = selection()
              if (s) onConfirm(s)
            }}
            disabled={!canConfirm || exporting || offlineExporting}
          >
            {exporting && <Loader2 className='size-3.5 animate-spin' />}
            {t('Export')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
