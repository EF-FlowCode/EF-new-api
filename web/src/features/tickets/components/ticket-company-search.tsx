import { useState } from 'react'
import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

type TicketCompanySearchProps = {
  /** 当前生效的公司名称（来自 URL）；调用方用它做 key，URL 变了输入框跟着重置 */
  value: string
  /** 提交搜索；传空串表示清除 */
  onSearch: (companyName: string) => void
}

/** 管理端发票工单按发票抬头（公司名称）搜索，点「搜索」或回车才生效 */
export function TicketCompanySearch(props: TicketCompanySearchProps) {
  const { value, onSearch } = props
  const { t } = useTranslation()
  const [draft, setDraft] = useState(value)

  return (
    <form
      className='flex w-full items-center gap-2 sm:w-auto'
      onSubmit={(event) => {
        event.preventDefault()
        onSearch(draft.trim())
      }}
    >
      <Input
        id='invoice-company-search'
        aria-label={t('Search invoice title')}
        value={draft}
        placeholder={t('Search invoice title')}
        maxLength={255}
        className='h-9 sm:h-8 sm:w-64'
        onChange={(event) => setDraft(event.target.value)}
      />
      <Button
        type='submit'
        variant='outline'
        size='sm'
        className='h-9 shrink-0 sm:h-8'
      >
        <Search className='size-3.5' />
        {t('Search')}
      </Button>
      {value && (
        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='h-9 shrink-0 sm:h-8'
          onClick={() => onSearch('')}
        >
          {t('Clear search')}
        </Button>
      )}
    </form>
  )
}
