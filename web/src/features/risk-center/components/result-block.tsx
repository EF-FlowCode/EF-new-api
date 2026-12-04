import { cn } from '@/lib/utils'

type ResultBlockProps = {
  /** 接口返回的原始结果；null / undefined 时不显示 */
  result: unknown
  className?: string
}

/** IP 检测、审核调试共用的原始 JSON 结果展示 */
export function ResultBlock({ result, className }: ResultBlockProps) {
  if (result == null) return null
  return (
    <div className={cn('bg-muted/40 rounded-md p-3', className)}>
      <pre className='overflow-x-auto text-xs whitespace-pre-wrap'>
        {JSON.stringify(result, null, 2)}
      </pre>
    </div>
  )
}
