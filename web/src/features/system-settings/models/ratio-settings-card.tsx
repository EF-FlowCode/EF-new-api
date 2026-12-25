import { useCallback, useEffect, useRef, useState } from 'react'
import * as z from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ModelChangeHistory } from '@/components/model-change-history'
import { resetModelRatios, updateSystemOptionsBulk } from '../api'
import { SettingsSection } from '../components/settings-section'
import { pricingModelFromSearch } from './lib/pricing-settings-link'
import { ModelRatioForm, type OpenModelRequest } from './model-ratio-form'
import { TaskPricingSettings } from './task-pricing-overview'
import { ToolPriceSettings } from './tool-price-settings'
import { UpstreamRatioSync } from './upstream-ratio-sync'
import {
  formatJsonForTextarea,
  normalizeJsonString,
  validateJsonString,
} from './utils'

const modelSchema = z.object({
  ModelPrice: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  ModelRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  CacheRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  CreateCacheRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  CompletionRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  ImageRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  BatchInputRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  AudioRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  AudioCompletionRatio: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  ExposeRatioEnabled: z.boolean(),
  BillingMode: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
  BillingExpr: z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: result.message || 'Invalid JSON',
      })
    }
  }),
})

type ModelFormValues = z.infer<typeof modelSchema>

type RatioSettingsCardProps = {
  modelDefaults: ModelFormValues
  toolPricesDefault: string
}

