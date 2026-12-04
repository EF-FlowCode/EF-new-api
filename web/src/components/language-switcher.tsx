import { useCallback, useState } from 'react'
import { switchLanguage } from '@/i18n/lazy-locale'
import i18next from 'i18next'
import { Languages, Check, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

const languages = [
  { code: 'en', label: 'English' },
  { code: 'zh', label: '中文' },
  { code: 'fr', label: 'Français' },
  { code: 'ru', label: 'Русский' },
  { code: 'ja', label: '日本語' },
  { code: 'vi', label: 'Tiếng Việt' },
]

export function LanguageSwitcher() {
  const { i18n, t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  // eflow: 非英文语言包按需下载，下载期间按钮转圈；菜单仍可用，再选别的语言以后一次为准。
  const [loadingCode, setLoadingCode] = useState<string | null>(null)

  const handleChangeLanguage = useCallback(
    async (code: string) => {
      setLoadingCode(code)
      const result = await switchLanguage(i18next, code)
      setLoadingCode((current) => (current === code ? null : current))
      if (result === 'superseded') return
      if (result === 'failed') {
        // 语言包没取到：界面保持原语言，也不把偏好写到服务端。
        toast.error(t('Page resources could not be loaded'))
        return
      }
      if (user) {
        try {
          await api.put('/api/user/self', { language: code })
        } catch {
          // Best-effort persistence; don't block the UI on failure
        }
      }
    },
    [t, user]
  )

  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button variant='ghost' size='icon' className='h-9 w-9 rounded-full'>
          {loadingCode ? (
            <Loader2 className='size-[1.2rem] animate-spin' />
          ) : (
            <Languages className='size-[1.2rem]' />
          )}
          <span className='sr-only'>{t('Change language')}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end'>
        {languages.map((lang) => (
          <DropdownMenuItem
            key={lang.code}
            onClick={() => handleChangeLanguage(lang.code)}
          >
            {lang.label}
            <Check
              size={14}
              className={cn('ms-auto', i18n.language !== lang.code && 'hidden')}
            />
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
