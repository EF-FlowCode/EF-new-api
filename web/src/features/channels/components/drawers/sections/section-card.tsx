import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function CardHeading({
  title,
  icon,
}: {
  title: string
  icon?: ReactNode
}) {
  return (
    <div className='flex items-center gap-2.5'>
      {icon && (
        <span className='bg-primary/10 text-primary flex h-8 w-8 items-center justify-center rounded-lg'>
          {icon}
        </span>
      )}
      <h3 className='text-sm font-semibold tracking-tight'>{title}</h3>
    </div>
  )
}

export function SubHeading({
  title,
  icon,
}: {
  title: string
  icon?: ReactNode
}) {
  return (
    <div className='flex items-center gap-2'>
      {icon && <span className='text-muted-foreground'>{icon}</span>}
      <h4 className='text-muted-foreground text-xs font-medium tracking-wide uppercase'>
        {title}
      </h4>
    </div>
  )
}

/** One block of the channel editor: a bordered card, optionally titled. */
export function SectionCard({
  title,
  icon,
  className,
  children,
}: {
  title?: string
  icon?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <section
      className={cn(
        'bg-card space-y-4 rounded-xl border p-3 sm:p-5',
        className
      )}
    >
      {title && <CardHeading title={title} icon={icon} />}
      {children}
    </section>
  )
}
