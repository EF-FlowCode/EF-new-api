import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'

/**
 * eflow: 配置块右上统一的「表格 | JSON」切换。
 * 替换原来五种样子的可视 / JSON 切换。
 */
export function EditorModeToggle({
  mode,
  onChange,
  className,
}: {
  mode: 'visual' | 'json'
  onChange: (mode: 'visual' | 'json') => void
  className?: string
}) {
  const { t } = useTranslation()
  return (
    <div
      role='radiogroup'
      aria-label={t('Editor mode')}
      className={cn(
        'border-border inline-flex overflow-hidden rounded-md border text-xs',
        className
      )}
    >
      {(['visual', 'json'] as const).map((m) => (
        <button
          key={m}
          type='button'
          role='radio'
          aria-checked={mode === m}
          onClick={() => onChange(m)}
          className={cn(
            'text-muted-foreground px-2.5 py-1 transition-colors',
            mode === m && 'bg-primary/10 text-primary font-semibold'
          )}
        >
          {m === 'visual' ? t('Table') : 'JSON'}
        </button>
      ))}
    </div>
  )
}
