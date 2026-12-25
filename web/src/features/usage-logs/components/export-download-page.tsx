import { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { Download, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getRequestErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { downloadOfflineExport } from '../api'

type DownloadState = 'downloading' | 'done' | 'error'

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

// 下载并保存，返回错误文案（成功时为空串）。
async function fetchAndSave(id: string): Promise<string> {
  try {
    const { blob, filename } = await downloadOfflineExport(id)
    saveBlob(blob, filename)
    return ''
  } catch (err) {
    return getRequestErrorMessage(err, 'Download failed')
  }
}

/**
 * eflow: 离线导出邮件里的下载链接指向这里（/export-download/<id>）。路由在已登录壳内，
 * 没登录会先跳登录页、登录后回到这里；打开后自动开始下载，失败（过期、不是本人的文件）
 * 显示后端给出的原因。
 */
export function ExportDownloadPage(props: { id: string }) {
  const { t } = useTranslation()
  const [state, setState] = useState<DownloadState>('downloading')
  const [error, setError] = useState('')
  const started = useRef(false)

  // 只在下载结束后的回调里改状态（effect 里同步 setState 会触发级联渲染）。
  const applyResult = useCallback((message: string) => {
    setError(message)
    setState(message ? 'error' : 'done')
  }, [])

  const start = () => {
    setState('downloading')
    setError('')
    void fetchAndSave(props.id).then(applyResult)
  }

  useEffect(() => {
    if (started.current) return
    started.current = true
    void fetchAndSave(props.id).then(applyResult)
  }, [props.id, applyResult])

  return (
    <div className='flex justify-center p-6'>
      <Card className='w-full max-w-md'>
        <CardHeader>
          <CardTitle>{t('Download usage log export')}</CardTitle>
          <CardDescription>
            {t(
              'Export files are kept for 24 hours and can only be downloaded by the account that requested them.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-4'>
          {state === 'downloading' && (
            <div className='text-muted-foreground flex items-center gap-2 text-sm'>
              <Loader2 className='size-4 animate-spin' />
              {t('Preparing your download...')}
            </div>
          )}
          {state === 'done' && (
            <div className='text-sm'>{t('Your download has started.')}</div>
          )}
          {state === 'error' && (
            <div className='text-destructive text-sm'>{t(error)}</div>
          )}
          <div className='flex flex-wrap gap-2'>
            {state !== 'downloading' && (
              <Button size='sm' onClick={start}>
                <Download className='size-4' />
                {t('Download again')}
              </Button>
            )}
            <Button size='sm' variant='outline' asChild>
              <Link to='/usage-logs/$section' params={{ section: 'common' }}>
                {t('Back to usage logs')}
              </Link>
            </Button>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
