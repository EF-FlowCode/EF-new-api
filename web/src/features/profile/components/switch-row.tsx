import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'

type SwitchRowProps = {
  id: string
  title: ReactNode
  description?: ReactNode
  checked: boolean
  onCheckedChange: (checked: boolean) => void
  disabled?: boolean
  className?: string
}

/** 一行一个开关：左边标题和说明，右边开关；点标题也能切换。 */
export function SwitchRow(props: SwitchRowProps) {
  return (
    <div
      className={cn(
        'flex items-center justify-between gap-4 py-3',
        props.className
      )}
    >
      <div className={cn('min-w-0 space-y-1', props.disabled && 'opacity-50')}>
        <Label htmlFor={props.id} className='leading-5'>
          {props.title}
        </Label>
        {props.description != null && (
          <p
            id={`${props.id}-description`}
            className='text-muted-foreground text-xs leading-5'
          >
            {props.description}
          </p>
        )}
      </div>
      <Switch
        id={props.id}
        className='shrink-0'
        checked={props.checked}
        disabled={props.disabled}
        onCheckedChange={props.onCheckedChange}
        aria-describedby={
          props.description != null ? `${props.id}-description` : undefined
        }
      />
    </div>
  )
}
