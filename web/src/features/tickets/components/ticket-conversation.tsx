import { useState } from 'react'
import { File as FileIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatTicketTimestamp, resolveRoleBadge } from '../lib/ticket-utils'
import type { TicketAttachment, TicketMessage } from '../types'

const humanSize = (bytes: number | undefined): string => {
  const n = Number(bytes) || 0
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

const isImageMime = (mime: string | undefined): boolean =>
  typeof mime === 'string' && mime.toLowerCase().startsWith('image/')

const attachmentUrl = (id: number, inline = false): string =>
  `/api/ticket/attachment/${id}${inline ? '?inline=1' : ''}`

/** 默认只展开最近一问一答，打开工单不用滚动就能看到最新回复 */
const RECENT_MESSAGES = 2

type Props = {
  messages: TicketMessage[]
  currentUserId: number | undefined
}

export function TicketConversation({ messages, currentUserId }: Props) {
  const { t } = useTranslation()
  const [showAll, setShowAll] = useState(false)
  const hiddenCount = showAll
    ? 0
    : Math.max(0, messages.length - RECENT_MESSAGES)

  return (
    <section className='rounded-lg border p-4 sm:p-5'>
      <h2 className='mb-4 text-base font-semibold'>{t('Conversation')}</h2>

      {messages.length === 0 ? (
        <div className='text-muted-foreground py-12 text-center text-sm'>
          {t('No messages yet')}
        </div>
      ) : (
        <div className='flex flex-col gap-3'>
          {hiddenCount > 0 && (
            <Button
              type='button'
              variant='ghost'
              size='sm'
              className='self-center'
              onClick={() => setShowAll(true)}
            >
              {t('Show {{count}} earlier messages', { count: hiddenCount })}
            </Button>
          )}
          {messages.slice(hiddenCount).map((message) => (
            <MessageItem
              key={message.id}
              message={message}
              isMine={Number(message.user_id) === Number(currentUserId)}
            />
          ))}
        </div>
      )}
    </section>
  )
}

function MessageItem({
  message,
  isMine,
}: {
  message: TicketMessage
  isMine: boolean
}) {
  const { t } = useTranslation()
  const badge = resolveRoleBadge(message.role)
  const attachments: TicketAttachment[] = Array.isArray(message.attachments)
    ? message.attachments
    : []
  const images = attachments.filter((a) => isImageMime(a.mime_type))
  const files = attachments.filter((a) => !isImageMime(a.mime_type))

  return (
    <div className={cn('flex', isMine ? 'justify-end' : 'justify-start')}>
      <div
        className={cn(
          'w-full min-w-0 rounded-lg border px-4 py-3 @3xl/content:max-w-[85%]',
          isMine
            ? 'border-primary/30 bg-primary/5'
            : 'bg-muted/40 border-muted-foreground/10'
        )}
      >
        <div className='mb-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1'>
          <div className='flex min-w-0 flex-wrap items-center gap-1.5'>
            <span className='min-w-0 text-sm font-semibold break-words'>
              {message.username || t('Unknown user')}
            </span>
            <Badge
              variant='outline'
              className={cn('font-normal', badge.className)}
            >
              {t(badge.labelKey)}
            </Badge>
          </div>
          <span className='text-muted-foreground text-xs'>
            {formatTicketTimestamp(message.created_time)}
          </span>
        </div>

        {message.content && (
          <p className='text-sm wrap-anywhere whitespace-pre-wrap'>
            {message.content}
          </p>
        )}

        {images.length > 0 && (
          <div className='mt-2 flex flex-wrap gap-2'>
            {images.map((img) => (
              <a
                key={img.id}
                href={attachmentUrl(img.id, true)}
                target='_blank'
                rel='noreferrer'
                className='overflow-hidden rounded-md border'
              >
                <img
                  src={attachmentUrl(img.id, true)}
                  alt={img.file_name}
                  className='h-28 w-28 object-cover'
                />
              </a>
            ))}
          </div>
        )}

        {files.length > 0 && (
          <div className='mt-2 flex flex-col items-start gap-1.5'>
            {files.map((f) => (
              <a
                key={f.id}
                href={attachmentUrl(f.id)}
                target='_blank'
                rel='noreferrer'
                title={f.file_name}
                className='text-primary flex max-w-full min-w-0 items-center gap-1.5 text-xs no-underline hover:underline'
              >
                <FileIcon className='size-3 shrink-0' />
                <span className='min-w-0 truncate'>{f.file_name}</span>
                <span className='text-muted-foreground shrink-0'>
                  ({humanSize(f.size)})
                </span>
              </a>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
