import { Fragment } from 'react'

type TargetSummaryItem = {
  label: string
  value: React.ReactNode
}

/** 确认框里列出操作对象（哪个用户 / 令牌 / 分组）的标签-值清单 */
export function TargetSummary({ items }: { items: TargetSummaryItem[] }) {
  return (
    <dl className='bg-muted/40 text-foreground grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 rounded-md border px-3 py-2 text-xs'>
      {items.map((item) => (
        <Fragment key={item.label}>
          <dt className='text-muted-foreground'>{item.label}</dt>
          <dd className='min-w-0 break-all'>{item.value}</dd>
        </Fragment>
      ))}
    </dl>
  )
}
