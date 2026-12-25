import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useStatus } from '@/hooks/use-status'
import { Button } from '@/components/ui/button'
import { AuthLayout } from '../auth-layout'
import { TermsFooter } from '../components/terms-footer'
import { SignUpForm } from './components/sign-up-form'

export function SignUp() {
  const { t } = useTranslation()
  const { status } = useStatus()

  // 注册关闭时后端会拒绝任何方式的注册，不再让人白填表单
  if (status?.register_enabled === false) {
    return (
      <AuthLayout>
        <div className='w-full space-y-6'>
          <div className='space-y-2'>
            <h2 className='text-2xl font-semibold tracking-tight'>
              {t('Registration is closed')}
            </h2>
            <p className='text-muted-foreground'>
              {t(
                'New accounts cannot be created right now. If you already have one, sign in.'
              )}
            </p>
          </div>
          <Button asChild>
            <Link to='/sign-in'>{t('Sign in')}</Link>
          </Button>
        </div>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout>
      <div className='w-full space-y-8'>
        <div className='space-y-2'>
          <h2 className='text-center text-2xl font-semibold tracking-tight sm:text-left'>
            {t('Create account')}
          </h2>
          <p className='text-muted-foreground text-center text-sm sm:text-left sm:text-base'>
            {t('Already have an account?')}{' '}
            <Link
              to='/sign-in'
              className='hover:text-primary font-medium underline underline-offset-4'
            >
              {t('Sign in')}
            </Link>
          </p>
        </div>

        <SignUpForm />

        <TermsFooter
          variant='sign-up'
          status={status}
          className='text-center'
        />
      </div>
    </AuthLayout>
  )
}
