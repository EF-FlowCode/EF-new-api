import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  PromptInput,
  PromptInputAttachment,
  PromptInputFooter,
  PromptInputTextarea,
  usePromptInputAttachments,
  type PromptInputMessage,
} from '@/components/ai-elements/prompt-input'
import { InlineError } from '@/components/inline-error'
import { MAX_ATTACHMENT_FILE_SIZE, MAX_ATTACHMENT_FILES } from '../../constants'
import type { PlaygroundModelIssue } from '../../hooks/use-playground-options'
import {
  ATTACHMENT_ACCEPT,
  AttachmentError,
  buildMessageAttachments,
  getSubmittableInput,
} from '../../lib'
import type {
  ModelOption,
  GroupOption,
  Message,
  MessageAttachment,
  ParameterEnabled,
  PlaygroundConfig,
} from '../../types'
import { PlaygroundInputControls } from './playground-input-controls'
import { PlaygroundInputTools } from './playground-input-tools'

export type PlaygroundSuggestion = { text: string; id: number }

interface PlaygroundInputProps {
  config: PlaygroundConfig
  onSubmit: (text: string, attachments: MessageAttachment[]) => void
  onStop?: () => void
  disabled?: boolean
  isGenerating?: boolean
  models: ModelOption[]
  modelValue: string
  onModelChange: (value: string) => void
  isModelLoading?: boolean
  /** 不能发送的原因，显示在输入框里 */
  modelIssue?: PlaygroundModelIssue | null
  onRetryModels?: () => void
  /** 点选的示例；id 变化时填入输入框 */
  suggestion?: PlaygroundSuggestion | null
  groups: GroupOption[]
  groupValue: string
  onGroupChange: (value: string) => void
  hasMessages?: boolean
  onConfigChange: <K extends keyof PlaygroundConfig>(
    key: K,
    value: PlaygroundConfig[K]
  ) => void
  onClearMessages?: () => void
  // 窄屏（<768px）工具条最左侧的“会话”入口
  onOpenSessions?: () => void
  onParameterEnabledChange: (
    key: keyof ParameterEnabled,
    value: boolean
  ) => void
  parameterEnabled: ParameterEnabled
  systemPrompt: string
  onSystemPromptChange: (value: string) => void
  // 当前会话消息：输入卡底栏的上下文用量与裁剪
  messages: Message[]
  onTrimMessages: (messages: Message[]) => void
}

function PlaygroundInputAttachments() {
  const attachments = usePromptInputAttachments()
  if (attachments.files.length === 0) return null

  return (
    <div className='flex w-full flex-wrap gap-2 px-4 pt-3'>
      {attachments.files.map((file) => (
        <PromptInputAttachment data={file} key={file.id} />
      ))}
    </div>
  )
}

