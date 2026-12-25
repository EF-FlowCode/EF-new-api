import { useCallback, useState } from 'react'
import { type UseFormReturn } from 'react-hook-form'
import { useQuery } from '@tanstack/react-query'
import { Code2, Eye } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { JsonCodeEditor } from '@/components/json-code-editor'
import { getEnabledModels } from '@/features/channels/api'
import { SettingsSaveButton } from '../components/settings-save-button'
import { ModelRatioVisualEditor } from './model-ratio-visual-editor'
import {
  buildModelPriceChanges,
  type ModelPriceChange,
} from './price-change-review'
import { PriceChangeReviewDialog } from './price-change-review-dialog'

type ModelFormValues = {
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  BatchInputRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  BillingMode: string
  BillingExpr: string
}

export type OpenModelRequest = { model: string; nonce: number }

type ModelRatioFormProps = {
  form: UseFormReturn<ModelFormValues>
  onSave: (values: ModelFormValues, base?: ModelFormValues) => Promise<void>
  onReset: () => void
  isSaving: boolean
  isResetting: boolean
  variant?: 'default' | 'unset'
  /** Open this model's price dialog (from the task price overview). */
  openModelRequest?: OpenModelRequest | null
  onOpenModelRequestHandled?: () => void
}

export function ModelRatioForm({
  form,
  onSave,
  onReset,
  isSaving,
  isResetting,
  variant = 'default',
  openModelRequest,
  onOpenModelRequestHandled,
}: ModelRatioFormProps) {
  const { t } = useTranslation()
  const isUnsetVariant = variant === 'unset'
  const [editMode, setEditMode] = useState<'visual' | 'json'>('visual')
  // The price dialog lives in the visual editor, so a request switches to it.
  const [seenRequest, setSeenRequest] = useState<number>()
  if (openModelRequest && openModelRequest.nonce !== seenRequest) {
    setSeenRequest(openModelRequest.nonce)
    setEditMode('visual')
  }
  // Disabled channels count too: their models need a price before the channel
  // is tested or re-enabled.
  const enabledModelsQuery = useQuery({
    queryKey: ['enabled-models', 'include-disabled'],
    queryFn: () => getEnabledModels({ includeDisabled: true }),
    enabled: isUnsetVariant,
  })

  const handleFieldChange = useCallback(
    (field: keyof ModelFormValues, value: string) => {
      form.setValue(field, value, {
        shouldValidate: true,
        shouldDirty: true,
      })
    },
    [form]
  )

  const toggleEditMode = useCallback(() => {
    setEditMode((prev) => (prev === 'visual' ? 'json' : 'visual'))
  }, [])

  // Every price change is reviewed before it is saved (upstream 72f3dc7da).
  const [pendingSave, setPendingSave] = useState<{
    saved: ModelFormValues
    values: ModelFormValues
    changes: ModelPriceChange[]
  } | null>(null)
  const handleSave = form.handleSubmit(async (values) => {
    const saved = { ...form.formState.defaultValues } as ModelFormValues
    const changes = buildModelPriceChanges(saved, values)
    if (changes.length === 0) {
      await onSave(values)
      return
    }
    setPendingSave({ saved, values, changes })
  })
  const handleConfirmSave = useCallback(
    async (selected: string[]) => {
      if (!pendingSave) return
      const approved = new Set(selected)
      const skipped = pendingSave.changes.filter(
        ({ model }) => !approved.has(model)
      )
      const values = { ...pendingSave.values }
      if (skipped.length) {
        for (const key of Object.keys(values) as (keyof ModelFormValues)[]) {
          if (key === 'ExposeRatioEnabled') continue
          const before = JSON.parse(pendingSave.saved[key] || '{}')
          const after = JSON.parse(values[key] || '{}')
          for (const { model } of skipped) {
            if (Object.hasOwn(before, model)) after[model] = before[model]
            else delete after[model]
          }
          values[key] = JSON.stringify(after)
        }
      }
      await onSave(values, pendingSave.saved)
      setPendingSave(null)
    },
    [onSave, pendingSave]
  )

  return (
    <div className='space-y-6'>
      {!isUnsetVariant && (
        <div className='flex justify-end'>
          <Button variant='outline' size='sm' onClick={toggleEditMode}>
            {editMode === 'visual' ? (
              <>
                <Code2 className='mr-2 h-4 w-4' />
                {t('Switch to JSON')}
              </>
            ) : (
              <>
                <Eye className='mr-2 h-4 w-4' />
                {t('Switch to Visual')}
              </>
            )}
          </Button>
        </div>
      )}

      {isUnsetVariant &&
        (enabledModelsQuery.isError ||
          (enabledModelsQuery.data && !enabledModelsQuery.data.success)) && (
          <p className='text-destructive text-sm'>
            {t('Failed to load enabled models')}
          </p>
        )}

      <Form {...form}>
        {editMode === 'visual' ? (
          <div className='space-y-6'>
            <ModelRatioVisualEditor
              modelPrice={form.watch('ModelPrice')}
              modelRatio={form.watch('ModelRatio')}
              cacheRatio={form.watch('CacheRatio')}
              createCacheRatio={form.watch('CreateCacheRatio')}
              completionRatio={form.watch('CompletionRatio')}
              imageRatio={form.watch('ImageRatio')}
              batchInputRatio={form.watch('BatchInputRatio')}
              audioRatio={form.watch('AudioRatio')}
              audioCompletionRatio={form.watch('AudioCompletionRatio')}
              billingMode={form.watch('BillingMode')}
              billingExpr={form.watch('BillingExpr')}
              candidateModelNames={
                isUnsetVariant ? enabledModelsQuery.data?.data : undefined
              }
              filterMode={isUnsetVariant ? 'unset' : 'all'}
              hasPendingChanges={form.formState.isDirty}
              openRequest={openModelRequest ?? undefined}
              onOpenRequestHandled={onOpenModelRequestHandled}
              onChange={(field, value) => {
                const fieldMap: Record<string, keyof ModelFormValues> = {
                  'billing_setting.billing_mode': 'BillingMode',
                  'billing_setting.billing_expr': 'BillingExpr',
                }
                const formField =
                  fieldMap[field] || (field as keyof ModelFormValues)
                handleFieldChange(formField, value)
              }}
            />

            {!isUnsetVariant && (
              <FormField
                control={form.control}
                name='ExposeRatioEnabled'
                render={({ field }) => (
                  <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                    <div className='space-y-0.5'>
                      <FormLabel className='text-base'>
                        {t('Expose ratio API')}
                      </FormLabel>
                      <FormDescription>
                        {t(
                          'Allow clients to query configured ratios via `/api/ratio`.'
                        )}
                      </FormDescription>
                    </div>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                      />
                    </FormControl>
                  </FormItem>
                )}
              />
            )}

            <div className='flex flex-wrap gap-4'>
              <SettingsSaveButton
                type='button'
                untracked
                onClick={handleSave}
                isSaving={isSaving}
              />
              {!isUnsetVariant && (
                <Button
                  type='button'
                  variant='destructive'
                  onClick={onReset}
                  disabled={isResetting}
                >
                  {t('Reset ratios')}
                </Button>
              )}
            </div>
          </div>
        ) : (
          <form onSubmit={handleSave} className='space-y-6'>
            <FormField
              control={form.control}
              name='ModelPrice'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Model fixed pricing')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'JSON map of model → USD cost per request. Takes precedence over ratio based billing.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='ModelRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Model ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'JSON map of model → multiplier applied to quota billing.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='CacheRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Prompt cache ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Optional ratio used when upstream cache hits occur.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='CreateCacheRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Create cache ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Ratio applied when creating cache entries for supported models.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='CompletionRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Completion ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Applies to custom completion endpoints. JSON map of model → ratio.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='ImageRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Image ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                      heightClassName='h-40 min-h-40 max-h-40'
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Configure per-model ratio for image inputs or outputs.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='AudioRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Audio ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                      heightClassName='h-40 min-h-40 max-h-40'
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Ratio applied to audio inputs where supported by the upstream model.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='AudioCompletionRatio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Audio completion ratio')}</FormLabel>
                  <FormControl>
                    <JsonCodeEditor
                      value={field.value}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                      heightClassName='h-40 min-h-40 max-h-40'
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Ratio applied to audio completions for streaming models.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='ExposeRatioEnabled'
              render={({ field }) => (
                <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                  <div className='space-y-0.5'>
                    <FormLabel className='text-base'>
                      {t('Expose ratio API')}
                    </FormLabel>
                    <FormDescription>
                      {t(
                        'Allow clients to query configured ratios via `/api/ratio`.'
                      )}
                    </FormDescription>
                  </div>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </FormItem>
              )}
            />

            <div className='flex flex-wrap gap-4'>
              <SettingsSaveButton untracked isSaving={isSaving} />
              {!isUnsetVariant && (
                <Button
                  type='button'
                  variant='destructive'
                  onClick={onReset}
                  disabled={isResetting}
                >
                  {t('Reset ratios')}
                </Button>
              )}
            </div>
          </form>
        )}
      </Form>
      {pendingSave && (
        <PriceChangeReviewDialog
          saved={pendingSave.saved}
          draft={pendingSave.values}
          onOpenChange={(open) => {
            if (!open && !isSaving) setPendingSave(null)
          }}
          isSaving={isSaving}
          // A failed save keeps the review open; the mutation reports the error.
          onConfirm={(names: string[]) =>
            void handleConfirmSave(names).catch(() => undefined)
          }
        />
      )}
    </div>
  )
}
