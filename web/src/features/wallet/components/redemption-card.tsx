import { useRef, useState, type FormEvent } from 'react'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SettingsSection } from '@/features/profile/components/settings-section'

interface RedemptionCardProps {
  code: string
  onCodeChange: (code: string) => void
  onRedeem: () => void
  redeeming: boolean
}

// eflow: 兑换码不对外销售，不提供「需要兑换码？在此购买」入口；topup_link 字段只在
// API / types 上保持兼容，界面不渲染。
export function RedemptionCard(props: RedemptionCardProps) {
  const { t } = useTranslation()
  const inputRef = useRef<HTMLInputElement>(null)
  const [missing, setMissing] = useState(false)
  const showError = missing && !props.code.trim()

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (props.redeeming) return
    if (!props.code.trim()) {
      setMissing(true)
      inputRef.current?.focus()
      return
    }
    setMissing(false)
    props.onRedeem()
  }

  return (
    <SettingsSection title={t('Redemption Code')}>
      <form onSubmit={submit} className='space-y-1.5' noValidate>
        <div className='flex gap-2'>
          <Input
            ref={inputRef}
            value={props.code}
            onChange={(e) => props.onCodeChange(e.target.value)}
            placeholder={t('Enter your redemption code')}
            aria-label={t('Redemption Code')}
            aria-invalid={showError}
            aria-describedby={showError ? 'redemption-code-error' : undefined}
            autoComplete='off'
            className='min-w-0 flex-1'
          />
          <Button type='submit' variant='outline' disabled={props.redeeming}>
            {props.redeeming && <Loader2 className='animate-spin' />}
            {t('Redeem')}
          </Button>
        </div>
        {showError && (
          <p
            id='redemption-code-error'
            role='alert'
            className='text-destructive text-sm'
          >
            {t('Please enter a redemption code')}
          </p>
        )}
      </form>
    </SettingsSection>
  )
}
