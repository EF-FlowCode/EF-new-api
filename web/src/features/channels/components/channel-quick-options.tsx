import { useId } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { FIELD_DESCRIPTIONS, isModelFetchableChannel } from '../constants'
import type { ChannelFormValues } from '../lib/channel-form'
import {
  getHeaderPassthroughState,
  setHeaderPassthrough,
} from '../lib/header-passthrough'
import type { PassthroughKind } from './dialogs/passthrough-warning-dialog'

type ChannelQuickOptionsProps = {
  /** The drawer's form (the strip lives in the header, outside the form). */
  form: UseFormReturn<ChannelFormValues>
  disabled: boolean
  className?: string
  /**
   * Asks the user to acknowledge the consequences before a passthrough option
   * is switched on (the drawer's single PassthroughWarningDialog). Resolves
   * `false` when they decline; switching off never asks.
   */
  confirmEnablePassthrough: (kind: PassthroughKind) => Promise<boolean>
}

type QuickOption = {
  key: string
  label: string
  description: string
  checked: boolean
  onCheckedChange: (value: boolean) => void
  disabled: boolean
}

/**
 * eflow: quick options under the drawer header (upstream channel-quick-options,
 * inline layout only, no Responses WebSocket). Each switch reads and writes the
 * same form field as its full control in the tabs, so both stay in sync.
 */
export function ChannelQuickOptions(props: ChannelQuickOptionsProps) {
  const { t } = useTranslation()
  const id = useId()
  const { form } = props
  const [
    channelType,
    channelRouting,
    passthrough,
    headerOverride,
    autoBan,
    modelCheck,
    waiveEmpty,
    strictTerminal,
  ] = useWatch({
    control: form.control,
    name: [
      'type',
      'channel_routing',
      'pass_through_body_enabled',
      'header_override',
      'auto_ban',
      'upstream_model_update_check_enabled',
      'no_charge_empty_failure',
      'strict_stream_terminal',
    ],
  })
  const setFlag = (
    name:
      | 'pass_through_body_enabled'
      | 'upstream_model_update_check_enabled'
      | 'no_charge_empty_failure'
      | 'strict_stream_terminal',
    value: boolean
  ) => form.setValue(name, value, { shouldDirty: true, shouldValidate: true })
  // The header switch is a shortcut for the "*" rule in Request Header
  // Override, so it reads and writes that JSON instead of a separate flag.
  const headerPassthroughState = getHeaderPassthroughState(headerOverride)
  const applyHeaderPassthrough = (value: boolean) =>
    form.setValue(
      'header_override',
      setHeaderPassthrough(form.getValues('header_override'), value),
      { shouldDirty: true, shouldValidate: true }
    )

  const options: QuickOption[] = [
    {
      key: 'no-charge-empty-failure',
      label: t('Waive charges for empty streams'),
      description: t('Do not charge for failed streams with no output.'),
      checked: waiveEmpty === true,
      onCheckedChange: (value) => setFlag('no_charge_empty_failure', value),
      disabled: props.disabled,
    },
    {
      key: 'strict-stream-terminal',
      label: t('Require stream end event'),
      description: t(
        'Report a stream error if the expected end event is missing.'
      ),
      checked: strictTerminal === true,
      onCheckedChange: (value) => setFlag('strict_stream_terminal', value),
      disabled: props.disabled,
    },
    {
      key: 'passthrough-body',
      label: t('Pass Through Body'),
      description: t('Pass request body directly to upstream'),
      checked: passthrough === true,
      onCheckedChange: (value) => {
        if (!value) {
          setFlag('pass_through_body_enabled', false)
          return
        }
        void props.confirmEnablePassthrough('body').then((confirmed) => {
          if (confirmed) setFlag('pass_through_body_enabled', true)
        })
      },
      disabled: props.disabled,
    },
    {
      key: 'passthrough-headers',
      label: t('Pass Through Request Headers'),
      description:
        headerPassthroughState === 'invalid'
          ? t('Fix the Request Header Override JSON first')
          : t(
              'Enable when the upstream needs client information from Codex or Claude Code headers; may expose client information'
            ),
      checked: headerPassthroughState === 'enabled',
      onCheckedChange: (value) => {
        if (!value) {
          applyHeaderPassthrough(false)
          return
        }
        void props.confirmEnablePassthrough('headers').then((confirmed) => {
          if (confirmed) applyHeaderPassthrough(true)
        })
      },
      disabled: props.disabled || headerPassthroughState === 'invalid',
    },
    {
      key: 'auto-ban',
      label: t('Auto-disable channel'),
      description: t(FIELD_DESCRIPTIONS.AUTO_BAN),
      checked: (autoBan ?? 1) === 1,
      onCheckedChange: (value) =>
        form.setValue('auto_ban', value ? 1 : 0, {
          shouldDirty: true,
          shouldValidate: true,
        }),
      disabled: props.disabled,
    },
  ]
  if (isModelFetchableChannel(channelType, channelRouting)) {
    options.push({
      key: 'model-check',
      label: t('Detect model updates'),
      description: t('Periodically check for upstream model changes'),
      checked: modelCheck === true,
      onCheckedChange: (value) =>
        setFlag('upstream_model_update_check_enabled', value),
      disabled: props.disabled,
    })
  }

  return (
    <div
      role='group'
      aria-label={t('Quick options')}
      className={cn('flex flex-wrap items-center gap-2', props.className)}
    >
      {options.map((option) => {
        const controlId = `${id}-${option.key}`
        return (
          <div
            key={option.key}
            title={option.description}
            className='border-border/60 bg-muted/30 flex items-center gap-2 rounded-md border px-2.5 py-1.5'
          >
            <Switch
              id={controlId}
              checked={option.checked}
              onCheckedChange={option.onCheckedChange}
              disabled={option.disabled}
              aria-describedby={`${controlId}-description`}
            />
            <Label
              htmlFor={controlId}
              className={cn(
                'cursor-pointer text-xs font-medium',
                option.disabled && 'text-muted-foreground cursor-not-allowed'
              )}
            >
              {option.label}
            </Label>
            <span id={`${controlId}-description`} className='sr-only'>
              {option.description}
            </span>
          </div>
        )
      })}
    </div>
  )
}
