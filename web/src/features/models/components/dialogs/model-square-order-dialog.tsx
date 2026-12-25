import { useState, type ReactNode } from 'react'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { ArrowDown, ArrowUp, GripVertical, X } from 'lucide-react'
import { Reorder, useDragControls } from 'motion/react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatCompactNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { compareModelUsage } from '@/features/pricing/lib/filters'
import { updateSystemOptionsBulk } from '@/features/system-settings/api'
import {
  getOptionValue,
  useSystemOptions,
} from '@/features/system-settings/hooks/use-system-options'
import type { UpdateOptionRequest } from '@/features/system-settings/types'
import { getModelSquareUsage } from '../../api'
import { modelsQueryKeys } from '../../lib'
import type { ModelSquareUsage } from '../../types'

// 模型广场「推荐」排序设置（按上游 c27abf362 + 81c1fd20e，用 eflow 现有 Radix 组件重写）。
// 预览里的用量是全站绝对数，接口 /api/models/square_usage 只对 Root 开放；
// 公开的 /api/pricing 只带名次顺序。

const MODE_KEY = 'model_square_setting.sort_mode'
const METRIC_KEY = 'model_square_setting.sort_metric'
const DAYS_KEY = 'model_square_setting.sort_days'
const MODELS_KEY = 'model_square_setting.sort_models'

// The saved settings; with no setting the square stays in name order.
const DEFAULT_ORDER = {
  [MODE_KEY]: 'manual',
  [METRIC_KEY]: 'tokens',
  [DAYS_KEY]: 7,
  [MODELS_KEY]: [] as string[],
}

type OrderOptions = typeof DEFAULT_ORDER

const PREVIEW_LIMIT = 10

function modelIcon(name: string, model?: ModelSquareUsage): ReactNode {
  return getLobeIcon(model?.icon || model?.vendor_icon || name, 18)
}

function ModelIconTile(props: { children: ReactNode }) {
  return (
    <span
      aria-hidden='true'
      className='bg-muted/50 flex size-8 shrink-0 items-center justify-center rounded-md'
    >
      {props.children}
    </span>
  )
}

type SegmentedOption = { value: string; label: string }

