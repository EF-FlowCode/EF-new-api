import type { TFunction } from 'i18next'

export function outcomeRateColumns(t: TFunction) {
  return [
    { key: 'complete_rate', label: t('Full success rate') },
    { key: 'interruption_rate', label: t('Interruption after output') },
    { key: 'client_cancel_rate', label: t('Client cancellation rate') },
  ] as const
}
