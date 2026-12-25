import type { ReactNode } from 'react'
import { SendIcon, SquareIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  PromptInputButton,
  usePromptInputAttachments,
} from '@/components/ai-elements/prompt-input'
import { ModelGroupSelector } from '@/components/model-group-selector'
import { getInputControlState } from '../../lib'
import type { GroupOption, ModelOption } from '../../types'

type PlaygroundInputControlsProps = {
  disabled?: boolean
  groups: GroupOption[]
  groupValue: string
  isGenerating?: boolean
  isModelLoading?: boolean
  models: ModelOption[]
  modelValue: string
  onGroupChange: (value: string) => void
  onModelChange: (value: string) => void
  onStop?: () => void
  text: string
  tools: ReactNode
}

export function PlaygroundInputControls({
  disabled,
  groups,
  groupValue,
  isGenerating,
  isModelLoading = false,
  models,
  modelValue,
  onGroupChange,
  onModelChange,
  onStop,
  text,
  tools,
}: PlaygroundInputControlsProps) {
  const { t } = useTranslation()
  const attachments = usePromptInputAttachments()
  const { canSubmit, isSelectorDisabled, shouldShowStop } =
    getInputControlState({
      disabled,
      groups,
      hasAttachments: attachments.files.length > 0,
      hasStopHandler: Boolean(onStop),
      isGenerating,
      isModelLoading,
      models,
      text,
    })

  const renderSelector = () => (
    <ModelGroupSelector
      selectedModel={modelValue}
      models={models}
      onModelChange={onModelChange}
      selectedGroup={groupValue}
      groups={groups}
      onGroupChange={onGroupChange}
      disabled={isSelectorDisabled}
    />
  )

  const renderSubmitButton = () =>
    shouldShowStop ? (
      <PromptInputButton
        className='border-destructive/25 bg-destructive/10 text-destructive hover:bg-destructive/15 font-medium'
        onClick={onStop}
        variant='secondary'
      >
        <SquareIcon className='fill-current' size={16} />
        <span className='hidden sm:inline'>{t('Stop')}</span>
        <span className='sr-only sm:hidden'>{t('Stop')}</span>
      </PromptInputButton>
    ) : (
      <PromptInputButton
        className='bg-primary text-primary-foreground hover:bg-primary/90 disabled:bg-muted disabled:text-muted-foreground h-8 px-3 font-medium shadow-sm'
        disabled={!canSubmit}
        type='submit'
        variant='default'
      >
        <SendIcon size={16} />
        <span className='hidden sm:inline'>{t('Send')}</span>
        <span className='sr-only sm:hidden'>{t('Send')}</span>
      </PromptInputButton>
    )

  // 按输入卡自身宽度（容器查询）而不是视口切换单行 / 两行：会话侧栏展开与否、
  // 全站侧栏宽度都会改变输入卡的实际宽度。@xl = 36rem。
  return (
    <div className='@container/controls w-full'>
      <div className='flex w-full flex-col gap-2.5 @xl/controls:flex-row @xl/controls:items-center @xl/controls:justify-between'>
        <div className='flex min-w-0 items-center justify-end @xl/controls:hidden'>
          {renderSelector()}
        </div>

        <div className='flex items-center justify-between gap-2 @xl/controls:justify-start'>
          {tools}
          <div className='flex items-center gap-1.5 @xl/controls:hidden'>
            {renderSubmitButton()}
          </div>
        </div>

        <div className='hidden min-w-0 items-center gap-2 @xl/controls:flex'>
          {renderSelector()}
          {renderSubmitButton()}
        </div>
      </div>
    </div>
  )
}
