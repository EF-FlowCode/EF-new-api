import { useEffect, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { riskConfirmStore } from '../utils/risky-options'

/**
 * 高危设置项的二次确认框。挂在系统设置布局里一份即可：保存逻辑（use-update-option）
 * 发现高危改动时在这里弹出，确认后才真正提交，取消则不保存。
 */
export function RiskyChangeConfirm() {
  const { t } = useTranslation()
  const changes = useSyncExternalStore(
    riskConfirmStore.subscribe,
    riskConfirmStore.pending
  )

  useEffect(() => riskConfirmStore.registerHost(), [])

  return (
    <ConfirmDialog
      open={changes !== null}
      onOpenChange={(open) => {
        if (!open) riskConfirmStore.answer(false)
      }}
      title={t('Confirm high-risk changes')}
      desc={
        <div className='space-y-2'>
          <p>{t('These changes take effect as soon as they are saved:')}</p>
          <ul className='list-disc space-y-1 ps-5'>
            {(changes ?? []).map((change) => (
              <li key={`${change.key}:${change.consequence}`}>
                {t(change.consequence)}
              </li>
            ))}
          </ul>
        </div>
      }
      confirmText={t('Confirm and save')}
      destructive
      handleConfirm={() => riskConfirmStore.answer(true)}
    />
  )
}
