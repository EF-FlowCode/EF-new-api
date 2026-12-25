import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@/components/ui/dialog'
import { sub2Channel } from '../api'
import { CHANNEL_TYPES } from '../constants'
import { channelsQueryKeys } from '../lib'
import type { ChannelRoute, ChannelRouting } from '../lib/channel-routing'
import type { Channel } from '../types'

type Preview = {
  version: string
  routing: ChannelRouting
  snapshot?: {
    id: number
    before: string
    available: boolean
    time: number
    actor: number
    type: number
  }
}
type Proof = { expires: number; signature: string }
const chat = '/v1/chat/completions',
  messages = '/v1/messages',
  responses = '/v1/responses'
const label: Record<string, string> = {
  [chat]: 'Chat Completions',
  [messages]: 'Claude Messages',
  [responses]: 'Responses',
  '/v1/responses/compact': 'Responses Compact',
  '/v1beta/models/{model}:generateContent': 'Gemini',
}
const conversions: Record<string, Record<string, string>> = {
  [chat]: {
    [messages]: 'openai_chat_completions_to_anthropic_messages',
    [responses]: 'openai_chat_completions_to_openai_responses',
  },
  [responses]: {
    [chat]: 'openai_responses_to_openai_chat_completions',
    [messages]: 'openai_responses_to_claude_messages',
  },
  [messages]: { [chat]: 'anthropic_messages_to_openai_chat_completions' },
}
const typeName = (id: number) =>
  CHANNEL_TYPES[id as keyof typeof CHANNEL_TYPES] ?? id
type Props = { channel: Channel; close: () => void }

