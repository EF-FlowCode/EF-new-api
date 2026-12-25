import { useState } from 'react'
import { Send } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { useTicketAttachments } from '../hooks/use-ticket-attachments'
import { AttachmentPicker } from './attachment-picker'

type Props = {
  /** 返回 true 表示已发送，清空输入 */
  onSubmit: (content: string, attachmentIds: number[]) => Promise<boolean>
}

/**
 * Ticket reply: text + attachment picker (clipboard paste / file picker).
 */
export function TicketReplyBox({ onSubmit }: Props) {
  const { t } = useTranslation()
  const [content, setContent] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const attachmentState = useTicketAttachments()

  const canSubmit =
    !submitting &&
    !attachmentState.uploading &&
    (content.trim().length > 0 || attachmentState.attachments.length > 0)

  const handleSubmit = async () => {
    if (!canSubmit) return
    setSubmitting(true)
    try {
      const ids = attachmentState.attachments.map((a) => a.id)
      if (await onSubmit(content.trim(), ids)) {
        setContent('')
        attachmentState.reset()
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section
      className='rounded-lg border p-4 sm:p-5'
      onPasteCapture={(e) => attachmentState.handlePaste(e)}
    >
      <h2 className='mb-3 text-base font-semibold'>{t('Reply')}</h2>
      <Textarea
        aria-label={t('Reply')}
        value={content}
        onChange={(e) => setContent(e.target.value)}
        rows={4}
        maxLength={5000}
        disabled={submitting}
        placeholder={t(
          'Type your reply (Ctrl/⌘+V to paste screenshots or files)'
        )}
      />
      <AttachmentPicker
        className='mt-3'
        state={attachmentState}
        disabled={submitting}
      />
      <div className='mt-3 flex justify-end'>
        <Button onClick={() => void handleSubmit()} disabled={!canSubmit}>
          <Send className='size-3.5' />
          {t('Send reply')}
        </Button>
      </div>
    </section>
  )
}
