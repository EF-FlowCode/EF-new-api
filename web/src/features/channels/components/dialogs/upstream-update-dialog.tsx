import { useMemo, useState } from 'react'
import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
import { ScrollArea } from '@/components/ui/scroll-area'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import type { ChannelUpstreamUpdateState } from '../../hooks/use-channel-upstream-updates'

type UpstreamUpdateDialogProps = {
  upstream: ChannelUpstreamUpdateState
}

function ModelChangeList(props: { title: string; models: string[] }) {
  const { t } = useTranslation()
  return (
    <section aria-label={props.title} className='min-w-0 space-y-2'>
      <h3 className='text-sm font-medium'>
        {props.title} ({props.models.length})
      </h3>
      {props.models.length ? (
        <ul className='max-h-40 space-y-1 overflow-y-auto rounded-md border p-3 font-mono text-xs break-all'>
          {props.models.map((model) => (
            <li key={model}>{model}</li>
          ))}
        </ul>
      ) : (
        <p className='text-muted-foreground text-sm'>{t('None')}</p>
      )}
    </section>
  )
}

function ModelPicker(props: {
  models: string[]
  selected: string[]
  onChange: (models: string[]) => void
  emptyText: string
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const selectedSet = useMemo(() => new Set(props.selected), [props.selected])
  const filtered = useMemo(() => {
    const keyword = search.trim().toLowerCase()
    return keyword
      ? props.models.filter((model) => model.toLowerCase().includes(keyword))
      : props.models
  }, [props.models, search])
  const allVisibleSelected =
    filtered.length > 0 && filtered.every((model) => selectedSet.has(model))

  const toggleModel = (model: string) => {
    if (props.disabled) return
    props.onChange(
      selectedSet.has(model)
        ? props.selected.filter((item) => item !== model)
        : [...props.selected, model]
    )
  }

  const toggleAllVisible = () => {
    if (props.disabled) return
    if (allVisibleSelected) {
      const visible = new Set(filtered)
      props.onChange(props.selected.filter((model) => !visible.has(model)))
      return
    }
    const next = new Set(props.selected)
    filtered.forEach((model) => next.add(model))
    props.onChange(props.models.filter((model) => next.has(model)))
  }

  return (
    <div className='space-y-3'>
      <div className='relative'>
        <Search className='text-muted-foreground absolute top-2.5 left-2.5 h-4 w-4' />
        <Input
          placeholder={t('Search models...')}
          className='pl-8'
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </div>
      {filtered.length > 0 && (
        <label className='flex w-fit cursor-pointer items-center gap-2'>
          <Checkbox
            checked={allVisibleSelected}
            disabled={props.disabled}
            onCheckedChange={toggleAllVisible}
          />
          <span className='text-muted-foreground text-xs'>
            {t('Select All Visible')}
          </span>
        </label>
      )}
      <ScrollArea className='h-[260px] rounded-md border p-2'>
        {filtered.length > 0 ? (
          <div className='space-y-1'>
            {filtered.map((model) => (
              <label
                key={model}
                className='hover:bg-accent flex cursor-pointer items-center gap-2 rounded px-2 py-1.5'
              >
                <Checkbox
                  checked={selectedSet.has(model)}
                  disabled={props.disabled}
                  onCheckedChange={() => toggleModel(model)}
                />
                <span className='truncate text-sm'>{model}</span>
              </label>
            ))}
          </div>
        ) : (
          <p className='text-muted-foreground py-8 text-center text-sm'>
            {props.models.length === 0
              ? props.emptyText
              : t('No matching results')}
          </p>
        )}
      </ScrollArea>
    </div>
  )
}

export function UpstreamUpdateDialog(props: UpstreamUpdateDialogProps) {
  if (!props.upstream.showModal || !props.upstream.channel) return null
  // Each preview gets fresh selections, including when detection finishes or
  // another channel is opened. Keeping a hidden dialog mounted retained stale state.
  return (
    <UpstreamUpdateSession
      key={`${props.upstream.previewVersion}-${props.upstream.result ? 'result' : 'preview'}`}
      upstream={props.upstream}
    />
  )
}

function UpstreamUpdateSession(props: UpstreamUpdateDialogProps) {
  const { t } = useTranslation()
  const upstream = props.upstream
  const [activeTab, setActiveTab] = useState(upstream.preferredTab)
  // Additions and removals both require explicit approval.
  const [selectedAdd, setSelectedAdd] = useState<string[]>([])
  const [selectedRemove, setSelectedRemove] = useState<string[]>([])
  const [confirmOpen, setConfirmOpen] = useState(false)
  const result = upstream.result
  const hasChanges =
    upstream.addModels.length > 0 || upstream.removeModels.length > 0
  const isPreview = !upstream.detectLoading && !upstream.detectError && !result
  const channelLabel = `#${upstream.channel?.id} ${upstream.channel?.name ?? ''}`
  const summary = t('Add {{added}} models and remove {{removed}} models', {
    added: selectedAdd.length,
    removed: selectedRemove.length,
  })

  return (
    <>
      <Dialog open onOpenChange={(open) => !open && upstream.closeModal()}>
        <DialogContent
          className='sm:max-w-lg'
          showCloseButton={!upstream.applyLoading}
        >
          <DialogHeader>
            <DialogTitle className='pr-6 leading-snug'>
              {result
                ? t('Update results')
                : t('Preview upstream model changes')}
            </DialogTitle>
            <DialogDescription className='break-all'>
              {channelLabel}
              {isPreview && (
                <span className='mt-1 block'>
                  {t(
                    'New models require approval. Missing models keep their routes until removal is confirmed.'
                  )}
                </span>
              )}
            </DialogDescription>
          </DialogHeader>

          <div className='max-h-[65vh] min-w-0 space-y-4 overflow-y-auto'>
            {upstream.detectLoading && (
              <LoadingState
                className='py-10'
                message={t(
                  'Checking upstream models. Channel models will only change after confirmation.'
                )}
              />
            )}
            {upstream.detectError && (
              <ErrorState
                className='min-h-[200px]'
                title={t('Detection failed')}
                description={upstream.detectError}
                onRetry={() => upstream.detectChannelUpdates(upstream.channel)}
              />
            )}
            {result && (
              <>
                <Alert>
                  <AlertTitle>{t('Update completed')}</AlertTitle>
                  <AlertDescription>
                    {t(
                      'The server returned the following result. Unselected models remain pending.'
                    )}
                  </AlertDescription>
                </Alert>
                <ModelChangeList
                  title={t('Added models')}
                  models={result.addedModels}
                />
                <ModelChangeList
                  title={t('Removed models')}
                  models={result.removedModels}
                />
                <ModelChangeList
                  title={t('Still pending addition')}
                  models={result.remainingModels}
                />
                <ModelChangeList
                  title={t('Still pending removal')}
                  models={result.remainingRemoveModels}
                />
              </>
            )}
            {isPreview && (
              <>
                <p className='text-muted-foreground text-sm'>
                  {t(
                    'Review the model changes before applying. Unselected models stay unchanged and will not be ignored.'
                  )}
                </p>
                {upstream.applyError && (
                  <Alert variant='destructive'>
                    <AlertTitle>
                      {t('Unable to confirm the update result')}
                    </AlertTitle>
                    <AlertDescription>
                      <p>{upstream.applyError}</p>
                      <p>
                        {t(
                          'Refresh the preview before trying again; some changes may already have been saved.'
                        )}
                      </p>
                    </AlertDescription>
                  </Alert>
                )}
                {hasChanges ? (
                  <>
                    <p className='text-sm font-medium' aria-live='polite'>
                      {summary}
                    </p>
                    <Tabs
                      value={activeTab}
                      onValueChange={(value) =>
                        setActiveTab(value as 'add' | 'remove')
                      }
                    >
                      <TabsList className='grid w-full grid-cols-2'>
                        <TabsTrigger value='add' className='gap-1'>
                          {t('Add Models')}
                          <StatusBadge
                            variant='neutral'
                            className='ml-1'
                            copyable={false}
                          >
                            {selectedAdd.length}/{upstream.addModels.length}
                          </StatusBadge>
                        </TabsTrigger>
                        <TabsTrigger value='remove' className='gap-1'>
                          {t('Remove Models')}
                          <StatusBadge
                            variant='neutral'
                            className='ml-1'
                            copyable={false}
                          >
                            {selectedRemove.length}/
                            {upstream.removeModels.length}
                          </StatusBadge>
                        </TabsTrigger>
                      </TabsList>
                      <TabsContent value='add'>
                        <ModelPicker
                          models={upstream.addModels}
                          selected={selectedAdd}
                          onChange={setSelectedAdd}
                          emptyText={t('No models to add')}
                          disabled={upstream.applyLoading}
                        />
                      </TabsContent>
                      <TabsContent value='remove' className='space-y-3'>
                        <Alert variant='destructive'>
                          <AlertDescription>
                            {t(
                              'Removed models will no longer be available through this channel. Select removals explicitly.'
                            )}
                          </AlertDescription>
                        </Alert>
                        <ModelPicker
                          models={upstream.removeModels}
                          selected={selectedRemove}
                          onChange={setSelectedRemove}
                          emptyText={t('No models to remove')}
                          disabled={upstream.applyLoading}
                        />
                      </TabsContent>
                    </Tabs>
                  </>
                ) : (
                  <p className='text-muted-foreground py-8 text-center text-sm'>
                    {t(
                      'No processable upstream model updates for this channel'
                    )}
                  </p>
                )}
              </>
            )}
          </div>

          <DialogFooter className='sm:flex-wrap'>
            <Button
              variant='outline'
              onClick={upstream.closeModal}
              disabled={upstream.applyLoading}
            >
              {isPreview && hasChanges ? t('Cancel') : t('Close')}
            </Button>
            {isPreview && (
              <>
                <Button
                  variant='outline'
                  onClick={() =>
                    upstream.detectChannelUpdates(upstream.channel)
                  }
                  disabled={upstream.applyLoading}
                >
                  {t('Refresh preview')}
                </Button>
                <Button
                  onClick={() => setConfirmOpen(true)}
                  disabled={
                    upstream.applyLoading ||
                    !!upstream.applyError ||
                    (!selectedAdd.length && !selectedRemove.length)
                  }
                >
                  {t('Review selected changes')}
                </Button>
              </>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={confirmOpen && !result}
        onOpenChange={(open) => !upstream.applyLoading && setConfirmOpen(open)}
        title={t('Confirm model changes')}
        desc={
          <>
            <span className='break-all'>{channelLabel}</span>
            <p>{summary}</p>
          </>
        }
        confirmText={
          upstream.applyLoading ? t('Applying...') : t('Apply selected changes')
        }
        destructive={selectedRemove.length > 0}
        isLoading={upstream.applyLoading}
        className='max-h-[calc(100vh-2rem)] overflow-y-auto'
        handleConfirm={async () => {
          await upstream.applyUpdates({
            addModels: selectedAdd,
            removeModels: selectedRemove,
          })
          setConfirmOpen(false)
        }}
      >
        <ModelChangeList title={t('Add Models')} models={selectedAdd} />
        <ModelChangeList title={t('Remove Models')} models={selectedRemove} />
      </ConfirmDialog>
    </>
  )
}
