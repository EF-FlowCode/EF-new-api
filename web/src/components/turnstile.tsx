import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'

declare global {
  interface Window {
    turnstile?: {
      render: (element: HTMLElement, options: Record<string, unknown>) => string
      remove: (widgetId: string) => void
    }
  }
}

interface TurnstileProps {
  siteKey: string
  onVerify: (token: string) => void
  onExpire?: () => void
  className?: string
}

export function Turnstile({
  siteKey,
  onVerify,
  onExpire,
  className,
}: TurnstileProps) {
  const ref = useRef<HTMLDivElement | null>(null)
  const { t } = useTranslation()

  useEffect(() => {
    if (!siteKey) return
    let widgetId: string | undefined
    let script: HTMLScriptElement | null = null
    let active = true
    const render = () => {
      if (!active || !ref.current || !window.turnstile) return
      try {
        widgetId = window.turnstile.render(ref.current, {
          sitekey: siteKey,
          size: 'flexible',
          callback: (token: string) => {
            if (active) onVerify(token)
          },
          'error-callback': () => {
            if (active) onExpire?.()
          },
          'expired-callback': () => {
            if (active) onExpire?.()
          },
        })
      } catch {
        /* empty */
      }
    }

    if (window.turnstile) {
      render()
    } else {
      script = document.querySelector<HTMLScriptElement>('#cf-turnstile')
      if (!script) {
        script = document.createElement('script')
        script.id = 'cf-turnstile'
        script.src =
          'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
        script.async = true
        script.defer = true
        document.head.appendChild(script)
      }
      script.addEventListener('load', render, { once: true })
    }
    return () => {
      active = false
      script?.removeEventListener('load', render)
      if (widgetId) window.turnstile?.remove(widgetId)
      onExpire?.()
    }
  }, [siteKey, onVerify, onExpire])

  if (!siteKey) {
    return (
      <p role='alert' className='text-destructive text-sm'>
        {t('Turnstile is enabled but site key is empty.')}
      </p>
    )
  }

  return <div ref={ref} className={cn('w-full min-w-0', className)} />
}
