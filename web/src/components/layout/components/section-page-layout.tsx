import {
  Children,
  createContext,
  isValidElement,
  useContext,
  useState,
  type ReactElement,
  type ReactNode,
} from 'react'
import { useActiveWorkspaceId } from '@/hooks/use-active-workspace'
import { WORKSPACE_IDS } from '../lib/workspace-registry'
import { AppHeader } from './app-header'
import { Main } from './main'
import { PageFooterProvider } from './page-footer'

type SlotProps = { children?: ReactNode }

// eflow: AdminPage 骨架自带 AppHeader/Main/页脚；嵌入其中的旧页面组件
// 渲染 SectionPageLayout 时跳过外壳，只保留内容与自己的页脚 portal。
const AdminEmbedContext = createContext(false)

export function AdminPageEmbedProvider({ children }: { children: ReactNode }) {
  return (
    <AdminEmbedContext.Provider value={true}>
      {children}
    </AdminEmbedContext.Provider>
  )
}

function SectionPageLayoutTitle(_props: SlotProps) {
  return null
}
SectionPageLayoutTitle.displayName = 'SectionPageLayout.Title'

function SectionPageLayoutDescription(_props: SlotProps) {
  return null
}
SectionPageLayoutDescription.displayName = 'SectionPageLayout.Description'

function SectionPageLayoutActions(_props: SlotProps) {
  return null
}
SectionPageLayoutActions.displayName = 'SectionPageLayout.Actions'

function SectionPageLayoutContent(_props: SlotProps) {
  return null
}
SectionPageLayoutContent.displayName = 'SectionPageLayout.Content'

function SectionPageLayoutBreadcrumb(_props: SlotProps) {
  return null
}
SectionPageLayoutBreadcrumb.displayName = 'SectionPageLayout.Breadcrumb'

export type SectionPageLayoutProps = {
  children: ReactNode
}

export function SectionPageLayout(props: SectionPageLayoutProps) {
  const embedded = useContext(AdminEmbedContext)
  const [footerContainer, setFooterContainer] = useState<HTMLDivElement | null>(
    null
  )
  // 嵌入模式下 isAdminSurface 不用于渲染，但 hook 必须无条件调用
  const workspaceId = useActiveWorkspaceId()
  const isAdminSurface =
    !embedded && workspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS

  let title: ReactNode = null
  let description: ReactNode = null
  let actions: ReactNode = null
  let content: ReactNode = null
  let breadcrumb: ReactNode = null

  Children.forEach(props.children, (node) => {
    if (!isValidElement(node)) return
    const child = node as ReactElement<SlotProps>
    if (child.type === SectionPageLayoutTitle) title = child.props.children
    else if (child.type === SectionPageLayoutDescription)
      description = child.props.children
    else if (child.type === SectionPageLayoutActions)
      actions = child.props.children
    else if (child.type === SectionPageLayoutContent)
      content = child.props.children
    else if (child.type === SectionPageLayoutBreadcrumb)
      breadcrumb = child.props.children
  })

  if (embedded) {
    // 在 AdminPage 骨架内：跳过 AppHeader/Main，只渲染内容块。
    return (
      <div className='space-y-4'>
        {breadcrumb != null && <div>{breadcrumb}</div>}
        {actions != null && (
          <div className='flex flex-wrap items-center gap-1.5'>{actions}</div>
        )}
        <div>{content}</div>
      </div>
    )
  }

  return (
    <PageFooterProvider container={footerContainer}>
      <AppHeader />

      <Main>
        <div
          className={
            isAdminSurface
              ? 'bg-muted/20 shrink-0 border-b px-3 py-3 sm:px-5 sm:py-4'
              : 'shrink-0 px-3 pt-3 pb-1 sm:px-5 sm:pt-5'
          }
        >
          <div className='mx-auto w-full max-w-[1600px]'>
            {breadcrumb != null && <div className='mb-2'>{breadcrumb}</div>}
            <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5'>
              <div className='min-w-0'>
                <h1 className='text-lg font-bold tracking-tight break-words sm:text-xl'>
                  {title}
                </h1>
                {description != null && (
                  <p className='text-muted-foreground mt-0.5 text-sm'>
                    {description}
                  </p>
                )}
              </div>
              {actions != null && (
                <div className='flex max-w-full min-w-0 flex-wrap items-center gap-2'>
                  {actions}
                </div>
              )}
            </div>
          </div>
        </div>

        <div className='min-h-0 flex-1 overflow-auto px-3 py-3 sm:px-5 sm:py-4'>
          <div className='mx-auto w-full max-w-[1600px]'>{content}</div>
        </div>

        <div
          ref={setFooterContainer}
          className='bg-background/95 shrink-0 border-t px-3 py-2.5 backdrop-blur empty:hidden sm:px-5 sm:py-3'
        />
      </Main>
    </PageFooterProvider>
  )
}

SectionPageLayout.Title = SectionPageLayoutTitle
SectionPageLayout.Description = SectionPageLayoutDescription
SectionPageLayout.Actions = SectionPageLayoutActions
SectionPageLayout.Content = SectionPageLayoutContent
SectionPageLayout.Breadcrumb = SectionPageLayoutBreadcrumb
