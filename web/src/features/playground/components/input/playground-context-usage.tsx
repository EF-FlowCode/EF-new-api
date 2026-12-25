import { useMemo, useState } from 'react'
import { ScissorsIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { estimateConversationUsage, trimConversation } from '../../lib'
import type { Message } from '../../types'

// 软阈值只用于变色提示：各模型真实上下文窗口未知，不做硬上限
const SOFT_TOKEN_LIMIT = 32_000
const KEEP_RECENT_MESSAGES = 10

type PlaygroundContextUsageProps = {
  disabled?: boolean
  messages: Message[]
  onTrim: (messages: Message[]) => void
  systemPrompt: string
}

function formatCompactTokens(tokens: number, language: string): string {
  try {
    return new Intl.NumberFormat(language, {
      notation: 'compact',
      maximumFractionDigits: 1,
    }).format(tokens)
  } catch {
    return String(tokens)
  }
}

/**
 * Compact context estimate inside the input card footer ("≈12.3K"). Always
 * rendered (greyed out without messages) so the card never jumps; details and
 * trimming open in a popover.
 */
export function PlaygroundContextUsage({
  disabled,
  messages,
  onTrim,
  systemPrompt,
}: PlaygroundContextUsageProps) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const usage = useMemo(
    () => estimateConversationUsage(messages, systemPrompt),
    [messages, systemPrompt]
  )

  const isEmpty = messages.length === 0
  const isOverSoftLimit = usage.tokens >= SOFT_TOKEN_LIMIT
  const canTrim = messages.length > KEEP_RECENT_MESSAGES

  return (
    <>
      <Popover onOpenChange={setOpen} open={open}>
        <PopoverTrigger asChild>
          <button
            aria-label={t('Context usage')}
            className={cn(
              'hover:bg-muted/70 focus-visible:ring-ring/50 h-8 shrink-0 rounded-md px-2 text-xs tabular-nums transition-colors outline-none focus-visible:ring-[3px]',
              isEmpty
                ? 'text-muted-foreground/60'
                : isOverSoftLimit
                  ? 'text-amber-600 dark:text-amber-500'
                  : 'text-muted-foreground hover:text-foreground'
            )}
            type='button'
          >
            ≈{formatCompactTokens(usage.tokens, i18n.language)}
          </button>
        </PopoverTrigger>
        <PopoverContent
          align='start'
          className='w-72 max-w-[calc(100vw-2rem)] gap-2 p-3'
          collisionPadding={8}
          side='top'
          sideOffset={8}
        >
          <div
            className={cn(
              'text-sm font-semibold tabular-nums',
              isOverSoftLimit && 'text-amber-600 dark:text-amber-500'
            )}
          >
            {t('Context ≈ {{tokens}} tokens', {
              tokens: usage.tokens.toLocaleString(),
            })}
          </div>
          <div className='text-muted-foreground text-xs tabular-nums'>
            {t('{{count}} messages', { count: usage.messages })}
            {usage.files > 0 &&
              ` · ${t('{{count}} files', { count: usage.files })}`}
          </div>
          <p className='text-muted-foreground text-xs leading-4'>
            {t(
              'Rough estimate for reference only; images and PDFs are not included.'
            )}
          </p>
          {canTrim && (
            <Button
              className='h-7 gap-1 self-start px-2 text-xs'
              disabled={disabled}
              onClick={() => {
                setOpen(false)
                setConfirmOpen(true)
              }}
              size='sm'
              variant='outline'
            >
              <ScissorsIcon className='size-3' />
              {t('Trim')}
            </Button>
          )}
        </PopoverContent>
      </Popover>

      <ConfirmDialog
        confirmText={t('Trim')}
        desc={t(
          'Older messages will be removed. System messages and the most recent {{count}} messages are kept.',
          { count: KEEP_RECENT_MESSAGES }
        )}
        handleConfirm={() => {
          onTrim(trimConversation(messages, KEEP_RECENT_MESSAGES))
          setConfirmOpen(false)
        }}
        onOpenChange={setConfirmOpen}
        open={confirmOpen}
        title={t('Trim conversation?')}
      />
    </>
  )
}
