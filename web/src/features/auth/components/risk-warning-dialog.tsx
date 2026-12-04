import { useState } from 'react'
import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { acknowledgeRiskWarning } from '../api'

/**
 * eflow: 账号触发风控后的提醒。标记来自 /api/user/self 的 risk_warning_pending
 * （登录后和每次进入页面时写进 auth store），这里只读 store，不另发请求。
 * 后端刻意不给时间和命中的规则，所以文案只说可能的原因和该检查什么。
 * 只能点「我已知晓」关闭：确认成功后把 store 里的标记改掉，失败则保留弹窗。
 */
export function RiskWarningDialog() {
  const { t } = useTranslation()
  const pending = useAuthStore(
    (state) => state.auth.user?.risk_warning_pending === true
  )
  const [submitting, setSubmitting] = useState(false)

  const handleAcknowledge = async () => {
    setSubmitting(true)
    try {
      await acknowledgeRiskWarning()
      // 取最新的用户信息再改，避免覆盖确认期间别处写进 store 的内容
      const { user, setUser } = useAuthStore.getState().auth
      if (user) setUser({ ...user, risk_warning_pending: false })
    } catch (error) {
      toast.error(
        getRequestErrorMessage(
          error,
          t('Failed to acknowledge the risk warning')
        )
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={pending} onOpenChange={() => undefined}>
      <DialogContent
        className='top-[8vh] max-w-[calc(100%-1.5rem)] translate-y-0 gap-0 overflow-hidden p-0 sm:top-1/2 sm:max-w-lg sm:translate-y-[-50%] sm:rounded-xl'
        showCloseButton={false}
      >
        <div className='bg-background flex max-h-[calc(100dvh-2rem)] flex-col'>
          <DialogHeader className='border-b px-6 py-5 text-left'>
            <DialogTitle className='flex items-center gap-2 text-lg font-semibold'>
              <ShieldAlert className='h-5 w-5 shrink-0 text-amber-600 dark:text-amber-400' />
              {t('Your account triggered the platform risk control')}
            </DialogTitle>
            <DialogDescription className='text-left'>
              {t(
                'Unusual usage was recently detected on your account, and some requests may have been restricted.'
              )}
            </DialogDescription>
          </DialogHeader>

          <div className='text-foreground flex-1 space-y-3 overflow-y-auto px-6 py-5 text-sm leading-6'>
            <p>
              {t(
                'This usually means an API key has been leaked, or is being shared by several people or devices. Please check:'
              )}
            </p>
            <ul className='list-disc space-y-1.5 pl-5'>
              <li>
                {t(
                  'Whether any API key appears in public code, screenshots or chat logs. If so, delete that key and create a new one.'
                )}
              </li>
              <li>
                {t(
                  'Whether you have given a key or this account to other people to use.'
                )}
              </li>
            </ul>
            <p className='text-muted-foreground'>
              {t(
                'Acknowledging only confirms that you have read this notice. It does not lift any restriction. If the unusual usage continues, the account may be restricted further or disabled.'
              )}
            </p>
          </div>

          <DialogFooter className='bg-muted/30 border-t px-6 py-4'>
            <Button
              type='button'
              className='w-full sm:w-auto'
              disabled={submitting}
              onClick={() => void handleAcknowledge()}
            >
              {t('Acknowledge')}
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  )
}
