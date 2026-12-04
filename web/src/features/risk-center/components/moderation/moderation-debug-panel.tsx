import { useEffect, useRef, useState } from 'react'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { fetchModerationDebugResult, submitModerationDebug } from '../../api'
import {
  parseImageLines,
  pollModerationDebugResult,
} from '../../lib/moderation-debug'
import { Field } from '../field'
import { ResultBlock } from '../result-block'

type DebugState =
  | { phase: 'idle' }
  | { phase: 'queued'; requestId: string }
  | { phase: 'done'; result: unknown }
  | { phase: 'timeout'; requestId: string }

/**
 * 审核调试：提交一段文本 / 图片地址。后端只返回排队用的 request_id，这里拿它轮询结果接口，
 * 依次显示「排队中 / 结果 / 超时」。组件卸载或再次提交时停止上一轮轮询。
 */
export function ModerationDebugPanel() {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const [images, setImages] = useState('')
  const [group, setGroup] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [state, setState] = useState<DebugState>({ phase: 'idle' })
  // 当前这一轮提交 + 轮询；abort 之后它不再发请求，也不再写状态
  const runRef = useRef<AbortController | null>(null)

  useEffect(() => {
    return () => {
      runRef.current?.abort()
      runRef.current = null
    }
  }, [])

  const runDebug = async () => {
    const imageList = parseImageLines(images)
    if (!text.trim() && imageList.length === 0) {
      toast.error(t('Provide text or image URLs to test'))
      return
    }

    runRef.current?.abort()
    const controller = new AbortController()
    runRef.current = controller
    const { signal } = controller

    setSubmitting(true)
    setState({ phase: 'idle' })
    try {
      const submission = await submitModerationDebug({
        text: text.trim() || undefined,
        images: imageList.length > 0 ? imageList : undefined,
        group: group.trim() || undefined,
      })
      if (signal.aborted) return
      const requestId = submission.request_id
      setSubmitting(false)
      setState({ phase: 'queued', requestId })

      const outcome = await pollModerationDebugResult({
        requestId,
        fetchStatus: fetchModerationDebugResult,
        signal,
      })
      if (outcome.status === 'aborted' || signal.aborted) return
      setState(
        outcome.status === 'done'
          ? { phase: 'done', result: outcome.result }
          : { phase: 'timeout', requestId }
      )
    } catch (e) {
      if (signal.aborted) return
      setState({ phase: 'idle' })
      toast.error(getRequestErrorMessage(e, t('Moderation debug failed')))
    } finally {
      if (runRef.current === controller) setSubmitting(false)
    }
  }

  return (
    <div className='bg-card space-y-3 rounded-xl border p-4'>
      <Field label={t('Text to test')}>
        <Textarea
          rows={4}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </Field>
      <Field label={t('Image URLs (one per line)')}>
        <Textarea
          rows={3}
          value={images}
          onChange={(e) => setImages(e.target.value)}
          className='font-mono text-xs'
        />
      </Field>
      <Field label={t('Group')}>
        <Input
          value={group}
          onChange={(e) => setGroup(e.target.value)}
          placeholder={t('Optional group name to scope rules')}
        />
      </Field>
      <div className='flex justify-end'>
        <Button onClick={() => void runDebug()} disabled={submitting}>
          {t('Run moderation')}
        </Button>
      </div>
      {state.phase === 'queued' && (
        <div
          role='status'
          className='text-muted-foreground flex flex-wrap items-center gap-2 text-sm'
        >
          <Loader2 className='size-4 animate-spin' />
          <span>{t('Queued')}</span>
          <span className='font-mono text-xs break-all'>{state.requestId}</span>
        </div>
      )}
      {state.phase === 'timeout' && (
        <div
          role='alert'
          className='text-destructive flex flex-wrap items-center gap-2 text-sm'
        >
          <span>{t('Timed out waiting for the moderation result')}</span>
          <span className='font-mono text-xs break-all'>{state.requestId}</span>
        </div>
      )}
      {state.phase === 'done' && (
        <div className='space-y-1.5'>
          <div className='text-sm font-medium'>{t('Result')}</div>
          <ResultBlock result={state.result} />
        </div>
      )}
    </div>
  )
}
