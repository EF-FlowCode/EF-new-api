import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Loader2, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { formatTimestampToDate } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { EditorSheet } from '@/components/editor-sheet'
import { InlineError } from '@/components/inline-error'
import {
  SecureVerificationDialog,
  useSecureVerification,
  type SecurityProof,
} from '@/features/auth/secure-verification'
import { SettingsSection } from '@/features/profile/components/settings-section'
import { FormNavigationGuard } from '@/features/system-settings/components/form-navigation-guard'
import {
  createAccessToken,
  deleteAccessToken,
  getAccessTokenCatalog,
  listAccessTokens,
  revokeLegacyAccessToken,
  updateAccessToken,
} from '../api'
import type { AccessTokenItem, LegacyAccessToken } from '../types'
import { PermissionPicker } from './permission-picker'

const DAY = 24 * 60 * 60
const EXPIRY_OPTIONS = [
  { value: '7', labelKey: '7 days' },
  { value: '30', labelKey: '30 days' },
  { value: '90', labelKey: '90 days' },
  { value: '365', labelKey: '1 year' },
  { value: 'never', labelKey: 'Never expires' },
] as const

function sameScopes(a: string[], b: string[]) {
  return a.length === b.length && [...a].sort().join() === [...b].sort().join()
}

type Editor =
  | { mode: 'create'; name: string; expiry: string; scopes: string[] }
  | { mode: 'edit'; token: AccessTokenItem; name: string; scopes: string[] }

type RevokeTarget =
  | { kind: 'token'; token: AccessTokenItem }
  | { kind: 'legacy' }

function hasEditorChanges(editor: Editor): boolean {
  if (editor.mode === 'create') {
    return editor.name.trim() !== '' || editor.scopes.length > 0
  }
  return (
    editor.name !== editor.token.name ||
    !sameScopes(editor.scopes, editor.token.scopes)
  )
}

/**
 * Lists, creates, edits and revokes scoped access tokens. Creating, changing
 * permissions and revoking each need a single-use proof for that exact change.
 */
