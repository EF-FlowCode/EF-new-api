import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { api } from '@/lib/api'
import type {
  CatalogDocument,
  CatalogModel,
  CatalogMode,
  CatalogProfile,
  CatalogProvider,
  CatalogSpecs,
} from '@/lib/model-catalog'
import { ModelIcon } from '@/lib/model-icon'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'

type Audit = { models: CatalogModel[] }
type Preview = Record<string, { before: CatalogModel; after: CatalogModel }>
const fieldLabels = {
  brand: 'Brand',
  description: 'Description',
  tags: 'Tags',
  icon: 'Icon',
  specs: 'Specifications',
}
const modeLabels = {
  auto: 'Automatic inheritance',
  locked: 'Keep manual value',
  hidden: 'Do not display',
}

async function request<T>(
  method: 'get' | 'put' | 'post',
  path: string,
  body?: unknown
): Promise<T> {
  const response =
    method === 'get' ? await api.get(path) : await api[method](path, body)
  if (!response.data.success)
    throw new Error(response.data.message || 'Request failed')
  return response.data.data as T
}

export function ModelCatalogManager() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const audit = useQuery({
    queryKey: ['catalog-audit', userId],
    queryFn: () => request<Audit>('get', '/api/models/catalog/audit'),
    refetchInterval: 60_000,
  })
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [document, setDocument] = useState<CatalogDocument | null>(null)
  const [revision, setRevision] = useState('')
  const [providers, setProviders] = useState<CatalogProvider[]>([])
  const [name, setName] = useState('')
  const [preview, setPreview] = useState<Preview | null>(null)
  const [rule, setRule] = useState<CatalogProvider>({
    id: '',
    name: '',
    label: '',
    icon: '',
    pattern: '',
    priority: 2000,
  })
  const profile = document?.profiles[name] ?? {}
  const current = audit.data?.models.find((item) => item.model_name === name)
  const issues = audit.data?.models.filter((item) => item.issues?.length) ?? []

  const run = async (action: () => Promise<void>) => {
    setBusy(true)
    try {
      await action()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('Request failed'))
    } finally {
      setBusy(false)
    }
  }
  const edit = (next: CatalogDocument) => {
    setDocument(next)
    setPreview(null)
  }
  const setProfile = (patch: Partial<CatalogProfile>) => {
    if (!document || !name.trim()) return
    edit({
      ...document,
      profiles: { ...document.profiles, [name]: { ...profile, ...patch } },
    })
  }
  const setMode = (field: keyof typeof fieldLabels, mode: CatalogMode) => {
    const patch: Partial<CatalogProfile> = {
      modes: { ...profile.modes, [field]: mode },
    }
    if (mode === 'locked') {
      if (field === 'brand') {
        const provider = [...(document?.providers ?? []), ...providers].find(
          (item) =>
            (item.label === current?.brand || item.name === current?.brand) &&
            (item.vendor_name === current?.vendor_name ||
              item.name === current?.vendor_name)
        )
        if (provider) patch.brand = provider.id
      }
      if (field === 'description' || field === 'tags' || field === 'icon')
        patch[field] = profile[field] ?? current?.[field] ?? ''
      if (field === 'specs')
        patch.specs = profile.specs ??
          current?.specs ?? {
            context: current?.context_window,
            basis: '',
            source_url: '',
            checked_at: new Date().toISOString().slice(0, 10),
          }
    }
    setProfile(patch)
  }
  const inferredMode = (field: keyof typeof fieldLabels): CatalogMode =>
    profile.modes?.[field] ??
    (profile[field] ||
    ['existing', 'manual', 'existing-default'].includes(
      current?.sources?.[field] ?? ''
    )
      ? 'locked'
      : 'auto')
  const updateSpecs = (patch: Partial<CatalogSpecs>) =>
    setProfile({
      specs: {
        basis: '',
        source_url: '',
        checked_at: '',
        ...profile.specs,
        ...patch,
      },
      modes: { ...profile.modes, specs: 'locked' },
    })
  const upload = async (file: File | undefined, target: 'model' | 'rule') => {
    if (!file || !document) return
    if (
      !['image/png', 'image/jpeg'].includes(file.type) ||
      file.size > 256 * 1024
    )
      throw new Error(t('Use a PNG or JPEG image up to 256 KiB'))
    const bytes = await file.arrayBuffer()
    const digest = await crypto.subtle.digest('SHA-256', bytes)
    const id = [...new Uint8Array(digest)]
      .map((byte) => byte.toString(16).padStart(2, '0'))
      .join('')
    const data = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result))
      reader.onerror = reject
      reader.readAsDataURL(file)
    })
    const icon = `/api/model-catalog/assets/${id}`
    const next = { ...document, assets: { ...document.assets, [id]: data } }
    if (target === 'rule') setRule({ ...rule, icon })
    else
      next.profiles = {
        ...document.profiles,
        [name]: {
          ...profile,
          icon,
          modes: { ...profile.modes, icon: 'locked' },
        },
      }
    edit(next)
  }
  const names = [
    ...new Set(
      [
        ...(audit.data?.models.map((model) => model.model_name) ?? []),
        name,
      ].filter(Boolean)
    ),
  ]
  const makePreview = async (candidate: CatalogDocument) => {
    const combined: Preview = {}
    for (let i = 0; i < names.length; i += 500)
      Object.assign(
        combined,
        await request<Preview>('post', '/api/models/catalog/preview', {
          document: candidate,
          models: names.slice(i, i + 500),
        })
      )
    setPreview(combined)
  }
  const openManager = () =>
    run(async () => {
      const result = await request<{
        document: CatalogDocument
        revision: string
        providers: CatalogProvider[]
      }>('get', '/api/models/catalog')
      setDocument(result.document)
      setRevision(result.revision)
      setProviders(result.providers)
      setPreview(null)
      setName(issues[0]?.model_name ?? audit.data?.models[0]?.model_name ?? '')
      setOpen(true)
    })
  const save = () =>
    run(async () => {
      if (!document || !preview) return
      const result = await request<{ revision: string }>(
        'put',
        '/api/models/catalog',
        { document, revision }
      )
      setRevision(result.revision)
      await client.invalidateQueries({ queryKey: ['model-catalog'] })
      await client.invalidateQueries({ queryKey: ['catalog-audit'] })
      await client.invalidateQueries({ queryKey: ['pricing'] })
      toast.success(t('Catalog saved'))
      setPreview(null)
    })

  return (
    <>
      <div className='flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3'>
        <div className='flex flex-wrap items-center gap-2'>
          <span className='text-sm font-medium'>
            {t('Model catalog checks')}
          </span>
          <Badge variant='secondary'>
            {audit.isError
              ? t('Check failed')
              : t('{{count}} models need review', { count: issues.length })}
          </Badge>
        </div>
        <Button
          variant='outline'
          size='sm'
          disabled={busy}
          onClick={openManager}
        >
          {t('Manage model catalog')}
        </Button>
      </div>
      <Dialog
        open={open}
        onOpenChange={(value) => {
          if (!busy) setOpen(value)
        }}
      >
        <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-4xl'>
          <DialogHeader>
            <DialogTitle>{t('Manage model catalog')}</DialogTitle>
            <DialogDescription>
              {t(
                'Resolve display metadata without changing model routing or prices.'
              )}
            </DialogDescription>
          </DialogHeader>
          {document && (
            <fieldset disabled={busy} className='min-w-0 space-y-5'>
              <div className='space-y-2'>
                <Label htmlFor='catalog-model'>{t('Model name')}</Label>
                <Input
                  id='catalog-model'
                  list='catalog-model-names'
                  value={name}
                  onChange={(event) => {
                    setName(event.target.value)
                    setPreview(null)
                  }}
                  placeholder='hy4flash'
                />
                <datalist id='catalog-model-names'>
                  {names.map((model) => (
                    <option key={model} value={model} />
                  ))}
                </datalist>
              </div>
              <div className='flex flex-wrap gap-2'>
                {current?.issues?.map((issue) => (
                  <Badge variant='outline' key={issue}>
                    {t(issue)}
                  </Badge>
                ))}
              </div>
              <div className='space-y-2'>
                <Label htmlFor='catalog-canonical'>
                  {t('Official metadata model')}
                </Label>
                <Input
                  id='catalog-canonical'
                  value={profile.canonical ?? ''}
                  onChange={(event) =>
                    setProfile({ canonical: event.target.value })
                  }
                  placeholder='hy4-flash'
                />
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'This alias only shares model descriptions and specifications.'
                  )}
                </p>
              </div>
              {(['brand', 'description', 'tags', 'icon', 'specs'] as const).map(
                (field) => (
                  <div className='space-y-2 rounded-md border p-3' key={field}>
                    <div className='flex flex-wrap items-center justify-between gap-2'>
                      <Label htmlFor={`catalog-${field}`}>
                        {t(fieldLabels[field])}
                      </Label>
                      <Select
                        disabled={busy}
                        value={inferredMode(field)}
                        onValueChange={(value) =>
                          setMode(field, value as CatalogMode)
                        }
                      >
                        <SelectTrigger
                          className='w-52'
                          aria-label={`${t(fieldLabels[field])} ${t('Mode')}`}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectGroup>
                            {Object.entries(modeLabels).map(
                              ([value, label]) => (
                                <SelectItem key={value} value={value}>
                                  {t(label)}
                                </SelectItem>
                              )
                            )}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    </div>
                    {field === 'brand' && (
                      <Select
                        disabled={busy}
                        value={profile.brand || '__auto'}
                        onValueChange={(value) =>
                          setProfile({
                            brand: value === '__auto' ? '' : value,
                            modes: {
                              ...profile.modes,
                              brand: value === '__auto' ? 'auto' : 'locked',
                            },
                          })
                        }
                      >
                        <SelectTrigger id='catalog-brand'>
                          <SelectValue
                            placeholder={t('Automatic inheritance')}
                          />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectGroup>
                            <SelectItem value='__auto'>
                              {t('Automatic inheritance')}
                            </SelectItem>
                            {[
                              ...providers.filter(
                                (provider) =>
                                  !document.providers.some(
                                    (item) => item.id === provider.id
                                  )
                              ),
                              ...document.providers,
                            ].map((provider) => (
                              <SelectItem value={provider.id} key={provider.id}>
                                {provider.label || provider.name}
                              </SelectItem>
                            ))}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    )}
                    {(field === 'description' ||
                      field === 'tags' ||
                      field === 'icon') && (
                      <Textarea
                        id={`catalog-${field}`}
                        disabled={inferredMode(field) !== 'locked'}
                        value={profile[field] ?? current?.[field] ?? ''}
                        onChange={(event) =>
                          setProfile({
                            [field]: event.target.value,
                            modes: { ...profile.modes, [field]: 'locked' },
                          })
                        }
                        rows={field === 'description' ? 3 : 1}
                      />
                    )}
                    {field === 'icon' && (
                      <div className='flex items-center gap-3'>
                        <Input
                          type='file'
                          accept='image/png,image/jpeg'
                          aria-label={t('Upload model icon')}
                          disabled={!name || busy}
                          onChange={(event) =>
                            void run(() =>
                              upload(event.target.files?.[0], 'model')
                            )
                          }
                        />
                        <ModelIcon
                          assets={document.assets}
                          candidates={
                            profile.icon
                              ? [profile.icon]
                              : (current?.icon_candidates ?? [])
                          }
                          size={28}
                        />
                      </div>
                    )}
                    {field === 'specs' && inferredMode(field) === 'locked' && (
                      <div className='grid gap-3 sm:grid-cols-3'>
                        {(['context', 'input', 'output'] as const).map(
                          (limit) => (
                            <div key={limit} className='space-y-1'>
                              <Label htmlFor={`catalog-limit-${limit}`}>
                                {t(
                                  limit === 'context'
                                    ? 'Context window'
                                    : limit === 'input'
                                      ? 'Maximum input tokens'
                                      : 'Maximum output tokens'
                                )}
                              </Label>
                              <Input
                                id={`catalog-limit-${limit}`}
                                type='number'
                                min={0}
                                value={
                                  profile.specs?.[limit] ??
                                  (limit === 'context'
                                    ? (current?.context_window ?? '')
                                    : '')
                                }
                                onChange={(event) =>
                                  updateSpecs({
                                    [limit]: event.target.value
                                      ? Number(event.target.value)
                                      : undefined,
                                  })
                                }
                              />
                            </div>
                          )
                        )}
                        <div className='space-y-1 sm:col-span-3'>
                          <Label htmlFor='catalog-basis'>
                            {t('Specification basis')}
                          </Label>
                          <Input
                            id='catalog-basis'
                            value={profile.specs?.basis ?? ''}
                            onChange={(event) =>
                              updateSpecs({ basis: event.target.value })
                            }
                            placeholder={t(
                              'For example: official 1024K, converted using 1024 tokens per K'
                            )}
                          />
                        </div>
                        <div className='space-y-1 sm:col-span-2'>
                          <Label htmlFor='catalog-source'>
                            {t('Official source URL')}
                          </Label>
                          <Input
                            id='catalog-source'
                            type='url'
                            value={profile.specs?.source_url ?? ''}
                            onChange={(event) =>
                              updateSpecs({ source_url: event.target.value })
                            }
                          />
                        </div>
                        <div className='space-y-1'>
                          <Label htmlFor='catalog-checked'>
                            {t('Last verified')}
                          </Label>
                          <Input
                            id='catalog-checked'
                            type='date'
                            value={profile.specs?.checked_at ?? ''}
                            onChange={(event) =>
                              updateSpecs({ checked_at: event.target.value })
                            }
                          />
                        </div>
                      </div>
                    )}
                  </div>
                )
              )}
              <details className='rounded-md border p-3'>
                <summary className='cursor-pointer text-sm font-medium'>
                  {t('Brand matching rules')}
                </summary>
                <div className='mt-3 space-y-3'>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Higher priority wins. Preview all affected models before saving.'
                    )}
                  </p>
                  <div className='grid gap-3 sm:grid-cols-2'>
                    {(['id', 'name', 'label', 'pattern', 'icon'] as const).map(
                      (field) => (
                        <div className='space-y-1' key={field}>
                          <Label htmlFor={`catalog-rule-${field}`}>
                            {t(
                              {
                                id: 'Rule ID',
                                name: 'Vendor name',
                                label: 'Brand',
                                pattern: 'Brand match pattern',
                                icon: 'Icon',
                              }[field]
                            )}
                          </Label>
                          <Input
                            id={`catalog-rule-${field}`}
                            value={rule[field] ?? ''}
                            onChange={(event) =>
                              setRule({ ...rule, [field]: event.target.value })
                            }
                          />
                        </div>
                      )
                    )}
                    <div className='space-y-1'>
                      <Label htmlFor='catalog-priority'>{t('Priority')}</Label>
                      <Input
                        id='catalog-priority'
                        type='number'
                        value={rule.priority}
                        onChange={(event) =>
                          setRule({
                            ...rule,
                            priority: Number(event.target.value),
                          })
                        }
                      />
                    </div>
                  </div>
                  <Input
                    type='file'
                    accept='image/png,image/jpeg'
                    aria-label={t('Upload brand icon')}
                    onChange={(event) =>
                      void run(() => upload(event.target.files?.[0], 'rule'))
                    }
                  />
                  <Button
                    variant='outline'
                    disabled={
                      !rule.id || !rule.name || !rule.pattern || !rule.icon
                    }
                    onClick={() =>
                      edit({
                        ...document,
                        providers: [
                          ...document.providers.filter(
                            (item) => item.id !== rule.id
                          ),
                          rule,
                        ],
                      })
                    }
                  >
                    {t('Add or update rule')}
                  </Button>
                  {document.providers.map((provider) => (
                    <div
                      className='flex items-center gap-2 text-sm'
                      key={provider.id}
                    >
                      <span className='min-w-0 flex-1 break-all'>
                        {provider.name} · {provider.pattern}
                      </span>
                      <Button
                        variant='ghost'
                        size='sm'
                        onClick={() => setRule(provider)}
                      >
                        {t('Edit')}
                      </Button>
                      <Button
                        variant='ghost'
                        size='sm'
                        onClick={() =>
                          edit({
                            ...document,
                            providers: document.providers.filter(
                              (item) => item.id !== provider.id
                            ),
                          })
                        }
                      >
                        {t('Remove')}
                      </Button>
                    </div>
                  ))}
                </div>
              </details>
              <div className='flex flex-wrap gap-2'>
                <Button
                  variant='outline'
                  disabled={busy || !name}
                  onClick={() => void run(() => makePreview(document))}
                >
                  {t('Preview changes')}
                </Button>
                <Button
                  variant='outline'
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      const source = await request<{
                        document: CatalogDocument
                      }>('get', '/api/models/catalog/source-preview')
                      const next = {
                        ...document,
                        sources: source.document.sources,
                      }
                      edit(next)
                      await makePreview(next)
                    })
                  }
                >
                  {t('Check metadata source')}
                </Button>
                <Button disabled={busy || !preview} onClick={save}>
                  {t('Save catalog')}
                </Button>
              </div>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Source updates are proposals. Manual and hidden fields stay protected.'
                )}
              </p>
              {preview && (
                <div className='space-y-3 rounded-md border p-3'>
                  <p className='text-sm font-medium'>
                    {t('{{count}} models would change', {
                      count: Object.values(preview).filter(
                        (entry) =>
                          JSON.stringify(entry.before) !==
                          JSON.stringify(entry.after)
                      ).length,
                    })}
                  </p>
                  {preview[name] && (
                    <>
                      <div className='flex items-center gap-3'>
                        <ModelIcon
                          assets={document.assets}
                          candidates={preview[name].after.icon_candidates}
                          size={28}
                        />
                        <span>
                          {preview[name].after.brand ||
                            preview[name].after.vendor_name}
                        </span>
                      </div>
                      <p className='text-sm whitespace-pre-wrap'>
                        {preview[name].after.description}
                      </p>
                      <div className='overflow-x-auto'>
                        <table className='w-full text-left text-xs'>
                          <thead>
                            <tr>
                              <th>{t('Field')}</th>
                              <th>{t('Before')}</th>
                              <th>{t('After')}</th>
                            </tr>
                          </thead>
                          <tbody>
                            {(
                              [
                                'brand',
                                'description',
                                'tags',
                                'icon',
                                'context_window',
                                'specs',
                              ] as const
                            ).map((field) => (
                              <tr key={field} className='border-t align-top'>
                                <th className='p-2'>
                                  {t(
                                    field === 'context_window'
                                      ? 'Context window'
                                      : fieldLabels[field]
                                  )}
                                </th>
                                {(['before', 'after'] as const).map((side) => (
                                  <td
                                    className='max-w-80 p-2 break-words whitespace-pre-wrap'
                                    key={side}
                                  >
                                    {typeof preview[name][side][field] ===
                                    'object'
                                      ? JSON.stringify(
                                          preview[name][side][field]
                                        )
                                      : String(
                                          preview[name][side][field] ?? '—'
                                        )}
                                  </td>
                                ))}
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                      <div className='flex flex-wrap gap-2'>
                        {preview[name].after.issues?.map((issue) => (
                          <Badge variant='outline' key={issue}>
                            {t(issue)}
                          </Badge>
                        ))}
                      </div>
                    </>
                  )}
                  <details>
                    <summary className='text-sm'>
                      {t('Affected models')}
                    </summary>
                    <div className='mt-2 max-h-40 overflow-y-auto text-xs'>
                      {Object.entries(preview)
                        .filter(
                          ([, value]) =>
                            JSON.stringify(value.before) !==
                            JSON.stringify(value.after)
                        )
                        .map(([model]) => (
                          <div key={model}>{model}</div>
                        ))}
                    </div>
                  </details>
                </div>
              )}
            </fieldset>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
