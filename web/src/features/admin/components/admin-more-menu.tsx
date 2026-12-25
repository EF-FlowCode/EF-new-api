import type { ReactNode } from 'react'
import { MoreHorizontal } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

/**
 * eflow: 标题行右侧的「⋯」菜单：放全局性 / 低频操作（测试全部、清理失效码、导出…），
 * 不放批量栏。子元素用 DropdownMenuItem。
 */
export function AdminMoreMenu({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button variant='outline' size='icon' className='size-8' aria-label={t('More actions')}>
          <MoreHorizontal className='size-4' />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end' className='min-w-52'>
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
