import { useFormState, useWatch, type Control } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  CHANNEL_EDITOR_SECTIONS,
  getChannelEditorSectionStatus,
  type ChannelEditorSection,
  type ChannelEditorSectionState,
  type ChannelFormValues,
} from '../../lib'

function SectionStatusMark({ state }: { state: ChannelEditorSectionState }) {
  const { t } = useTranslation()
  if (state === 'default') return null
  const label =
    state === 'error'
      ? t('Has errors')
      : state === 'incomplete'
        ? t('Incomplete')
        : t('Configured')
  return (
    <>
      <span
        aria-hidden='true'
        data-state={state}
        className={cn(
          'size-1.5 shrink-0 rounded-full',
          state === 'error' && 'bg-destructive',
          state === 'incomplete' && 'bg-amber-500',
          state === 'configured' && 'bg-primary/60'
        )}
      />
      <span className='sr-only'>{label}</span>
    </>
  )
}

/**
 * The four editor tabs. Lives in its own component so that watching every
 * form value for the status marks re-renders only this strip.
 */
export function ChannelEditorTabsList({
  control,
  isEditing,
}: {
  control: Control<ChannelFormValues>
  isEditing: boolean
}) {
  const { t } = useTranslation()
  const values = useWatch({ control }) as ChannelFormValues
  const { errors } = useFormState({ control })
  const status = getChannelEditorSectionStatus(values, errors, isEditing)
  const labels: Record<ChannelEditorSection, string> = {
    connection: t('Connection & Models'),
    routing: t('Routing & Mapping'),
    request: t('Request & Response'),
    other: t('Other Settings'),
  }

  return (
    <TabsList className='grid h-auto w-full grid-cols-2 sm:grid-cols-4'>
      {CHANNEL_EDITOR_SECTIONS.map((section) => (
        <TabsTrigger key={section} value={section} className='gap-1.5 py-1.5'>
          <span className='truncate'>{labels[section]}</span>
          <SectionStatusMark state={status[section].state} />
        </TabsTrigger>
      ))}
    </TabsList>
  )
}
