import { EditInvitationCodeDrawer } from './edit-invitation-code-drawer'
import { InvitationCodeDeleteDialog } from './invitation-code-delete-dialog'
import { InvitationCodesClearInvalidDialog } from './invitation-codes-clear-invalid-dialog'
import { useInvitationCodes } from './invitation-codes-provider'
import { UsagesDialog } from './usages-dialog'

export function InvitationCodesDialogs() {
  const { open, setOpen, currentRow, refresh } = useInvitationCodes()
  const close = () => setOpen(null)
  const closeOnDismiss = (isOpen: boolean) => {
    if (!isOpen) close()
  }
  const refreshList = () => void refresh()

  return (
    <>
      <EditInvitationCodeDrawer
        open={open === 'create' || open === 'update'}
        onOpenChange={closeOnDismiss}
        // 「新建」入口会先清空 currentRow，所以抽屉收起的动画期间标题不会从编辑跳成新建
        editingId={open === 'create' ? null : (currentRow?.id ?? null)}
        onSaved={refreshList}
      />
      <UsagesDialog
        open={open === 'usages'}
        onOpenChange={closeOnDismiss}
        record={currentRow}
      />
      <InvitationCodeDeleteDialog
        open={open === 'delete'}
        record={currentRow}
        onClose={close}
        onDeleted={refreshList}
      />
      <InvitationCodesClearInvalidDialog
        open={open === 'clear-invalid'}
        onClose={close}
        onCleared={refreshList}
      />
    </>
  )
}
