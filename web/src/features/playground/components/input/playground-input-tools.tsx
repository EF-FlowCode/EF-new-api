import { useState } from 'react'
import { PaperclipIcon, PanelLeftOpenIcon, Trash2Icon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  PromptInputButton,
  PromptInputTools,
  usePromptInputAttachments,
} from '@/components/ai-elements/prompt-input'
import { ConfirmDialog } from '@/components/confirm-dialog'
import type { Message, ParameterEnabled, PlaygroundConfig } from '../../types'
import { PlaygroundContextUsage } from './playground-context-usage'
import { PlaygroundSettingsPanel } from './playground-settings-panel'

type PlaygroundInputToolsProps = {
  config: PlaygroundConfig
  disabled?: boolean
  hasMessages?: boolean
  onClearMessages?: () => void
  onOpenSessions?: () => void
  onConfigChange: <K extends keyof PlaygroundConfig>(
    key: K,
    value: PlaygroundConfig[K]
  ) => void
  onParameterEnabledChange: (
    key: keyof ParameterEnabled,
    value: boolean
  ) => void
  parameterEnabled: ParameterEnabled
  systemPrompt: string
  onSystemPromptChange: (value: string) => void
  messages: Message[]
  onTrimMessages: (messages: Message[]) => void
}

export function PlaygroundInputTools({
  config,
  disabled,
  hasMessages = false,
  onClearMessages,
  onOpenSessions,
  onConfigChange,
  onParameterEnabledChange,
  parameterEnabled,
  systemPrompt,
  onSystemPromptChange,
  messages,
  onTrimMessages,
}: PlaygroundInputToolsProps) {
  const { t } = useTranslation()
  const attachments = usePromptInputAttachments()
  const [clearConfirmOpen, setClearConfirmOpen] = useState(false)

  const handleClearMessages = () => {
    // 清空成功的提示由页面在真正清空后给出（可能还要先确认离开编辑）
    onClearMessages?.()
    setClearConfirmOpen(false)
  }

  return (
    <div className='flex min-w-0 items-center gap-1'>
      <PromptInputTools className='bg-background/70 border-border/60 rounded-lg border p-1 shadow-xs'>
        {onOpenSessions && (
          <PromptInputButton
            aria-label={t('Show conversations')}
            className='text-muted-foreground hover:text-foreground hover:bg-muted/70 font-medium md:hidden'
            onClick={onOpenSessions}
            variant='ghost'
          >
            <PanelLeftOpenIcon size={16} />
          </PromptInputButton>
        )}

        {/* 点一下直接打开文件选择框；粘贴、拖拽照常可用 */}
        <Tooltip>
          <TooltipTrigger asChild>
            <PromptInputButton
              aria-label={t('Attach')}
              className='text-muted-foreground hover:text-foreground hover:bg-muted/70 font-medium'
              disabled={disabled}
              onClick={() => attachments.openFileDialog()}
              variant='ghost'
            >
              <PaperclipIcon size={16} />
            </PromptInputButton>
          </TooltipTrigger>
          <TooltipContent>
            <p>{t('Attach')}</p>
          </TooltipContent>
        </Tooltip>

        <PlaygroundSettingsPanel
          config={config}
          disabled={disabled}
          onConfigChange={onConfigChange}
          onParameterEnabledChange={onParameterEnabledChange}
          onSystemPromptChange={onSystemPromptChange}
          parameterEnabled={parameterEnabled}
          systemPrompt={systemPrompt}
        />

        <Tooltip>
          <TooltipTrigger asChild>
            <PromptInputButton
              aria-label={t('Clear chat history')}
              className='text-muted-foreground hover:text-destructive hover:bg-destructive/10 font-medium'
              disabled={disabled || !hasMessages || !onClearMessages}
              onClick={() => setClearConfirmOpen(true)}
              variant='ghost'
            >
              <Trash2Icon size={16} />
            </PromptInputButton>
          </TooltipTrigger>
          <TooltipContent>
            <p>{t('Clear chat history')}</p>
          </TooltipContent>
        </Tooltip>
      </PromptInputTools>

      <PlaygroundContextUsage
        disabled={disabled}
        messages={messages}
        onTrim={onTrimMessages}
        systemPrompt={systemPrompt}
      />

      <ConfirmDialog
        destructive
        desc={t(
          'All playground messages saved in this browser will be removed. This cannot be undone.'
        )}
        confirmText={t('Clear')}
        handleConfirm={handleClearMessages}
        open={clearConfirmOpen}
        onOpenChange={setClearConfirmOpen}
        title={t('Clear chat history?')}
      />
    </div>
  )
}
