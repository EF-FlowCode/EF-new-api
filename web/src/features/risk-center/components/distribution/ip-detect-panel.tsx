import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { detectIp } from '../../api'
import { ResultBlock } from '../result-block'

/** 让服务端回显它是怎么解析当前请求 IP 的 */
export function IpDetectPanel() {
  const { t } = useTranslation()
  const [detecting, setDetecting] = useState(false)
  const [detectResult, setDetectResult] = useState<unknown>(null)

  const handleDetect = async () => {
    setDetecting(true)
    try {
      setDetectResult(await detectIp())
    } catch (e) {
      toast.error(
        e instanceof Error ? e.message : t('Failed to detect IP risk')
      )
    } finally {
      setDetecting(false)
    }
  }

  return (
    <div className='bg-card rounded-xl border p-4'>
      <div className='space-y-2'>
        <Button onClick={() => void handleDetect()} disabled={detecting}>
          {t('Detect current request IP')}
        </Button>
        <p className='text-muted-foreground text-xs'>
          {t('Show how the server resolves this request IP.')}
        </p>
      </div>
      <ResultBlock result={detectResult} className='mt-3' />
    </div>
  )
}
