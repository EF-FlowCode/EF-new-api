import { useState } from 'react'
import { Settings2Icon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { useIsMobile } from '@/hooks/use-mobile'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { PromptInputButton } from '@/components/ai-elements/prompt-input'
import {
  getEnabledParameterCount,
  PLAYGROUND_PARAMETER_PANEL_SCROLL_CLASS,
} from '../../lib/parameters/playground-parameters'
import {
  PlaygroundParameterContent,
  type PlaygroundParameterContentProps,
} from './playground-parameter-panel'
import { PlaygroundSystemPromptContent } from './playground-system-prompt-panel'

type SettingsTab = 'system-prompt' | 'parameters'

export type PlaygroundSettingsPanelProps = PlaygroundParameterContentProps & {
  systemPrompt: string
  onSystemPromptChange: (value: string) => void
}

function SettingsTabs({
  compact = false,
  systemPrompt,
  onSystemPromptChange,
  ...parameterProps
}: PlaygroundSettingsPanelProps & { compact?: boolean }) {
  const { t } = useTranslation()
  // 系统提示词用得更多，默认打开这一页
  const [tab, setTab] = useState<SettingsTab>('system-prompt')
  const hasPrompt = systemPrompt.trim().length > 0
  const enabledCount = getEnabledParameterCount(parameterProps.parameterEnabled)

  return (
    <Tabs
      className={cn('min-h-0 gap-3', compact && 'px-4 pb-4')}
      onValueChange={(value) => setTab(value as SettingsTab)}
      value={tab}
    >
      <TabsList className='w-full'>
        <TabsTrigger className='gap-1.5' value='system-prompt'>
          {t('System prompt')}
          {hasPrompt && (
            <span
              aria-hidden='true'
              className='bg-primary size-1.5 rounded-full'
            />
          )}
        </TabsTrigger>
        <TabsTrigger className='gap-1.5' value='parameters'>
          {t('Parameters')}
          {enabledCount > 0 && (
            <span className='text-muted-foreground tabular-nums'>
              {enabledCount}
            </span>
          )}
        </TabsTrigger>
      </TabsList>

      <TabsContent
        className={cn('grid gap-3', PLAYGROUND_PARAMETER_PANEL_SCROLL_CLASS)}
        value='system-prompt'
      >
        <p className='text-muted-foreground text-xs leading-4'>
          {t(
            'Sent as the first system message of this conversation. Each conversation keeps its own prompt.'
          )}
        </p>
        <PlaygroundSystemPromptContent
          disabled={parameterProps.disabled}
          onChange={onSystemPromptChange}
          value={systemPrompt}
        />
      </TabsContent>

      <TabsContent
        className={cn('grid gap-3', PLAYGROUND_PARAMETER_PANEL_SCROLL_CLASS)}
        value='parameters'
      >
        <p className='text-muted-foreground text-xs leading-4'>
          {t('Only enabled parameters are sent with the request.')}
        </p>
        <PlaygroundParameterContent {...parameterProps} />
      </TabsContent>
    </Tabs>
  )
}

/**
 * One "Settings" entry for the conversation's system prompt and the request
 * parameters (popover on desktop, bottom sheet on mobile). The trigger shows
 * a dot when a system prompt is set and the number of enabled parameters.
 */
export function PlaygroundSettingsPanel(props: PlaygroundSettingsPanelProps) {
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const hasPrompt = props.systemPrompt.trim().length > 0
  const enabledCount = getEnabledParameterCount(props.parameterEnabled)

  const trigger = (
    <PromptInputButton
      aria-label={t('Settings')}
      className={cn(
        'hover:bg-muted/70 relative font-medium',
        hasPrompt || enabledCount > 0
          ? 'text-primary hover:text-primary'
          : 'text-muted-foreground hover:text-foreground'
      )}
      disabled={props.disabled}
      variant='ghost'
    >
      <Settings2Icon size={16} />
      {enabledCount > 0 ? (
        <span className='bg-primary text-primary-foreground absolute -top-1 -right-1 flex h-3.5 min-w-3.5 items-center justify-center rounded-full px-1 text-[9px] leading-none font-semibold'>
          {enabledCount}
        </span>
      ) : (
        hasPrompt && (
          <span className='bg-primary absolute top-1 right-1 size-1.5 rounded-full' />
        )
      )}
    </PromptInputButton>
  )

  if (isMobile) {
    return (
      <Sheet>
        <Tooltip>
          <TooltipTrigger asChild>
            <SheetTrigger asChild>{trigger}</SheetTrigger>
          </TooltipTrigger>
          <TooltipContent>
            <p>{t('Settings')}</p>
          </TooltipContent>
        </Tooltip>
        <SheetContent
          className='max-h-[85vh] overflow-hidden rounded-t-xl'
          side='bottom'
        >
          <SheetHeader>
            <SheetTitle>{t('Settings')}</SheetTitle>
          </SheetHeader>
          <SettingsTabs {...props} compact />
        </SheetContent>
      </Sheet>
    )
  }

  return (
    <Popover>
      <Tooltip>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>{trigger}</PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent>
          <p>{t('Settings')}</p>
        </TooltipContent>
      </Tooltip>
      <PopoverContent
        align='start'
        className='w-[26rem] max-w-[calc(100vw-2rem)] p-3'
        collisionPadding={8}
        side='top'
        sideOffset={8}
      >
        <SettingsTabs {...props} />
      </PopoverContent>
    </Popover>
  )
}
