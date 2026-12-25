/*
 * eflow: pick which of the channel's current models to keep (adapted from
 * upstream dialogs/configure-models-dialog.tsx; the plugin tab is not ported).
 * Mount it per opening: unchecked models stay listed until it closes.
 */
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { UpstreamModelSelection } from '../upstream-model-selection'

type ConfigureModelsDialogProps = {
  open: boolean
  models: string[]
  onOpenChange: (open: boolean) => void
  onApply: (models: string[]) => void
  /** Called after the selection is applied when a redirect is started. */
  onRedirect?: (model: string) => void
}

export function ConfigureModelsDialog(props: ConfigureModelsDialogProps) {
  const { t } = useTranslation()
  const [initialModels] = useState(props.models)
  const [selected, setSelected] = useState(initialModels)
  const onRedirect = props.onRedirect
  // Redirecting keeps the current picks and makes sure the redirected model
  // stays listed, otherwise its alias could never be called.
  const handleRedirect = onRedirect
    ? (model: string) => {
        props.onApply(
          selected.includes(model) ? selected : [...selected, model]
        )
        props.onOpenChange(false)
        onRedirect(model)
      }
    : undefined

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle>{t('Configure Models')}</DialogTitle>
          <DialogDescription>
            {t('Select the models to keep in this channel.')}
          </DialogDescription>
        </DialogHeader>
        <UpstreamModelSelection
          models={initialModels}
          selected={selected}
          existingModels={initialModels}
          onChange={setSelected}
          onRedirectModel={handleRedirect}
          showChanges={false}
          summaryText={t('Current models: {{count}}', {
            count: initialModels.length,
          })}
        />
        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={() => {
              props.onApply(selected)
              props.onOpenChange(false)
            }}
          >
            {t('Apply')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
