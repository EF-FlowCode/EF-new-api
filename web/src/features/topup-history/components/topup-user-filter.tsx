import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DebouncedSearchInput } from '@/components/data-table'
import { parseUserIdInput } from '../lib'

type TopupUserFilterProps = {
  /** 当前生效的用户 ID（来自网址） */
  value: number | undefined
  onChange: (userId: number | undefined) => void
}

/** 管理端按用户 ID 精确筛选，支持 2433 和 #2433；输入停顿后生效 */
export function TopupUserFilter({ value, onChange }: TopupUserFilterProps) {
  const { t } = useTranslation()
  // 记下出错时生效的 ID：从别处改了筛选（点表格里的用户、重置）后提示自动消失
  const [invalidAt, setInvalidAt] = useState<{ value?: number } | null>(null)

  return (
    <div className='flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-2'>
      <DebouncedSearchInput
        value={value ? String(value) : ''}
        placeholder={t('User ID')}
        className='h-9 w-full sm:h-8 sm:w-32'
        onCommit={(input) => {
          const userId = parseUserIdInput(input)
          setInvalidAt(userId === null ? { value } : null)
          if (userId !== null) onChange(userId)
        }}
      />
      {invalidAt && invalidAt.value === value && (
        <span role='alert' className='text-destructive text-sm'>
          {t('Invalid user ID')}
        </span>
      )}
    </div>
  )
}
