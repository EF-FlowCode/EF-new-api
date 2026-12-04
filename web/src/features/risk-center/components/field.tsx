import { cn } from '@/lib/utils'
import { Label } from '@/components/ui/label'

type FieldProps = {
  label: string
  children: React.ReactNode
  className?: string
}

/** 配置表单 / 规则弹窗里「标签 + 控件」的一行 */
export function Field({ label, children, className }: FieldProps) {
  return (
    <div className={cn('space-y-1.5', className)}>
      <Label>{label}</Label>
      {children}
    </div>
  )
}
