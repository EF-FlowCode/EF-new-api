import { Link, createFileRoute, redirect } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  ChatLinkPage,
  ChatNotice,
} from '@/features/chat/components/chat-link-page'

export const Route = createFileRoute('/_authenticated/chat/$chatId')({
  loader: async ({ params }) => {
    if (!Number.isInteger(Number(params.chatId))) {
      throw redirect({ to: '/dashboard' })
    }
  },
  component: ChatRouteComponent,
})

function ChatRouteComponent() {
  const { t } = useTranslation()
  const { chatId } = Route.useParams()

  return (
    <ChatLinkPage
      // 按 id 找：无效的预设会被过滤掉，数组下标和 id 不一定一致
      select={(presets) => presets.find((preset) => preset.id === chatId)}
      missing={
        <ChatNotice
          title={t('Chat preset not found')}
          description={t(
            'The requested chat preset does not exist or has been removed.'
          )}
          action={
            <Button variant='outline' size='sm' asChild>
              <Link to='/dashboard'>{t('Return to dashboard')}</Link>
            </Button>
          }
        />
      }
    >
      {(url, preset) => (
        <iframe
          src={url}
          key={url}
          className='min-h-0 w-full flex-1 border-0'
          allow='camera; microphone'
          title={preset.name}
        />
      )}
    </ChatLinkPage>
  )
}
