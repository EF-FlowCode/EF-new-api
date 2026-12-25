import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useSystemConfig } from '@/hooks/use-system-config'
import { Skeleton } from '@/components/ui/skeleton'
import { LanguageSwitcher } from '@/components/language-switcher'
import { ProjectAttribution } from '@/components/layout/components/footer'
import { ThemeSwitch } from '@/components/theme-switch'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()

  return (
    <div className='grid min-h-svh max-w-none grid-rows-[auto_1fr_auto]'>
      <header className='flex items-center justify-between gap-3 px-4 pt-4 sm:px-8 sm:pt-6'>
        <Link
          to='/'
          className='flex min-w-0 items-center gap-2 transition-opacity hover:opacity-80'
        >
          <div className='relative h-8 w-8 shrink-0'>
            {loading ? (
              <Skeleton className='absolute inset-0 rounded-full' />
            ) : (
              <img
                src={logo}
                alt={t('Logo')}
                className='h-8 w-8 rounded-full object-cover'
              />
            )}
          </div>
          {loading ? (
            <Skeleton className='h-6 w-24' />
          ) : (
            <h1 className='min-w-0 text-xl font-medium wrap-anywhere'>
              {systemName}
            </h1>
          )}
        </Link>
        <div className='flex shrink-0 items-center'>
          <LanguageSwitcher />
          <ThemeSwitch />
        </div>
      </header>
      <div className='flex w-full min-w-0 items-center'>
        <div className='mx-auto flex w-full flex-col justify-center space-y-2 px-4 py-8 sm:w-[480px] sm:p-8'>
          {children}
        </div>
      </div>
      <footer className='px-4 pb-4 sm:px-8 sm:pb-6'>
        <ProjectAttribution currentYear={new Date().getFullYear()} />
      </footer>
    </div>
  )
}