export function AccessTokensPanel() {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const verification = useSecureVerification()
  const [editor, setEditor] = useState<Editor | null>(null)
  const [discardOpen, setDiscardOpen] = useState(false)
  const [created, setCreated] = useState<string | null>(null)
  const [revokeTarget, setRevokeTarget] = useState<RevokeTarget | null>(null)
  const [busy, setBusy] = useState(false)

  const tokens = useQuery({
    queryKey: ['access-tokens', userId],
    queryFn: listAccessTokens,
    meta: { handlesServerError: true },
    retry: false,
  })
  const catalogQuery = useQuery({
    queryKey: ['access-token-catalog', userId],
    queryFn: getAccessTokenCatalog,
    meta: { handlesServerError: true },
    retry: false,
  })
  const list = tokens.data
  const catalog = catalogQuery.data
  const refresh = () => void tokens.refetch()

  const runVerified = async (
    operation: { scope: string; context: Record<string, unknown> },
    call: (proof?: SecurityProof) => Promise<void>,
    description: string
  ) => {
    setBusy(true)
    try {
      await verification.startVerification(call, { operation, description })
    } catch (error) {
      toast.error(getRequestErrorMessage(error, t('Operation failed')))
    } finally {
      setBusy(false)
    }
  }

  const submitEditor = async () => {
    if (!editor) return
    const name = editor.name.trim()
    if (!name || name.length > 64) {
      toast.error(t('Access token name must be 1 to 64 characters.'))
      return
    }
    if (editor.scopes.length === 0) {
      toast.error(t('Select at least one valid permission.'))
      return
    }
    const scopes = [...new Set(editor.scopes)].sort()

    if (editor.mode === 'create') {
      const expiresAt =
        editor.expiry === 'never'
          ? 0
          : Math.floor(Date.now() / 1000) + Number(editor.expiry) * DAY
      await runVerified(
        {
          scope: 'access_token.generate',
          context: { scopes, expires_at: expiresAt },
        },
        async (proof) => {
          const result = await createAccessToken(
            { name, scopes, expires_at: expiresAt },
            proof?.proof_token
          )
          setCreated(result.token)
          setEditor(null)
          refresh()
        },
        t('Confirm your identity before creating an access token.')
      )
      return
    }

    const token = editor.token
    if (sameScopes(scopes, token.scopes)) {
      setBusy(true)
      try {
        await updateAccessToken(token.id, { name })
        toast.success(t('Access token updated'))
        setEditor(null)
        refresh()
      } catch (error) {
        toast.error(
          getRequestErrorMessage(error, t('Failed to update access token'))
        )
      } finally {
        setBusy(false)
      }
      return
    }
    await runVerified(
      { scope: 'access_token.update', context: { token_id: token.id, scopes } },
      async (proof) => {
        await updateAccessToken(token.id, { name, scopes }, proof?.proof_token)
        toast.success(t('Access token updated'))
        setEditor(null)
        refresh()
      },
      t('Confirm your identity before changing this token’s permissions.')
    )
  }

  const confirmRevoke = async () => {
    const target = revokeTarget
    setRevokeTarget(null)
    if (!target) return
    await runVerified(
      target.kind === 'legacy'
        ? { scope: 'access_token.revoke', context: { legacy: true } }
        : {
            scope: 'access_token.revoke',
            context: { token_id: target.token.id },
          },
      async (proof) => {
        if (target.kind === 'legacy') {
          await revokeLegacyAccessToken(proof?.proof_token)
        } else {
          await deleteAccessToken(target.token.id, proof?.proof_token)
        }
        toast.success(t('Access token revoked'))
        refresh()
      },
      t('Confirm your identity before revoking this access token.')
    )
  }

  const closeEditor = () => {
    if (busy || !editor) return
    if (hasEditorChanges(editor)) setDiscardOpen(true)
    else setEditor(null)
  }

  const atLimit = !!catalog && !!list && list.items.length >= catalog.max_tokens

  return (
    <>
      <SettingsSection
        title={t('Access tokens')}
        description={t(
          'Access tokens let scripts and tools call the console API with only the permissions you grant. Send them as "Authorization: Bearer nap_…".'
        )}
        action={
          <Button
            size='sm'
            disabled={busy || atLimit || !catalog || !list}
            onClick={() =>
              setEditor({
                mode: 'create',
                name: '',
                expiry: String(catalog?.default_expiry_days ?? 30),
                scopes: [],
              })
            }
          >
            <Plus />
            {atLimit ? t('Token limit reached') : t('New access token')}
          </Button>
        }
        contentClassName='space-y-4'
      >
        {catalogQuery.isError && !catalog && (
          <InlineError
            message={t('Failed to load access token permissions')}
            onRetry={() => void catalogQuery.refetch()}
            retrying={catalogQuery.isFetching}
          />
        )}
        {tokens.isError && (
          <InlineError
            message={t('Failed to load access tokens')}
            onRetry={refresh}
            retrying={tokens.isFetching}
          />
        )}
        {tokens.isPending && <Skeleton className='h-32 w-full' />}

        {list?.legacy && (
          <LegacyTokenNotice
            token={list.legacy}
            disabled={busy}
            onRevoke={() => setRevokeTarget({ kind: 'legacy' })}
          />
        )}
        {list && list.items.length === 0 && (
          <div className='py-6 text-center'>
            <p className='text-sm font-medium'>{t('No access tokens yet')}</p>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t('Create scoped tokens for scripts and automation')}
            </p>
          </div>
        )}
        {list && list.items.length > 0 && (
          <ul className='divide-y rounded-md border'>
            {list.items.map((token) => (
              <TokenRow
                key={token.id}
                token={token}
                loadedAt={tokens.dataUpdatedAt}
                busy={busy}
                canEdit={!!catalog}
                onEdit={() =>
                  setEditor({
                    mode: 'edit',
                    token,
                    name: token.name,
                    scopes: token.scopes,
                  })
                }
                onRevoke={() => setRevokeTarget({ kind: 'token', token })}
              />
            ))}
          </ul>
        )}
      </SettingsSection>

      <EditorSheet
        open={editor !== null}
        onOpenChange={(next) => !next && closeEditor()}
        title={
          editor?.mode === 'edit'
            ? t('Edit access token')
            : t('New access token')
        }
        footer={
          <>
            <Button
              type='button'
              variant='outline'
              disabled={busy}
              onClick={closeEditor}
            >
              {t('Cancel')}
            </Button>
            <Button type='button' disabled={busy} onClick={submitEditor}>
              {busy && <Loader2 className='animate-spin' />}
              {editor?.mode === 'edit' ? t('Save') : t('Create')}
            </Button>
          </>
        }
      >
        {editor && (
          <div className='space-y-5'>
            <div className='space-y-2'>
              <Label htmlFor='access-token-name'>{t('Name')}</Label>
              <Input
                id='access-token-name'
                value={editor.name}
                maxLength={64}
                disabled={busy}
                onChange={(e) => setEditor({ ...editor, name: e.target.value })}
                placeholder={t('e.g. admin-api')}
              />
            </div>
            {editor.mode === 'create' && (
              <div className='space-y-2'>
                <Label htmlFor='access-token-expiry'>{t('Expires')}</Label>
                <Select
                  value={editor.expiry}
                  disabled={busy}
                  onValueChange={(expiry) => setEditor({ ...editor, expiry })}
                >
                  <SelectTrigger
                    id='access-token-expiry'
                    className='w-full sm:w-56'
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {EXPIRY_OPTIONS.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {t(option.labelKey)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {editor.expiry === 'never' && (
                  <p className='text-destructive text-xs'>
                    {t(
                      'A token that never expires keeps working until you revoke it. Use it only for trusted automation.'
                    )}
                  </p>
                )}
              </div>
            )}
            <div className='space-y-2'>
              <p className='text-sm font-medium'>{t('Permissions')}</p>
              {catalog && (
                <PermissionPicker
                  groups={catalog.groups}
                  value={editor.scopes}
                  disabled={busy}
                  onChange={(scopes) => setEditor({ ...editor, scopes })}
                />
              )}
            </div>
          </div>
        )}
      </EditorSheet>

      <FormNavigationGuard when={editor !== null && hasEditorChanges(editor)} />
      <CreatedTokenDialog token={created} onClose={() => setCreated(null)} />

      <ConfirmDialog
        open={discardOpen}
        onOpenChange={setDiscardOpen}
        title={t('Unsaved changes')}
        desc={t('You have unsaved changes. Are you sure you want to leave?')}
        confirmText={t('Leave')}
        cancelBtnText={t('Stay')}
        destructive
        handleConfirm={() => {
          setDiscardOpen(false)
          setEditor(null)
        }}
      />
      <ConfirmDialog
        open={revokeTarget !== null}
        onOpenChange={(next) => !next && setRevokeTarget(null)}
        title={t('Revoke access token?')}
        desc={
          <>
            {revokeTarget?.kind === 'token' && (
              <strong className='text-foreground block wrap-anywhere'>
                {revokeTarget.token.name}
              </strong>
            )}
            {t(
              'Anything using this token stops working immediately. This cannot be undone.'
            )}
          </>
        }
        confirmText={t('Revoke')}
        destructive
        handleConfirm={confirmRevoke}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}

function TokenRow(props: {
  token: AccessTokenItem
  /** 列表读取时间（毫秒），用来判断是否过期 */
  loadedAt: number
  busy: boolean
  canEdit: boolean
  onEdit: () => void
  onRevoke: () => void
}) {
  const { t } = useTranslation()
  const { token } = props
  const expired =
    token.expires_at > 0 && token.expires_at * 1000 <= props.loadedAt

  return (
    <li className='flex flex-wrap items-center justify-between gap-x-4 gap-y-3 p-3 sm:px-4'>
      <div className='min-w-0 flex-[1_1_16rem] space-y-1'>
        <div className='flex flex-wrap items-center gap-x-2 gap-y-1 text-sm font-medium'>
          <span className='min-w-0 wrap-anywhere'>{token.name}</span>
          <span className='text-muted-foreground font-mono text-xs'>
            nap_…{token.token_hint}
          </span>
          {expired && <Badge variant='destructive'>{t('Expired')}</Badge>}
        </div>
        <p className='text-muted-foreground text-xs'>
          {t('{{count}} permissions', { count: token.scopes.length })} ·{' '}
          {token.expires_at === 0
            ? t('Never expires')
            : t('Expires {{date}}', {
                date: formatTimestampToDate(token.expires_at),
              })}
        </p>
        <p className='text-muted-foreground text-xs wrap-anywhere'>
          {t('Last used')}: {formatTimestampToDate(token.last_used_at)}{' '}
          {token.last_used_ip}
        </p>
      </div>
      <div className='flex shrink-0 gap-2'>
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={props.busy || !props.canEdit}
          onClick={props.onEdit}
        >
          <Pencil />
          {t('Edit')}
        </Button>
        <Button
          type='button'
          size='sm'
          variant='outline'
          className='text-destructive'
          disabled={props.busy}
          onClick={props.onRevoke}
        >
          <Trash2 />
          {t('Revoke')}
        </Button>
      </div>
    </li>
  )
}

function LegacyTokenNotice(props: {
  token: LegacyAccessToken
  disabled: boolean
  onRevoke: () => void
}) {
  const { t } = useTranslation()
  const { token } = props
  return (
    <div className='border-destructive/40 bg-destructive/5 flex flex-wrap items-center justify-between gap-x-4 gap-y-3 rounded-md border p-3 sm:px-4'>
      <div className='min-w-0 flex-[1_1_16rem] space-y-1'>
        <p className='text-sm font-medium'>
          {t('Legacy system access token')}{' '}
          <span className='text-muted-foreground font-mono text-xs'>
            …{token.token_hint}
          </span>
        </p>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Stops working on {{date}}. Create a scoped token to replace it.',
            { date: formatTimestampToDate(token.retire_at) }
          )}
        </p>
        <p className='text-muted-foreground text-xs wrap-anywhere'>
          {t('Last used')}:{' '}
          {formatTimestampToDate(token.last_used_at ?? undefined)}{' '}
          {token.last_used_ip}
        </p>
      </div>
      <Button
        type='button'
        size='sm'
        variant='outline'
        className='text-destructive'
        disabled={props.disabled}
        onClick={props.onRevoke}
      >
        <Trash2 />
        {t('Revoke')}
      </Button>
    </div>
  )
}

/** 明文只显示这一次：点外面或按 Esc 不关闭，避免没复制就丢掉。 */
function CreatedTokenDialog(props: {
  token: string | null
  onClose: () => void
}) {
  const { t } = useTranslation()
  return (
    <Dialog
      open={props.token !== null}
      onOpenChange={(next) => !next && props.onClose()}
    >
      <DialogContent
        className='sm:max-w-lg'
        showCloseButton={false}
        onInteractOutside={(event) => event.preventDefault()}
        onEscapeKeyDown={(event) => event.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>{t('Access token created')}</DialogTitle>
          <DialogDescription>
            {t(
              "Save this token now. You won't be able to view it again after closing this dialog."
            )}
          </DialogDescription>
        </DialogHeader>
        <div className='bg-muted/40 flex items-center gap-2 rounded-md border py-2 ps-3 pe-2'>
          <code className='min-w-0 flex-1 font-mono text-sm break-all'>
            {props.token}
          </code>
          <CopyButton
            value={props.token ?? ''}
            variant='outline'
            tooltip={t('Copy token')}
            aria-label={t('Copy token')}
          />
        </div>
        <DialogFooter>
          <Button type='button' onClick={props.onClose}>
            {t('Done')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