function Segmented(props: {
  label: string
  options: SegmentedOption[]
  value: string
  onChange: (value: string) => void
}) {
  return (
    <div
      role='radiogroup'
      aria-label={props.label}
      className='bg-muted inline-flex flex-wrap gap-1 rounded-lg p-1'
    >
      {props.options.map((option) => {
        const selected = option.value === props.value
        return (
          <button
            key={option.value}
            type='button'
            role='radio'
            aria-checked={selected}
            onClick={() => props.onChange(option.value)}
            className={cn(
              'rounded-md px-3 py-1 text-sm transition-colors disabled:pointer-events-none disabled:opacity-50',
              selected
                ? 'bg-background text-foreground shadow-sm'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {option.label}
          </button>
        )
      })}
    </div>
  )
}

function OrderItem(props: {
  name: string
  index: number
  count: number
  model?: ModelSquareUsage
  onMove: (index: number, direction: 'up' | 'down') => void
  onRemove: (name: string) => void
}) {
  const { t } = useTranslation()
  const controls = useDragControls()
  return (
    <Reorder.Item
      value={props.name}
      dragListener={false}
      dragControls={controls}
      className='bg-card flex min-w-0 items-center gap-2 rounded-lg border p-2'
    >
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        className='text-muted-foreground cursor-grab touch-none active:cursor-grabbing'
        aria-label={t('Drag to reorder')}
        onPointerDown={(event) => controls.start(event)}
      >
        <GripVertical className='size-4' aria-hidden />
      </Button>
      <span className='text-muted-foreground w-6 shrink-0 text-center text-sm tabular-nums'>
        {props.index + 1}
      </span>
      <ModelIconTile>{modelIcon(props.name, props.model)}</ModelIconTile>
      <div className='flex min-w-0 flex-1 flex-wrap items-center gap-2'>
        <span className='min-w-0 truncate text-sm font-medium'>
          {props.name}
        </span>
        {props.model?.vendor_name && (
          <span className='text-muted-foreground text-xs'>
            {props.model.vendor_name}
          </span>
        )}
      </div>
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        aria-label={t('Move up')}
        disabled={props.index === 0}
        onClick={() => props.onMove(props.index, 'up')}
      >
        <ArrowUp className='size-4' aria-hidden />
      </Button>
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        aria-label={t('Move down')}
        disabled={props.index === props.count - 1}
        onClick={() => props.onMove(props.index, 'down')}
      >
        <ArrowDown className='size-4' aria-hidden />
      </Button>
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        aria-label={t('Remove')}
        onClick={() => props.onRemove(props.name)}
      >
        <X className='size-4' aria-hidden />
      </Button>
    </Reorder.Item>
  )
}

type ModelSquareOrderDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Lets the root user choose the Recommended order of the model square. */
export function ModelSquareOrderDialog(props: ModelSquareOrderDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  // 81c1fd20e：弹窗打开时才读取系统选项；读到已保存的排序前不允许编辑。
  const optionsQuery = useSystemOptions(props.open)
  const optionsLoaded =
    optionsQuery.isSuccess && optionsQuery.data?.success === true
  const [draft, setDraft] = useState<OrderOptions | null>(null)

  const saved = getOptionValue(
    optionsLoaded ? optionsQuery.data?.data : undefined,
    DEFAULT_ORDER
  )
  const order = draft ?? saved
  const mode = order[MODE_KEY]
  const metric = order[METRIC_KEY]
  const days = order[DAYS_KEY]
  const listed = order[MODELS_KEY]
  const usesUsage = mode !== 'manual'

  // Every square model, whichever group can see it, with its usage
  const usageQuery = useQuery({
    queryKey: modelsQueryKeys.squareUsage(days),
    queryFn: () => getModelSquareUsage(days),
    enabled: props.open,
    placeholderData: keepPreviousData,
  })
  // 记忆化交给 React Compiler；手写 useMemo 依赖 listed（每次渲染新解析出的数组）会被判为无法保留。
  const squareModels = usageQuery.data?.success
    ? (usageQuery.data.data ?? [])
    : []
  const modelByName = new Map(
    squareModels.map((model) => [model.model_name, model])
  )
  const pinned = mode === 'mixed' ? listed : []
  const ranked = squareModels
    .filter((model) => !pinned.includes(model.model_name))
    .map((model) => ({
      model,
      name: model.model_name,
      usage: metric === 'requests' ? model.requests : model.tokens,
    }))
    .sort(compareModelUsage)
  const hasUsage = ranked.some((row) => row.usage > 0)

  const update = (changes: Partial<OrderOptions>) =>
    setDraft({ ...order, ...changes })

  const moveModel = (index: number, direction: 'up' | 'down') => {
    const target = direction === 'up' ? index - 1 : index + 1
    if (target < 0 || target >= listed.length) return
    const next = [...listed]
    ;[next[index], next[target]] = [next[target], next[index]]
    update({ [MODELS_KEY]: next })
  }

  const handleOpenChange = (open: boolean) => {
    if (!open) setDraft(null)
    props.onOpenChange(open)
  }

  // 四项设置走批量接口一起保存，任一项无效整组不生效。
  const saveOrder = useMutation({
    mutationFn: (changes: UpdateOptionRequest[]) =>
      updateSystemOptionsBulk({ options: changes }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['pricing'] })
      toast.success(t('Setting updated successfully'))
      handleOpenChange(false)
    },
    onError: (error) => handleServerError(error),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: ['system-options'] }),
  })

  const changes = (Object.keys(order) as (keyof OrderOptions)[])
    .filter((key) => JSON.stringify(order[key]) !== JSON.stringify(saved[key]))
    .map((key) => {
      const value = order[key]
      return {
        key,
        value: Array.isArray(value) ? JSON.stringify(value) : value,
      }
    })

  const modes = [
    { value: 'manual', label: t('Manual order') },
    { value: 'usage', label: t('Most used') },
    { value: 'mixed', label: t('Pinned + most used') },
  ]
  const metrics = [
    { value: 'requests', label: t('Requests') },
    { value: 'tokens', label: t('Tokens') },
  ]
  const periods = [
    { value: '1', label: t('Last 1 day') },
    { value: '7', label: t('Last 7 days') },
    { value: '30', label: t('Last 30 days') },
  ]
  const metricLabel = metric === 'requests' ? t('Requests') : t('Tokens')
  const addLabel = mode === 'mixed' ? t('Add pinned model') : t('Add model')
  const candidates = squareModels
    .filter((model) => !listed.includes(model.model_name))
    .map((model) => ({
      value: model.model_name,
      label: model.model_name,
      icon: modelIcon(model.model_name, model),
    }))
  const previewRows = ranked.slice(0, PREVIEW_LIMIT)
  const hiddenCount = ranked.length - previewRows.length
  const rankOffset = mode === 'mixed' ? listed.length : 0
  const previewTitle = mode === 'mixed' ? t('Other models') : t('Current order')

  return (
    <Dialog open={props.open} onOpenChange={handleOpenChange}>
      <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('Model square order')}</DialogTitle>
          <DialogDescription>
            {t(
              'Choose the default order of the model square. Users can still pick another sort.'
            )}
          </DialogDescription>
        </DialogHeader>

        {optionsQuery.isError || (optionsQuery.isSuccess && !optionsLoaded) ? (
          <p className='text-destructive text-sm'>
            {t('Failed to load settings')}
          </p>
        ) : null}

        <fieldset
          disabled={!optionsLoaded || saveOrder.isPending}
          className='flex min-w-0 flex-col gap-5'
        >
          <div className='flex flex-col gap-2'>
            <div className='text-sm font-medium'>{t('Sort method')}</div>
            <Segmented
              label={t('Sort method')}
              options={modes}
              value={mode}
              onChange={(next) => update({ [MODE_KEY]: next })}
            />
          </div>

          {usesUsage && (
            <div className='flex flex-wrap items-start gap-6'>
              <div className='flex flex-col gap-2'>
                <div className='text-sm font-medium'>{t('Rank by')}</div>
                <Segmented
                  label={t('Rank by')}
                  options={metrics}
                  value={metric}
                  onChange={(next) => update({ [METRIC_KEY]: next })}
                />
              </div>
              <div className='flex flex-col gap-2'>
                <div className='text-sm font-medium'>{t('Period')}</div>
                <Select
                  value={String(days)}
                  onValueChange={(value) =>
                    update({ [DAYS_KEY]: Number(value) })
                  }
                  disabled={!optionsLoaded || saveOrder.isPending}
                >
                  <SelectTrigger className='w-36' aria-label={t('Period')}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {periods.map((period) => (
                      <SelectItem key={period.value} value={period.value}>
                        {period.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
          )}

          {mode !== 'usage' && (
            <div className='flex flex-col gap-2'>
              <div className='flex items-baseline justify-between gap-3'>
                <div className='text-sm font-medium'>
                  {mode === 'mixed' ? t('Pinned models') : t('Model order')}
                </div>
                {listed.length > 1 && (
                  <div className='text-muted-foreground text-xs'>
                    {t('Drag to reorder')}
                  </div>
                )}
              </div>
              {listed.length > 0 && (
                <Reorder.Group
                  axis='y'
                  values={listed}
                  onReorder={(next: string[]) => update({ [MODELS_KEY]: next })}
                  className='flex flex-col gap-2'
                >
                  {listed.map((name, index) => (
                    <OrderItem
                      key={name}
                      name={name}
                      index={index}
                      count={listed.length}
                      model={modelByName.get(name)}
                      onMove={moveModel}
                      onRemove={(removed) =>
                        update({
                          [MODELS_KEY]: listed.filter(
                            (item) => item !== removed
                          ),
                        })
                      }
                    />
                  ))}
                </Reorder.Group>
              )}
              <Combobox
                options={candidates}
                value=''
                onValueChange={(name) => {
                  if (name && !listed.includes(name)) {
                    update({ [MODELS_KEY]: [...listed, name] })
                  }
                }}
                placeholder={addLabel}
                searchPlaceholder={t('Search models...')}
                emptyText={t('No models found')}
                className='sm:w-72'
              />
              {mode === 'manual' && (
                <p className='text-muted-foreground text-sm'>
                  {t('Models not in the list follow by name.')}
                </p>
              )}
            </div>
          )}

          {usesUsage && usageQuery.isSuccess && (
            <div className='flex flex-col gap-2'>
              <div className='flex items-baseline justify-between gap-3'>
                <div className='text-sm font-medium'>{previewTitle}</div>
                {hasUsage && (
                  <div className='text-muted-foreground text-xs'>
                    {metricLabel}
                  </div>
                )}
              </div>
              {!hasUsage && (
                <p className='text-muted-foreground text-sm'>
                  {t('No usage data, so models are ordered by name.')}
                </p>
              )}
              {hasUsage && (
                <ol aria-label={previewTitle} className='flex flex-col gap-2'>
                  {previewRows.map((row, index) => (
                    <li
                      key={row.name}
                      className='flex min-w-0 items-center gap-2 rounded-lg border p-2'
                    >
                      <span className='text-muted-foreground w-7 shrink-0 text-center text-sm tabular-nums'>
                        {rankOffset + index + 1}
                      </span>
                      <ModelIconTile>
                        {modelIcon(row.name, row.model)}
                      </ModelIconTile>
                      <div className='flex min-w-0 flex-1 flex-wrap items-center gap-2'>
                        <span className='min-w-0 truncate text-sm font-medium'>
                          {row.name}
                        </span>
                        {row.model.vendor_name && (
                          <span className='text-muted-foreground text-xs'>
                            {row.model.vendor_name}
                          </span>
                        )}
                      </div>
                      <span className='shrink-0 pe-1 text-sm tabular-nums'>
                        {formatCompactNumber(row.usage)}
                      </span>
                    </li>
                  ))}
                </ol>
              )}
              {hasUsage && hiddenCount > 0 && (
                <p className='text-muted-foreground text-sm'>
                  {t('And {{count}} more models', { count: hiddenCount })}
                </p>
              )}
            </div>
          )}
        </fieldset>

        <DialogFooter>
          <Button variant='outline' onClick={() => handleOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button
            onClick={() => saveOrder.mutate(changes)}
            disabled={
              !optionsLoaded || changes.length === 0 || saveOrder.isPending
            }
          >
            {t('Save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
