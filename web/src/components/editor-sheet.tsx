import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'

// eflow: 管理端唯一的新建 / 编辑面板。
// 右侧滑出，三种宽度；手机（<768px）全屏。底部操作栏放取消 / 保存。

const WIDTHS = {
  narrow: 'sm:max-w-md',
  medium: 'sm:max-w-2xl',
  wide: 'sm:max-w-6xl',
} as const

export type EditorSheetWidth = keyof typeof WIDTHS

export function EditorSheet({
  open,
  onOpenChange,
  title,
  description,
  width = 'medium',
  footer,
  children,
  className,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: ReactNode
  description?: ReactNode
  width?: EditorSheetWidth
  footer?: ReactNode
  children: ReactNode
  className?: string
}) {
  const { t } = useTranslation()
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side='right'
        className={cn(
          'flex w-full max-w-none flex-col gap-0 p-0 max-sm:h-dvh max-sm:max-w-none',
          WIDTHS[width],
          className
        )}
      >
        <SheetHeader className='border-b px-5 py-4 text-start'>
          <SheetTitle>{title}</SheetTitle>
          <SheetDescription className={description ? undefined : 'sr-only'}>
            {description ?? t('Edit')}
          </SheetDescription>
        </SheetHeader>
        <div className='min-h-0 flex-1 overflow-y-auto px-5 py-4'>{children}</div>
        {footer && (
          <div className='bg-background/95 flex items-center justify-end gap-2 border-t px-5 py-3'>
            {footer}
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}
