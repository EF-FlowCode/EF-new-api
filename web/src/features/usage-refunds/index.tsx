// eflow: 批量返还余额（超管运营工具，直接动用户余额）。
// 流程：填条件 → 预览 → 勾选确认 → 执行。本文件只保留页面骨架和模式切换，
// 条件表单 / 结果表 / 执行确认在 components/，状态和请求在 hooks/，纯逻辑在 lib/。
// 页头（标题、描述）和外层内边距由路由 routes/_authenticated/usage-refunds 的
// SectionPageLayout 提供，这里只渲染内容。
import { useState } from 'react'
import { useWatch } from 'react-hook-form'
import { Download, History, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { BillingAnomalyPanel } from './components/billing-anomaly-panel'
import { CandidateTable } from './components/candidate-table'
import { CommonConditionsForm } from './components/common-conditions-form'
import { ExecuteButton, ExecuteConfirm } from './components/execute-confirm'
import { FilterConditionsForm } from './components/filter-conditions-form'
import { HistoryTable } from './components/history-table'
import { ManualConditionsForm } from './components/manual-conditions-form'
import { PreviewItemsTable } from './components/preview-items-table'
import { PreviewSummary } from './components/preview-summary'
import { useRefundCandidates } from './hooks/use-refund-candidates'
import { useRefundConditions } from './hooks/use-refund-conditions'
import { useRefundFeedback } from './hooks/use-refund-feedback'
import { useRefundHistory } from './hooks/use-refund-history'
import { useRefundPreview } from './hooks/use-refund-preview'
import {
  CANDIDATE_QUERY_FIELDS,
  FILTER_PREVIEW_FIELDS,
} from './lib/refund-conditions'
import type { RefundMode } from './lib/refund-requests'
import { isPreviewDisabled, showsPreviewControls } from './lib/refund-selection'
import { downloadRefund } from './lib/refunds'

export function UsageRefunds() {
  const { t } = useTranslation()
  const [mode, setMode] = useState<RefundMode>('filters')
  // Log IDs handed over from the billing anomaly tab.
  const [anomalyLogIDs, setAnomalyLogIDs] = useState<number[]>([])
  const form = useRefundConditions()
  const feedback = useRefundFeedback()
  const candidates = useRefundCandidates(feedback)
  const batch = useRefundPreview(feedback)
  const history = useRefundHistory(feedback, batch.showHistory)
  const reason = useWatch({ control: form.control, name: 'reason' })

  const { view } = batch
  const batches = batch.historyOpen ? history.batches : null
  const busy = batch.busy || history.loading || candidates.loading
  const errorKey =
    feedback.source === 'candidates' ? candidates.errorKey : feedback.message
  const previewControls = showsPreviewControls(mode, anomalyLogIDs.length)

  const loadCandidates = async () => {
    feedback.begin()
    if (!(await form.trigger([...CANDIDATE_QUERY_FIELDS]))) return
    const values = form.getValues()
    candidates.load({
      range: values.range,
      manual: values.manual,
      includeGone: values.includeGone,
    })
  }

  const preview = async () => {
    feedback.begin()
    if (mode === 'filters' && !(await form.trigger([...FILTER_PREVIEW_FIELDS])))
      return
    const values = form.getValues()
    batch.preview({
      mode,
      reason: values.reason,
      includeGone: values.includeGone,
      conditions: values,
      candidates: candidates.items,
      picks: candidates.picks,
      anomalyLogIDs,
    })
  }

  return (
    <section className='flex min-w-0 flex-col gap-4'>
      {view && (
        <p className='text-muted-foreground text-sm break-words'>
          {view.reason}
        </p>
      )}
      {errorKey && (
        <Alert variant='destructive'>
          <AlertDescription className='break-words'>
            {t(errorKey)}
          </AlertDescription>
        </Alert>
      )}
      {!view && !batches && (
        <Form {...form}>
          <fieldset disabled={busy} className='flex min-w-0 flex-col gap-4'>
            <Tabs
              value={mode}
              onValueChange={(value) => setMode(value as RefundMode)}
            >
              <TabsList className='flex h-auto flex-wrap'>
                <TabsTrigger value='filters'>
                  {t('Filter conditions')}
                </TabsTrigger>
                <TabsTrigger value='manual'>{t('Manual return')}</TabsTrigger>
                <TabsTrigger value='anomalies'>
                  {t('Billing anomalies')}
                </TabsTrigger>
              </TabsList>
            </Tabs>
            {mode === 'anomalies' && (
              <BillingAnomalyPanel
                disabled={busy}
                onRefund={(logIDs) => {
                  // 按日志 ID 预览；异常记录多为客户端断开，默认一并纳入。
                  setAnomalyLogIDs(logIDs)
                  form.setValue('includeGone', true)
                  toast.info(
                    t('{{count}} records added; enter a reason and preview', {
                      count: logIDs.length,
                    })
                  )
                }}
              />
            )}
            {mode === 'filters' && <FilterConditionsForm />}
            {mode === 'manual' && (
              <>
                <ManualConditionsForm
                  candidates={candidates.candidates}
                  pickedCount={candidates.pickedCount}
                  eligibleCount={candidates.eligible.length}
                  onConditionsChange={candidates.reset}
                  onLoad={() => void loadCandidates()}
                />
                {(candidates.candidates || candidates.loading) && (
                  <CandidateTable
                    key={candidates.loadSeq}
                    items={candidates.items}
                    eligible={candidates.eligible}
                    picks={candidates.picks}
                    loading={candidates.loading}
                    onPicksChange={candidates.updatePicks}
                  />
                )}
              </>
            )}
            {mode === 'anomalies' && anomalyLogIDs.length > 0 && (
              <Alert>
                <AlertDescription className='flex flex-wrap items-center gap-2'>
                  {t('{{count}} records added; enter a reason and preview', {
                    count: anomalyLogIDs.length,
                  })}
                  <Button
                    variant='link'
                    className='h-auto p-0'
                    onClick={() => setAnomalyLogIDs([])}
                  >
                    {t('Clear')}
                  </Button>
                </AlertDescription>
              </Alert>
            )}
            {previewControls && (
              <CommonConditionsForm onIncludeGoneChange={candidates.reset} />
            )}
          </fieldset>
        </Form>
      )}
      {batches && (
        <HistoryTable batches={batches} busy={busy} onOpen={batch.open} />
      )}
      {view && (
        <>
          <PreviewSummary
            view={view}
            busy={busy}
            onRefresh={() => batch.open(view.id)}
          />
          <PreviewItemsTable
            view={view}
            itemFilter={batch.itemFilter}
            onItemFilterChange={batch.setItemFilter}
            resetKey={batch.viewSeq}
          />
          <ExecuteConfirm
            view={view}
            confirmed={batch.confirmed}
            busy={busy}
            onConfirmedChange={batch.setConfirmed}
          />
        </>
      )}
      <div className='flex flex-wrap items-center justify-end gap-2'>
        <Button
          variant='ghost'
          disabled={busy}
          onClick={() => void history.load()}
        >
          <History data-icon='inline-start' />
          {t('Refund batches')}
        </Button>
        {(view || batches) && (
          <Button
            variant='outline'
            disabled={busy}
            onClick={() => {
              batch.back()
              feedback.begin()
            }}
          >
            {t('Back')}
          </Button>
        )}
        {view && (
          <Button
            variant='outline'
            disabled={busy}
            onClick={() => downloadRefund(view)}
          >
            <Download data-icon='inline-start' />
            {t('Export')}
          </Button>
        )}
        {!view && !batches && previewControls && (
          <Button
            disabled={isPreviewDisabled({
              busy,
              reason,
              mode,
              pickedCount: candidates.pickedCount,
            })}
            onClick={() => void preview()}
          >
            {busy && <Loader2 className='animate-spin' />}
            {t('Preview')}
          </Button>
        )}
        <ExecuteButton
          view={view}
          confirmed={batch.confirmed}
          busy={busy}
          onExecute={batch.execute}
        />
      </div>
    </section>
  )
}
