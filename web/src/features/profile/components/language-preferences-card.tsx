import { useEffect, useMemo, useState } from 'react'
import { switchLanguage } from '@/i18n/lazy-locale'
import i18next from 'i18next'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { updateUserLanguage } from '../api'
import { parseUserSettings } from '../lib'
import type { UserProfile } from '../types'
import { SettingsSection } from './settings-section'

const LANGUAGE_OPTIONS = [
  { value: 'zh', label: '简体中文' },
  { value: 'en', label: 'English' },
  { value: 'fr', label: 'Français' },
  { value: 'ru', label: 'Русский' },
  { value: 'ja', label: '日本語' },
  { value: 'vi', label: 'Tiếng Việt' },
] as const

function normalizeLanguage(value?: string | null): string {
  if (!value) return 'en'
  const normalized = value.trim().replace(/_/g, '-').toLowerCase()
  if (normalized.startsWith('zh')) return 'zh'
  return LANGUAGE_OPTIONS.some((lang) => lang.value === normalized)
    ? normalized
    : 'en'
}

type LanguagePreferencesCardProps = {
  profile: UserProfile
  /** 只更新本地资料里的语言，不重新读取，避免冲掉同页未保存的改动 */
  onSaved: (language: string) => void
}

export function LanguagePreferencesCard(props: LanguagePreferencesCardProps) {
  const { t, i18n } = useTranslation()
  const [saving, setSaving] = useState(false)

  const savedLanguage = useMemo(() => {
    const settings = parseUserSettings(props.profile.setting)
    return normalizeLanguage(settings.language || i18n.language)
  }, [props.profile.setting, i18n.language])

  const [currentLanguage, setCurrentLanguage] = useState(savedLanguage)

  useEffect(() => {
    setCurrentLanguage(savedLanguage)
  }, [savedLanguage])

  const handleLanguageChange = async (language: string) => {
    const nextLanguage = normalizeLanguage(language)
    if (nextLanguage === currentLanguage) return

    const previousLanguage = currentLanguage
    setCurrentLanguage(nextLanguage)
    setSaving(true)
    // eflow: 非英文语言包按需下载。没取到（或等待期间在别处切了语言）就不保存偏好，下拉框回到原值。
    const result = await switchLanguage(i18next, nextLanguage)
    if (result !== 'switched') {
      setCurrentLanguage(previousLanguage)
      setSaving(false)
      if (result === 'failed') {
        toast.error(t('Page resources could not be loaded'))
      }
      return
    }

    try {
      const response = await updateUserLanguage(nextLanguage)
      if (!response.success) {
        throw new Error(response.message || t('Failed to update settings'))
      }

      const { user, setUser } = useAuthStore.getState().auth
      if (user) {
        const existingSetting =
          typeof user.setting === 'string'
            ? parseUserSettings(user.setting)
            : (user.setting ?? {})
        setUser({
          ...user,
          setting: JSON.stringify({
            ...existingSetting,
            language: nextLanguage,
          }),
        })
      }

      props.onSaved(nextLanguage)
      toast.success(i18next.t('Language preference saved'))
    } catch (_error) {
      setCurrentLanguage(previousLanguage)
      await i18n.changeLanguage(previousLanguage)
      toast.error(i18next.t('Failed to update settings'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <SettingsSection
      title={t('Interface Language')}
      description={t(
        'Takes effect immediately, syncs across your devices, and also applies to API error messages.'
      )}
    >
      <div className='flex items-center gap-2'>
        <Select
          value={currentLanguage}
          onValueChange={handleLanguageChange}
          disabled={saving}
        >
          <SelectTrigger
            className='w-full sm:w-56'
            aria-label={t('Interface Language')}
          >
            <SelectValue placeholder={t('Select language')} />
          </SelectTrigger>
          <SelectContent>
            {LANGUAGE_OPTIONS.map((language) => (
              <SelectItem key={language.value} value={language.value}>
                {language.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {saving && (
          <Loader2 className='text-muted-foreground size-4 animate-spin' />
        )}
      </div>
    </SettingsSection>
  )
}