export function Sub2Dialog({ channel, close }: Props) {
  const { t } = useTranslation()
  const q = useQuery({
    queryKey: ['sub2-preview', channel.id],
    queryFn: () => sub2Channel<Preview>(channel.id, { action: 'preview' }),
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
  })
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
    >
      {/* Portal clicks still bubble to the channel row in the React tree. */}
      <DialogContent
        className='max-h-[90vh] overflow-y-auto sm:max-w-2xl'
        onClick={(event) => event.stopPropagation()}
      >
        <DialogHeader>
          <DialogTitle>
            #{channel.id} · {channel.name} · {typeName(channel.type)}{' '}
            {channel.type !== 59 && '→ Sub2API'}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Preview is free. Tests use the channel key and may incur charges. Only the listed endpoints will remain available.'
            )}
          </DialogDescription>
        </DialogHeader>
        {q.isPending ? (
          <p>{t('Loading...')}</p>
        ) : q.error ? (
          <p role='alert'>
            {t('Operation failed')} · {q.error.message}
          </p>
        ) : (
          <Editor
            key={q.data.version}
            channel={channel}
            close={close}
            preview={q.data}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function Editor({ channel, close, preview }: Props & { preview: Preview }) {
  const { t } = useTranslation(),
    client = useQueryClient()
  const choices = channel.models
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)
  const [routes, setRoutes] = useState<ChannelRoute[]>(
    preview.routing.routes ?? []
  )
  const [models, setModels] = useState<Record<string, string>>(() =>
    Object.fromEntries(Object.keys(label).map((p) => [p, choices[0] ?? '']))
  )
  const [proofs, setProofs] = useState<Record<string, Proof>>({})
  const [approved, setApproved] = useState<string[]>([])
  const [busy, setBusy] = useState('')
  const [failure, setFailure] = useState('')
  const [confirm, setConfirm] = useState('')
  const snapshot = preview.snapshot
  const editable = channel.type === 59
  const active = routes.filter((r) => r.incoming_path !== '/v1/models')
  const canSave =
    active.length > 0 &&
    active.every(
      (r) =>
        proofs[r.incoming_path] &&
        (r.incoming_path === r.upstream_path ||
          approved.includes(r.incoming_path))
    )
  function clearProof(path: string) {
    setProofs((prev) => {
      if (!prev[path]) return prev
      const next = { ...prev }
      delete next[path]
      return next
    })
  }
  function setRoute(p: string, target: string) {
    const other = routes.filter((r) => r.incoming_path !== p)
    if (target)
      other.push({
        mode: 'proxy',
        incoming_path: p,
        upstream_path: target,
        converter: target === p ? 'none' : conversions[p][target],
      })
    setRoutes(other)
    setProofs({})
    setApproved([])
    setFailure('')
  }
  async function run(action: string, path = '') {
    setBusy(path || action)
    setFailure('')
    const body = {
      action,
      path,
      models,
      version: preview.version,
      routing: editable ? { default: 'reject', routes } : undefined,
      proofs,
      conversions: approved,
      confirm: !!confirm,
      restore: snapshot?.id,
    }
    try {
      if (action === 'test') {
        const receipt = await sub2Channel<Proof>(channel.id, body)
        setProofs((prev) => ({ ...prev, [path]: receipt }))
      } else {
        await sub2Channel(channel.id, body)
        await client.invalidateQueries({ queryKey: channelsQueryKeys.lists() })
        toast.success(t('Success'))
        close()
      }
    } catch (err) {
      const stale = err instanceof Error && err.message === 'stale'
      if (action === 'test' && !stale) clearProof(path)
      else setProofs({})
      setFailure(
        stale
          ? t('Configuration changed. Refresh the preview.')
          : t('Operation failed') + ' · ' + (label[path] ?? action)
      )
    } finally {
      setBusy('')
      setConfirm('')
    }
  }
  return (
    <>
      <p className='text-muted-foreground text-sm'>
        {t('Test each enabled endpoint. Results expire in 15 minutes.')}
      </p>
      <fieldset
        disabled={!!busy || !!confirm}
        className='divide-y rounded-md border px-3'
      >
        {Object.entries(label).map(([p, title]) => {
          const route = routes.find((r) => r.incoming_path === p)
          if (!editable && !route) return null
          return (
            <div key={p} className='space-y-2 py-3 text-sm'>
              <div className='flex items-center justify-between gap-2'>
                <strong>{title}</strong>
                {editable ? (
                  <select
                    aria-label={title}
                    className='bg-background rounded border p-1'
                    value={route?.upstream_path ?? ''}
                    onChange={(e) => setRoute(p, e.target.value)}
                  >
                    <option value=''>{t('Disabled')}</option>
                    {[p, ...Object.keys(conversions[p] ?? {})].map((target) => (
                      <option key={target} value={target}>
                        → {label[target]}
                      </option>
                    ))}
                  </select>
                ) : (
                  <span>→ {label[route?.upstream_path ?? '']}</span>
                )}
              </div>
              {route && (
                <>
                  {route.upstream_path !== p && (
                    <label className='flex items-center gap-2'>
                      <input
                        type='checkbox'
                        checked={approved.includes(p)}
                        onChange={(e) =>
                          setApproved(
                            e.target.checked
                              ? [...approved, p]
                              : approved.filter((x) => x !== p)
                          )
                        }
                      />
                      {t('Allow this conversion')}
                    </label>
                  )}
                  <div className='flex gap-2'>
                    <select
                      aria-label={title + ' ' + t('Model')}
                      className='bg-background min-w-0 flex-1 rounded border p-1'
                      value={models[p]}
                      onChange={(e) => {
                        setModels({ ...models, [p]: e.target.value })
                        clearProof(p)
                        setFailure('')
                      }}
                    >
                      {choices.map((m) => (
                        <option key={m}>{m}</option>
                      ))}
                    </select>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={!models[p]}
                      onClick={() => void run('test', p)}
                    >
                      {busy === p
                        ? t('Testing...')
                        : proofs[p]
                          ? '✓ ' + t('Success')
                          : t('Channel test')}
                    </Button>
                  </div>
                </>
              )}
            </div>
          )
        })}
      </fieldset>
      {snapshot && (
        <div className='bg-muted rounded p-3 text-sm'>
          <div>
            {t('Restore')} · {typeName(snapshot.type)} · {t('Operator')} #
            {snapshot.actor} · {new Date(snapshot.time * 1000).toLocaleString()}
          </div>
          {snapshot.before && (
            <details>
              <summary>{t('Preview')}</summary>
              <pre className='max-h-32 overflow-auto text-xs'>
                {JSON.stringify(JSON.parse(snapshot.before), null, 2)}
              </pre>
            </details>
          )}
          {!snapshot.available && (
            <p>{t('Configuration changed. Refresh the preview.')}</p>
          )}
        </div>
      )}
      {failure && (
        <p role='alert' className='text-destructive'>
          {failure}
        </p>
      )}
      {confirm && (
        <p>
          {confirm === 'apply'
            ? t('Confirm the protocol changes for this channel?')
            : t('Restore the previous channel configuration?')}
        </p>
      )}
      <DialogFooter>
        {confirm ? (
          <>
            <Button
              variant='outline'
              disabled={!!busy}
              onClick={() => setConfirm('')}
            >
              {t('Cancel')}
            </Button>
            <Button disabled={!!busy} onClick={() => void run(confirm)}>
              {t('Confirm')}
            </Button>
          </>
        ) : (
          <>
            {snapshot && (
              <Button
                variant='outline'
                disabled={!snapshot.available || !!busy}
                onClick={() => setConfirm('restore')}
              >
                {t('Restore')}
              </Button>
            )}
            <Button
              disabled={!canSave || !!busy}
              onClick={() => setConfirm('apply')}
            >
              {t('Save changes')}
            </Button>
          </>
        )}
      </DialogFooter>
    </>
  )
}
