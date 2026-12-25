import { AlertTriangle, Route } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useModelCatalog } from '@/lib/model-catalog'
import { ModelIcon } from '@/lib/model-icon'
import { resolveModelProvider } from '@/lib/model-provider'
import { cn } from '@/lib/utils'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import {
  hasResponseModelDetails,
  isResponseModelMismatch,
  type ResponseModelObservation,
} from '../lib/response-model'
import type { LogOtherData } from '../types'

interface ModelBadgeProps {
  modelName: string
  actualModel?: string
  responseModel?: LogOtherData['response_model']
  className?: string
}

function ModelBadgeContent(props: ModelBadgeProps) {
  const catalog = useModelCatalog([props.modelName])
  const provider = resolveModelProvider(props.modelName, catalog.data)
  const icons = catalog.data?.[props.modelName]?.icon_candidates ?? []

  return (
    <StatusBadge
      copyText={props.modelName}
      size='sm'
      showDot={icons.length === 0}
      autoColor={provider ? undefined : props.modelName}
      className={cn(
        'border-border/60 bg-muted/30 max-w-full min-w-0 rounded-md border px-1.5 py-0.5 font-mono',
        provider && 'text-foreground',
        props.className
      )}
    >
      <span className='flex min-w-0 items-center gap-1.5'>
        {icons.length > 0 && (
          <span
            className='flex size-3.5 shrink-0 items-center justify-center'
            title={provider?.label ?? provider?.name ?? props.modelName}
            aria-label={provider?.label ?? provider?.name ?? props.modelName}
          >
            <ModelIcon candidates={icons} size={14} />
          </span>
        )}
        {/* 长模型名截断，不盖住旁边的列；悬停看全名，点击复制全名 */}
        <span className='truncate' title={props.modelName}>
          {props.modelName}
        </span>
      </span>
    </StatusBadge>
  )
}

export function ModelBadge(props: ModelBadgeProps) {
  const { t } = useTranslation()
  // eflow: 按上游 ed7c4e35d + 972aed197，响应模型与请求不一致时提示；
  // 不一致按名称现算（isResponseModelMismatch），不读存储的标志位。
  // 列表里只留一个小警示图标，模型名放到悬停提示与弹层里，不再整段铺在徽章旁
  // （response_model 只下发给管理员，普通用户看不到）。
  const mismatch = isResponseModelMismatch(props.responseModel)
  const responseModelLabel =
    mismatch && props.responseModel
      ? t('Response model: {{model}}', {
          model: props.responseModel.returned_model,
        })
      : ''

  if (!props.actualModel && !hasResponseModelDetails(props.responseModel)) {
    return <ModelBadgeContent {...props} />
  }

  return (
    <Popover>
      <PopoverTrigger asChild>
        <button
          type='button'
          className='inline-flex flex-wrap items-center gap-1'
          title={responseModelLabel || undefined}
          aria-label={`${t('Model')}: ${props.modelName}${responseModelLabel ? `, ${responseModelLabel}` : ''}`}
        >
          <ModelBadgeContent {...props} />
          {mismatch ? (
            <AlertTriangle className='size-3 shrink-0 text-amber-500' />
          ) : (
            <Route className='text-muted-foreground size-3 shrink-0' />
          )}
        </button>
      </PopoverTrigger>
      <PopoverContent className='w-96 max-w-[calc(100vw-2rem)]'>
        {props.responseModel ? (
          <ResponseModelDetails observation={props.responseModel} />
        ) : (
          <div className='space-y-2'>
            <ModelRow label={t('Request Model')} value={props.modelName} />
            <ModelRow label={t('Actual Model')} value={props.actualModel} />
          </div>
        )}
      </PopoverContent>
    </Popover>
  )
}

function ModelRow(props: { label: string; value?: string }) {
  const { t } = useTranslation()
  return (
    <div className='flex items-start justify-between gap-3'>
      <span className='text-muted-foreground shrink-0 text-xs'>
        {props.label}
      </span>
      {/* eflow: 按上游 d8e65613c，各行模型名旁带复制按钮。 */}
      <span className='inline-flex min-w-0 items-start gap-1'>
        <span className='min-w-0 font-mono text-xs leading-5 font-medium break-all'>
          {props.value || '-'}
        </span>
        {props.value && (
          <CopyButton
            value={props.value}
            className='size-5'
            iconClassName='size-3'
            aria-label={`${t('Copy model name')}: ${props.label}`}
          />
        )}
      </span>
    </div>
  )
}

/** 请求模型 / 上游请求模型 / 响应模型三行对照，不一致时带警示与说明。 */
export function ResponseModelDetails(props: {
  observation: ResponseModelObservation
}) {
  const { t } = useTranslation()
  const mismatch = isResponseModelMismatch(props.observation)

  return (
    <div className='min-w-0 space-y-2'>
      {mismatch && (
        <StatusBadge
          icon={AlertTriangle}
          label={t('Response model: {{model}}', {
            model: props.observation.returned_model,
          })}
          variant='warning'
          showDot={false}
          copyable={false}
          className='h-auto whitespace-normal'
        />
      )}
      <ModelRow
        label={t('Request Model')}
        value={props.observation.requested_model}
      />
      <ModelRow
        label={t('Upstream Model')}
        value={
          props.observation.upstream_model || props.observation.requested_model
        }
      />
      <ModelRow
        label={t('Response Model')}
        value={props.observation.returned_model}
      />
      {mismatch && (
        <p className='text-muted-foreground text-xs'>
          {t(
            'The upstream returned a model name different from both the requested and upstream models. Aliases or dated versions may also cause this; this warning alone does not prove model substitution.'
          )}
        </p>
      )}
    </div>
  )
}
