import type { ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  KeyRound,
  Loader2,
  MessageCircleWarning,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { ErrorState } from '@/components/error-state'
import { AppHeader, Main } from '@/components/layout'
import {
  NoActiveChatKeyError,
  useActiveChatKey,
} from '../hooks/use-active-chat-key'
import { useChatPresets } from '../hooks/use-chat-presets'
import {
  chatLinkRequiresApiKey,
  resolveChatUrl,
  type ChatPreset,
} from '../lib/chat-links'

export function ChatNotice(props: {
  icon?: LucideIcon
  title: string
  description?: string
  action?: ReactNode
}) {
  const Icon = props.icon ?? MessageCircleWarning
  return (
    <Empty>
      <EmptyHeader>
        <EmptyMedia variant='icon'>
          <Icon />
        </EmptyMedia>
        <EmptyTitle>{props.title}</EmptyTitle>
        {props.description && (
          <EmptyDescription>{props.description}</EmptyDescription>
        )}
      </EmptyHeader>
      {props.action && <EmptyContent>{props.action}</EmptyContent>}
    </Empty>
  )
}

export function ChatLoading({ message }: { message: string }) {
  return (
    <div
      className='text-muted-foreground flex flex-1 flex-col items-center justify-center gap-3 p-6 text-sm'
      role='status'
    >
      <Loader2 className='size-7 animate-spin' aria-hidden='true' />
      {message}
    </div>
  )
}

/**
 * 聊天页和 /chat2link 共用：选出预设、按需取密钥、生成链接。
 * 只有链接模板用到密钥时才去取；每种打不开的情况都说明原因和下一步。
 */
export function ChatLinkPage(props: {
  select: (presets: ChatPreset[]) => ChatPreset | undefined
  /** 没有匹配的预设时显示 */
  missing: ReactNode
  children: (url: string, preset: ChatPreset) => ReactNode
}) {
  return (
    <>
      <AppHeader />
      <Main>
        <ChatLinkContent {...props} />
      </Main>
    </>
  )
}

function ChatLinkContent(props: Parameters<typeof ChatLinkPage>[0]) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { chatPresets, serverAddress, isLoading, isError } = useChatPresets()
  const preset = props.select(chatPresets)
  const isWeb = preset?.type === 'web'
  const needsKey = isWeb && chatLinkRequiresApiKey(preset.url)
  const keyQuery = useActiveChatKey(needsKey)

  if (!preset) {
    if (isLoading) return <ChatLoading message={t('Loading...')} />
    if (isError) {
      return (
        <ErrorState
          title={t('Failed to load')}
          onRetry={() =>
            void queryClient.refetchQueries({ queryKey: STATUS_QUERY_KEY })
          }
        />
      )
    }
    return props.missing
  }

  if (!isWeb) {
    return (
      <ChatNotice
        title={t('Use sidebar shortcut')}
        description={`${preset.name} ${t(
          'opens in an external client. Trigger it from the sidebar or API key actions to launch the configured application.'
        )}`}
      />
    )
  }

  if (needsKey && !keyQuery.data) {
    if (keyQuery.error instanceof NoActiveChatKeyError) {
      return (
        <ChatNotice
          icon={KeyRound}
          title={t('No enabled API key')}
          description={t(
            'This chat link needs an API key. Create or enable one, then open it again.'
          )}
          action={
            <Button size='sm' asChild>
              <Link to='/keys'>{t('Go to API keys')}</Link>
            </Button>
          }
        />
      )
    }
    if (keyQuery.isError) {
      return (
        <ErrorState
          title={t('Unable to open chat')}
          description={t('Failed to load API keys')}
          onRetry={() => void keyQuery.refetch()}
        />
      )
    }
    return <ChatLoading message={t('Preparing your chat link…')} />
  }

  const url = resolveChatUrl({
    template: preset.url,
    apiKey: needsKey ? keyQuery.data : undefined,
    serverAddress,
  })
  return props.children(url, preset)
}
