import * as React from 'react'
import { cn } from '@/lib/utils'

// eflow: 最后一列是操作按钮的手写表格用 pinActions 把它固定在右侧，横向滚动时按钮不会被藏住。
// 跨列的空状态行不固定。用列定义渲染的表格改用 components/data-table/pinned-actions.ts。
const PIN_ACTIONS =
  '[&_tr>*:last-child:not([colspan])]:bg-background [&_tr>*:last-child:not([colspan])]:sticky [&_tr>*:last-child:not([colspan])]:end-0 [&_tr>*:last-child:not([colspan])]:z-[1] [&_tr>*:last-child:not([colspan])]:shadow-[inset_1px_0_0_var(--border)] [&_tr:hover>*:last-child:not([colspan])]:bg-[color-mix(in_srgb,var(--muted)_50%,var(--background))]'

function Table({
  className,
  pinActions = false,
  ...props
}: React.ComponentProps<'table'> & { pinActions?: boolean }) {
  return (
    <div
      data-slot='table-container'
      className='relative w-full overflow-x-auto overflow-y-clip'
    >
      <table
        data-slot='table'
        className={cn(
          'w-full caption-bottom text-sm',
          pinActions && PIN_ACTIONS,
          className
        )}
        {...props}
      />
    </div>
  )
}

function TableHeader({ className, ...props }: React.ComponentProps<'thead'>) {
  return (
    <thead
      data-slot='table-header'
      className={cn('[&_tr]:border-b', className)}
      {...props}
    />
  )
}

function TableBody({ className, ...props }: React.ComponentProps<'tbody'>) {
  return (
    <tbody
      data-slot='table-body'
      className={cn('[&_tr:last-child]:border-0', className)}
      {...props}
    />
  )
}

function TableFooter({ className, ...props }: React.ComponentProps<'tfoot'>) {
  return (
    <tfoot
      data-slot='table-footer'
      className={cn(
        'bg-muted/50 border-t font-medium [&>tr]:last:border-b-0',
        className
      )}
      {...props}
    />
  )
}

function TableRow({ className, ...props }: React.ComponentProps<'tr'>) {
  return (
    <tr
      data-slot='table-row'
      className={cn(
        'hover:bg-muted/50 data-[state=selected]:bg-muted border-b transition-colors',
        className
      )}
      {...props}
    />
  )
}

function TableHead({ className, ...props }: React.ComponentProps<'th'>) {
  return (
    <th
      data-slot='table-head'
      className={cn(
        'text-foreground h-10 px-2 text-start align-middle font-medium whitespace-nowrap [&:has([role=checkbox])]:pe-0 [&>[role=checkbox]]:translate-y-[2px]',
        className
      )}
      {...props}
    />
  )
}

function TableCell({ className, ...props }: React.ComponentProps<'td'>) {
  return (
    <td
      data-slot='table-cell'
      className={cn(
        'p-2 align-middle whitespace-nowrap [&:has([role=checkbox])]:pe-0 [&>[role=checkbox]]:translate-y-[2px]',
        className
      )}
      {...props}
    />
  )
}

function TableCaption({
  className,
  ...props
}: React.ComponentProps<'caption'>) {
  return (
    <caption
      data-slot='table-caption'
      className={cn('text-muted-foreground mt-4 text-sm', className)}
      {...props}
    />
  )
}

export {
  Table,
  TableHeader,
  TableBody,
  TableFooter,
  TableHead,
  TableRow,
  TableCell,
  TableCaption,
}
