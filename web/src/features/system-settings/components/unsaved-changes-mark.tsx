import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'

type UnsavedChangesMarkProps = {
  dirty: boolean
  className?: string
}

/** 保存按钮旁的统一标记：表单有未保存的修改时显示。 */
export function UnsavedChangesMark({
  dirty,
  className,
}: UnsavedChangesMarkProps) {
  const { t } = useTranslation()
  if (!dirty) return null

  return (
    <span
      role='status'
      className={cn(
        'inline-flex items-center gap-1.5 text-sm text-orange-700 dark:text-orange-400',
        className
      )}
    >
      <span className='size-2 shrink-0 rounded-full bg-orange-500' />
      {t('You have unsaved changes')}
    </span>
  )
}
