import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { PageFooterPortal } from '@/components/layout'
import { FormNavigationGuard } from '@/features/system-settings/components/form-navigation-guard'

type SaveBarProps = {
  dirty: boolean
  saving: boolean
  onSave: () => void
  onDiscard: () => void
}

/**
 * eflow: 表单类标签唯一的保存入口，固定在页脚；有改动才能点，
 * 带着改动切标签、离开或刷新页面时先提醒。
 */
export function SaveBar(props: SaveBarProps) {
  const { t } = useTranslation()
  const { dirty, saving } = props

  return (
    <>
      <FormNavigationGuard when={dirty} />
      <PageFooterPortal>
        <div className='mx-auto flex w-full max-w-[1600px] flex-wrap items-center justify-end gap-2'>
          {dirty && (
            <p
              role='status'
              className='text-muted-foreground me-auto min-w-0 text-sm'
            >
              {t('You have unsaved changes')}
            </p>
          )}
          {dirty && (
            <Button
              type='button'
              variant='outline'
              disabled={saving}
              onClick={props.onDiscard}
            >
              {t('Discard changes')}
            </Button>
          )}
          <Button
            type='button'
            disabled={!dirty || saving}
            onClick={props.onSave}
          >
            {saving && <Loader2 className='animate-spin' />}
            {saving ? t('Saving...') : t('Save')}
          </Button>
        </div>
      </PageFooterPortal>
    </>
  )
}
