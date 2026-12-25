import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { History } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'

type Entry = {
  id: number
  name: string
  actor_id: number
  changed_at: number
  previous: string
  next: string
  restores?: number
}
type Plan = { ready: number[]; skipped: number[] }
type Result<T> = { success: boolean; message?: string; data: T }
function unpack<T>(result: Result<T>) {
  if (!result.success) throw new Error(result.message)
  return result.data
}

function snapshots(item: Entry) {
  const old = JSON.parse(item.previous) ?? {}
  const updated = JSON.parse(item.next) ?? {}
  return Array.from(new Set([...Object.keys(old), ...Object.keys(updated)]))
    .filter((k) => JSON.stringify(old[k]) !== JSON.stringify(updated[k]))
    .map((k) => ({
      key: k,
      old: JSON.stringify(old[k]) ?? '—',
      updated: JSON.stringify(updated[k]) ?? '—',
    }))
}

export function ModelChangeHistory({ kind }: { kind: 'pricing' | 'metadata' }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const [input, setInput] = useState('')
  const [name, setName] = useState('')
  const [cursors, setCursors] = useState<number[]>([])
  const [selected, setSelected] = useState<number[]>([])
  const [plan, setPlan] = useState<Plan>()
  const [pending, setPending] = useState(false)
  const before = cursors.at(-1)
  const path =
    kind === 'pricing' ? '/api/option/changes' : '/api/models/changes'
  const query = useQuery({
    queryKey: ['model-changes', path, name, before],
    queryFn: async () =>
      unpack(
        (await api.get<Result<Entry[]>>(path, { params: { name, before } }))
          .data
      ),
    enabled: open,
    refetchOnWindowFocus: false,
    retry: false,
  })
  const rows = query.data ?? []
  const display = plan ? rows.filter((r) => selected.includes(r.id)) : rows
  function clearSelection() {
    setSelected([])
    setPlan(undefined)
  }
  function close() {
    setOpen(false)
    clearSelection()
    setCursors([])
    setName('')
    setInput('')
  }
  async function review() {
    if (pending) return
    setPending(true)
    try {
      const apply = !!plan
      const result = unpack(
        (
          await api.post<Result<Plan>>(
            path + (apply ? '/restore' : '/preview'),
            { ids: plan?.ready ?? selected, confirmed: apply }
          )
        ).data
      )
      if (!apply) {
        setPlan(result)
        return
      }
      toast.success(
        t('Restored {{restored}} · Skipped {{skipped}}', {
          restored: result.ready.length,
          skipped: selected.length - result.ready.length,
        })
      )
      close()
      for (const key of [
        'model-changes',
        'models',
        'system-options',
        'pricing',
        'vendors',
      ]) {
        void qc.invalidateQueries({ queryKey: [key] })
      }
    } catch (err) {
      toast.error(
        err instanceof Error && err.message
          ? err.message
          : t('Operation failed')
      )
    } finally {
      setPending(false)
    }
  }
  return (
    <>
      <Button
        type='button'
        variant='outline'
        size='sm'
        onClick={() => setOpen(true)}
      >
        <History className='size-4' />
        {t('Change history')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(v) => {
          if (!v && !pending) close()
        }}
      >
        <DialogContent className='flex max-h-[88dvh] flex-col gap-4 sm:max-w-3xl'>
          <DialogHeader>
            <DialogTitle>
              {plan ? t('Preview restore') : t('Change history')}
            </DialogTitle>
            <DialogDescription>
              {plan
                ? t(
                    'Restore the previous values? Records changed since then will be skipped.'
                  )
                : t(
                    'Select records to review before restoring. Search by exact model name.'
                  )}
            </DialogDescription>
          </DialogHeader>
          {!plan && (
            <div className='flex gap-2'>
              <Input
                value={input}
                placeholder={t('Model name')}
                aria-label={t('Model name')}
                disabled={pending}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    setName(input.trim())
                    setCursors([])
                    clearSelection()
                  }
                }}
              />
              <Button
                type='button'
                variant='outline'
                disabled={pending}
                onClick={() => {
                  setName(input.trim())
                  setCursors([])
                  clearSelection()
                }}
              >
                {t('Search')}
              </Button>
            </div>
          )}
          <div className='min-h-0 space-y-2 overflow-y-auto'>
            {query.isLoading ? (
              t('Loading...')
            ) : query.isError ? (
              <Button type='button' onClick={() => void query.refetch()}>
                {t('Refresh')}
              </Button>
            ) : !display.length ? (
              t('No records found')
            ) : null}
            {display.map((item) => (
              <div
                className='space-y-2 rounded-md border p-3 text-sm'
                key={item.id}
              >
                <div className='flex flex-wrap items-center gap-2'>
                  {!plan && (
                    <Checkbox
                      aria-label={item.name + ' #' + item.id}
                      disabled={pending}
                      checked={selected.includes(item.id)}
                      onCheckedChange={(checked) =>
                        setSelected((v) =>
                          checked === true
                            ? [...v, item.id]
                            : v.filter((id) => id !== item.id)
                        )
                      }
                    />
                  )}
                  <strong className='break-all'>{item.name}</strong>
                  <span className='text-muted-foreground text-xs'>
                    #{item.id} · {t('Operator')} #{item.actor_id} ·{' '}
                    {new Date(item.changed_at * 1000).toLocaleString()}
                  </span>
                  {item.restores && (
                    <span className='text-xs'>
                      {t('Restore')} #{item.restores}
                    </span>
                  )}
                  {plan && (
                    <span className='ms-auto font-medium'>
                      {plan.skipped.includes(item.id)
                        ? t('Skipped')
                        : t('Restore')}
                    </span>
                  )}
                </div>
                <dl className='grid gap-1'>
                  {snapshots(item).map((line) => (
                    <div
                      key={line.key}
                      className='grid grid-cols-1 gap-1 break-all md:grid-cols-[8rem_1fr_1fr]'
                    >
                      <dt className='text-muted-foreground'>{line.key}</dt>
                      <dd className='text-muted-foreground'>
                        <span className='sr-only'>{t('Before')}</span>
                        <del>{plan ? line.updated : line.old}</del>
                      </dd>
                      <dd>
                        <span className='sr-only'>{t('After')}</span>
                        {plan ? line.old : line.updated}
                      </dd>
                    </div>
                  ))}
                </dl>
              </div>
            ))}
          </div>
          <DialogFooter className='gap-2'>
            {plan ? (
              <Button
                type='button'
                variant='outline'
                disabled={pending}
                onClick={() => setPlan(undefined)}
              >
                {t('Back')}
              </Button>
            ) : (
              <>
                <Button
                  type='button'
                  variant='outline'
                  disabled={pending || !cursors.length}
                  onClick={() => {
                    setCursors((v) => v.slice(0, -1))
                    clearSelection()
                  }}
                >
                  {t('Previous')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  disabled={pending || rows.length < 50}
                  onClick={() => {
                    setCursors((v) => [...v, rows[rows.length - 1].id])
                    clearSelection()
                  }}
                >
                  {t('Next')}
                </Button>
              </>
            )}
            <Button
              type='button'
              disabled={
                pending ||
                query.isFetching ||
                query.isError ||
                !(plan?.ready.length ?? selected.length)
              }
              onClick={() => void review()}
            >
              {plan ? t('Confirm restore') : t('Preview restore')} (
              {plan?.ready.length ?? selected.length})
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
