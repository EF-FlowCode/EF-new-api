import { Outlet } from '@tanstack/react-router'
import { Main } from '@/components/layout'
import { AppHeader } from '@/components/layout/components/app-header'
import { FormNavigationGuard } from './components/form-navigation-guard'
import { RiskyChangeConfirm } from './components/risky-change-confirm'
import { useHasUnsavedChanges } from './hooks/use-unsaved-changes'

export function SystemSettings() {
  // eflow: 各设置表单把未保存状态登记到统一登记表，这里只挂一个离开确认，
  // 切换分区、跳到别的页面、刷新或关闭标签页都由它拦。
  const hasUnsavedChanges = useHasUnsavedChanges()

  return (
    <>
      <AppHeader />
      <FormNavigationGuard when={hasUnsavedChanges} />
      <RiskyChangeConfirm />

      <Main>
        <div className='min-h-0 flex-1 px-4 pt-6 pb-4'>
          <Outlet />
        </div>
      </Main>
    </>
  )
}