export function PlaygroundInput({
  config,
  onSubmit,
  onStop,
  disabled,
  isGenerating,
  models,
  modelValue,
  onModelChange,
  isModelLoading = false,
  modelIssue,
  onRetryModels,
  suggestion,
  groups,
  groupValue,
  onGroupChange,
  hasMessages = false,
  onConfigChange,
  onClearMessages,
  onOpenSessions,
  onParameterEnabledChange,
  parameterEnabled,
  systemPrompt,
  onSystemPromptChange,
  messages,
  onTrimMessages,
}: PlaygroundInputProps) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const [appliedSuggestion, setAppliedSuggestion] = useState(suggestion?.id)
  if (suggestion && suggestion.id !== appliedSuggestion) {
    setAppliedSuggestion(suggestion.id)
    // 已经写了内容就接在后面，不覆盖
    setText(text.trim() ? `${text}\n${suggestion.text}` : suggestion.text)
  }
  useEffect(() => {
    if (suggestion) textareaRef.current?.focus()
  }, [suggestion])
  const [isPreparingFiles, setIsPreparingFiles] = useState(false)
  const isBusy = disabled || isPreparingFiles

  const handleSubmit = async (message: PromptInputMessage) => {
    const submittable = getSubmittableInput(message, isBusy)
    if (!submittable) return

    let attachments: MessageAttachment[] = []
    if (submittable.files.length > 0) {
      setIsPreparingFiles(true)
      try {
        attachments = await buildMessageAttachments(submittable.files)
      } catch (error) {
        toast.error(
          error instanceof AttachmentError
            ? `${error.filename}: ${t(error.message)}`
            : t('Failed to read file')
        )
        // Rejecting keeps the attachments in the input so the user can fix them.
        throw error
      } finally {
        setIsPreparingFiles(false)
      }
    }

    onSubmit(submittable.text, attachments)
    setText('')
  }

  const handleAttachmentError = (error: {
    code: 'max_files' | 'max_file_size' | 'accept'
  }) => {
    if (error.code === 'max_file_size') {
      toast.error(
        t('Each file must be smaller than {{size}} MB', {
          size: MAX_ATTACHMENT_FILE_SIZE / 1024 / 1024,
        })
      )
      return
    }
    if (error.code === 'max_files') {
      toast.error(
        t('You can attach up to {{count}} files', {
          count: MAX_ATTACHMENT_FILES,
        })
      )
      return
    }
    toast.error(t('Supported files: images, PDF, Word (.docx) and text files'))
  }

  return (
    <div className='grid shrink-0 gap-4 px-1 md:pb-4'>
      <PromptInput
        accept={ATTACHMENT_ACCEPT}
        className='relative'
        groupClassName='bg-background/95 dark:bg-background/80 border-border/70 shadow-[0_18px_60px_-32px_rgba(0,0,0,0.65)] ring-1 ring-foreground/5 rounded-xl overflow-hidden transition-all duration-200 focus-within:border-primary/45 focus-within:ring-primary/15 focus-within:shadow-[0_22px_70px_-34px_rgba(0,0,0,0.75)]'
        maxFileSize={MAX_ATTACHMENT_FILE_SIZE}
        maxFiles={MAX_ATTACHMENT_FILES}
        multiple
        onError={handleAttachmentError}
        onSubmit={handleSubmit}
      >
        <PlaygroundInputAttachments />
        <PromptInputTextarea
          ref={textareaRef}
          autoComplete='off'
          autoCorrect='off'
          autoCapitalize='off'
          spellCheck={false}
          className='min-h-20 px-5 pt-4 pb-3 leading-7 md:min-h-24 md:text-base'
          disabled={isBusy}
          onChange={(event) => setText(event.target.value)}
          placeholder={t('Ask anything')}
          value={text}
        />

        {modelIssue === 'failed' && (
          <InlineError
            className='w-full px-5 pb-3'
            message={t('Failed to load models')}
            onRetry={onRetryModels}
          />
        )}
        {modelIssue === 'empty' && (
          <p
            className='text-muted-foreground w-full px-5 pb-3 text-start text-sm'
            role='status'
          >
            {t('This group has no models. Switch to another group to send.')}
          </p>
        )}

        <PromptInputFooter className='border-border/60 bg-muted/20 dark:bg-muted/10 border-t px-3 py-2.5 backdrop-blur'>
          <PlaygroundInputControls
            disabled={isBusy}
            groups={groups}
            groupValue={groupValue}
            isGenerating={isGenerating}
            isModelLoading={isModelLoading}
            models={models}
            modelValue={modelValue}
            onGroupChange={onGroupChange}
            onModelChange={onModelChange}
            onStop={onStop}
            text={text}
            tools={
              <PlaygroundInputTools
                config={config}
                disabled={isBusy}
                hasMessages={hasMessages}
                messages={messages}
                onConfigChange={onConfigChange}
                onClearMessages={onClearMessages}
                onOpenSessions={onOpenSessions}
                onParameterEnabledChange={onParameterEnabledChange}
                onSystemPromptChange={onSystemPromptChange}
                onTrimMessages={onTrimMessages}
                parameterEnabled={parameterEnabled}
                systemPrompt={systemPrompt}
              />
            }
          />
        </PromptInputFooter>
      </PromptInput>
    </div>
  )
}