export function RatioSettingsCard({
  modelDefaults,
  toolPricesDefault,
}: RatioSettingsCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [tab, setTab] = useState('models')
  // Set by the task price overview, or by ?model= from a "price not
  // configured" link: open this model's price dialog.
  const [openModelRequest, setOpenModelRequest] =
    useState<OpenModelRequest | null>(() => {
      const model = pricingModelFromSearch(window.location.search)
      return model ? { model, nonce: Date.now() } : null
    })
  const clearOpenModelRequest = useCallback(() => setOpenModelRequest(null), [])
  const editModelPrice = useCallback((model: string) => {
    setOpenModelRequest({ model, nonce: Date.now() })
    setTab('models')
  }, [])

  const resetMutation = useMutation({
    mutationFn: resetModelRatios,
    onSuccess: (data) => {
      if (data.success) {
        toast.success(t('Model ratios reset successfully'))
        queryClient.invalidateQueries({ queryKey: ['system-options'] })
        setConfirmOpen(false)
      } else {
        toast.error(data.message || t('Failed to reset model ratios'))
      }
    },
    onError: (error: Error) => {
      toast.error(error.message || t('Failed to reset model ratios'))
    },
  })

  const bulkUpdate = useMutation({
    mutationFn: updateSystemOptionsBulk,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['system-options'] })
      queryClient.invalidateQueries({ queryKey: ['pricing'] })
      toast.success(t('Setting updated successfully'))
    },
    onError: (error: Error) => {
      toast.error(error.message || t('Failed to update setting'))
    },
  })
  const { mutateAsync: bulkUpdateAsync } = bulkUpdate

  const modelNormalizedDefaults = useRef({
    ModelPrice: normalizeJsonString(modelDefaults.ModelPrice),
    ModelRatio: normalizeJsonString(modelDefaults.ModelRatio),
    CacheRatio: normalizeJsonString(modelDefaults.CacheRatio),
    CreateCacheRatio: normalizeJsonString(modelDefaults.CreateCacheRatio),
    CompletionRatio: normalizeJsonString(modelDefaults.CompletionRatio),
    ImageRatio: normalizeJsonString(modelDefaults.ImageRatio),
    BatchInputRatio: normalizeJsonString(modelDefaults.BatchInputRatio),
    AudioRatio: normalizeJsonString(modelDefaults.AudioRatio),
    AudioCompletionRatio: normalizeJsonString(
      modelDefaults.AudioCompletionRatio
    ),
    ExposeRatioEnabled: modelDefaults.ExposeRatioEnabled,
    BillingMode: normalizeJsonString(modelDefaults.BillingMode),
    BillingExpr: normalizeJsonString(modelDefaults.BillingExpr),
  })

  const modelForm = useForm<ModelFormValues>({
    resolver: zodResolver(modelSchema),
    mode: 'onChange',
    defaultValues: {
      ...modelDefaults,
      ModelPrice: formatJsonForTextarea(modelDefaults.ModelPrice),
      ModelRatio: formatJsonForTextarea(modelDefaults.ModelRatio),
      CacheRatio: formatJsonForTextarea(modelDefaults.CacheRatio),
      CreateCacheRatio: formatJsonForTextarea(modelDefaults.CreateCacheRatio),
      CompletionRatio: formatJsonForTextarea(modelDefaults.CompletionRatio),
      ImageRatio: formatJsonForTextarea(modelDefaults.ImageRatio),
      BatchInputRatio: formatJsonForTextarea(modelDefaults.BatchInputRatio),
      AudioRatio: formatJsonForTextarea(modelDefaults.AudioRatio),
      AudioCompletionRatio: formatJsonForTextarea(
        modelDefaults.AudioCompletionRatio
      ),
      BillingMode: formatJsonForTextarea(modelDefaults.BillingMode),
      BillingExpr: formatJsonForTextarea(modelDefaults.BillingExpr),
    },
  })

  useEffect(() => {
    modelNormalizedDefaults.current = {
      ModelPrice: normalizeJsonString(modelDefaults.ModelPrice),
      ModelRatio: normalizeJsonString(modelDefaults.ModelRatio),
      CacheRatio: normalizeJsonString(modelDefaults.CacheRatio),
      CreateCacheRatio: normalizeJsonString(modelDefaults.CreateCacheRatio),
      CompletionRatio: normalizeJsonString(modelDefaults.CompletionRatio),
      ImageRatio: normalizeJsonString(modelDefaults.ImageRatio),
      BatchInputRatio: normalizeJsonString(modelDefaults.BatchInputRatio),
      AudioRatio: normalizeJsonString(modelDefaults.AudioRatio),
      AudioCompletionRatio: normalizeJsonString(
        modelDefaults.AudioCompletionRatio
      ),
      ExposeRatioEnabled: modelDefaults.ExposeRatioEnabled,
      BillingMode: normalizeJsonString(modelDefaults.BillingMode),
      BillingExpr: normalizeJsonString(modelDefaults.BillingExpr),
    }

    modelForm.reset({
      ...modelDefaults,
      ModelPrice: formatJsonForTextarea(modelDefaults.ModelPrice),
      ModelRatio: formatJsonForTextarea(modelDefaults.ModelRatio),
      CacheRatio: formatJsonForTextarea(modelDefaults.CacheRatio),
      CreateCacheRatio: formatJsonForTextarea(modelDefaults.CreateCacheRatio),
      CompletionRatio: formatJsonForTextarea(modelDefaults.CompletionRatio),
      ImageRatio: formatJsonForTextarea(modelDefaults.ImageRatio),
      BatchInputRatio: formatJsonForTextarea(modelDefaults.BatchInputRatio),
      AudioRatio: formatJsonForTextarea(modelDefaults.AudioRatio),
      AudioCompletionRatio: formatJsonForTextarea(
        modelDefaults.AudioCompletionRatio
      ),
      BillingMode: formatJsonForTextarea(modelDefaults.BillingMode),
      BillingExpr: formatJsonForTextarea(modelDefaults.BillingExpr),
    })
  }, [modelDefaults, modelForm])

  const saveModelRatios = useCallback(
    async (values: ModelFormValues, base?: ModelFormValues) => {
      const saved = base ?? modelNormalizedDefaults.current
      const normalized = {
        ModelPrice: normalizeJsonString(values.ModelPrice),
        ModelRatio: normalizeJsonString(values.ModelRatio),
        CacheRatio: normalizeJsonString(values.CacheRatio),
        CreateCacheRatio: normalizeJsonString(values.CreateCacheRatio),
        CompletionRatio: normalizeJsonString(values.CompletionRatio),
        ImageRatio: normalizeJsonString(values.ImageRatio),
        BatchInputRatio: normalizeJsonString(values.BatchInputRatio),
        AudioRatio: normalizeJsonString(values.AudioRatio),
        AudioCompletionRatio: normalizeJsonString(values.AudioCompletionRatio),
        ExposeRatioEnabled: values.ExposeRatioEnabled,
        BillingMode: normalizeJsonString(values.BillingMode),
        BillingExpr: normalizeJsonString(values.BillingExpr),
      }

      const apiKeyMap: Record<string, string> = {
        BillingMode: 'billing_setting.billing_mode',
        BillingExpr: 'billing_setting.billing_expr',
      }

      const updates = (
        Object.keys(normalized) as Array<keyof ModelFormValues>
      ).filter(
        (key) =>
          normalized[key] !==
          (key === 'ExposeRatioEnabled'
            ? saved[key]
            : normalizeJsonString(saved[key]))
      )

      if (updates.length > 0) {
        await bulkUpdateAsync({
          pricing_base: Object.fromEntries(
            updates
              .filter((key) => key !== 'ExposeRatioEnabled')
              .map((key) => [apiKeyMap[key] || key, String(saved[key])])
          ),
          options: updates.map((key) => ({
            key: apiKeyMap[key as string] || (key as string),
            value: normalized[key],
          })),
        })
      }
    },
    [bulkUpdateAsync]
  )

  const handleResetRatios = useCallback(() => {
    setConfirmOpen(true)
  }, [])

  const { mutate: resetMutate } = resetMutation
  const handleConfirmReset = useCallback(() => {
    resetMutate()
  }, [resetMutate])

  return (
    <SettingsSection
      title={t('Pricing Ratios')}
      description={t(
        'Configure model, caching, and group ratios used for billing'
      )}
    >
      <div className='flex justify-end'>
        <ModelChangeHistory kind='pricing' />
      </div>
      <Tabs
        value={tab}
        onValueChange={(value) => {
          setTab(value)
          if (value !== 'models') setOpenModelRequest(null)
        }}
        className='space-y-6'
      >
        <TabsList className='flex h-auto w-full flex-wrap'>
          <TabsTrigger value='models'>{t('Model ratios')}</TabsTrigger>
          <TabsTrigger value='task-prices'>
            {t('Plugin task prices')}
          </TabsTrigger>
          <TabsTrigger value='unset-models'>
            {t('Unset price models')}
          </TabsTrigger>
          <TabsTrigger value='tool-prices'>{t('Tool prices')}</TabsTrigger>
          <TabsTrigger value='upstream-sync'>
            {t('Upstream price sync')}
          </TabsTrigger>
        </TabsList>

        <TabsContent value='models'>
          <ModelRatioForm
            form={modelForm}
            onSave={saveModelRatios}
            onReset={handleResetRatios}
            isSaving={bulkUpdate.isPending}
            isResetting={resetMutation.isPending}
            openModelRequest={openModelRequest}
            onOpenModelRequestHandled={clearOpenModelRequest}
          />
        </TabsContent>

        <TabsContent value='unset-models'>
          <ModelRatioForm
            form={modelForm}
            onSave={saveModelRatios}
            onReset={handleResetRatios}
            isSaving={bulkUpdate.isPending}
            isResetting={resetMutation.isPending}
            variant='unset'
          />
        </TabsContent>

        <TabsContent value='task-prices'>
          <TaskPricingSettings onEditModel={editModelPrice} />
        </TabsContent>
        <TabsContent value='tool-prices'>
          <ToolPriceSettings defaultValue={toolPricesDefault} />
        </TabsContent>

        <TabsContent value='upstream-sync'>
          <UpstreamRatioSync
            modelRatios={{
              ModelPrice: modelDefaults.ModelPrice,
              ModelRatio: modelDefaults.ModelRatio,
              CompletionRatio: modelDefaults.CompletionRatio,
              CacheRatio: modelDefaults.CacheRatio,
              CreateCacheRatio: modelDefaults.CreateCacheRatio,
              ImageRatio: modelDefaults.ImageRatio,
              BatchInputRatio: modelDefaults.BatchInputRatio,
              AudioRatio: modelDefaults.AudioRatio,
              AudioCompletionRatio: modelDefaults.AudioCompletionRatio,
              'billing_setting.billing_mode': modelDefaults.BillingMode,
              'billing_setting.billing_expr': modelDefaults.BillingExpr,
            }}
          />
        </TabsContent>
      </Tabs>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('Reset all model ratios?')}
        desc={t(
          'This will clear custom pricing ratios and revert to upstream defaults.'
        )}
        destructive
        isLoading={resetMutation.isPending}
        handleConfirm={handleConfirmReset}
        confirmText={t('Reset')}
      />
    </SettingsSection>
  )
}
