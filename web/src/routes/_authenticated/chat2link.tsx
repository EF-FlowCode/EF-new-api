import { useEffect } from 'react'
import { Link, createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  ChatLinkPage,
  ChatLoading,
  ChatNotice,
} from '@/features/chat/components/chat-link-page'

export const Route = createFileRoute('/_authenticated/chat2link')({
  component: Chat2LinkPage,
})

/** 直接跳到第一个网页聊天预设 */
function Chat2LinkPage() {
  const { t } = useTranslation()

  return (
    <ChatLinkPage
      select={(presets) => presets.find((preset) => preset.type === 'web')}
      missing={
        <ChatNotice
          title={t('No available Web chat links')}
          description={t(
            'Ask your administrator to add one, or chat in the Playground.'
          )}
          action={
            <Button size='sm' asChild>
              <Link to='/playground'>{t('Open Playground')}</Link>
            </Button>
          }
        />
      }
    >
      {(url) => <RedirectTo url={url} />}
    </ChatLinkPage>
  )
}

function RedirectTo({ url }: { url: string }) {
  const { t } = useTranslation()

  useEffect(() => {
    // replace：后退时不会再次停在这个中转页上
    window.location.replace(url)
  }, [url])

  return <ChatLoading message={t('Redirecting to chat page...')} />
}
