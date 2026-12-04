import { Route } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { REQUEST_ENDPOINT_TYPE_OPTIONS } from '../../constants'
import {
  type EndpointSupport,
  type GovernedEndpointSummary,
} from '../../lib/endpoint-support'

const CHANNEL_TYPE_CODEX = 57

type EndpointSupportSummaryProps = {
  support: EndpointSupport
  /** The manual override is set and replaces the automatic list. */
  overridden: boolean
  currentType: number
  /**
   * OpenAI / Anthropic: the three conversation endpoints are set only in the
   * channel list's Upstream Protocols, so this summary shows nothing for them.
   */
  governed?: GovernedEndpointSummary | null
  /** Governed endpoints a legacy stored override still blocks. */
  legacyGovernedBlocks?: string[]
  onEditRoutes: () => void
}

function endpointLabel(value: string): string {
  return (
    REQUEST_ENDPOINT_TYPE_OPTIONS.find((option) => option.value === value)
      ?.label ?? value
  )
}

export function EndpointSupportSummary({
  support,
  overridden,
  currentType,
  governed,
  legacyGovernedBlocks = [],
  onEditRoutes,
}: EndpointSupportSummaryProps) {
  const { t } = useTranslation()

  if (governed) {
    // A pre-three-state override may still block a conversation endpoint on an
    // undeclared channel; saving drops it, so say so before it happens.
    if (governed.declared || legacyGovernedBlocks.length === 0) return null
    return (
      <p className='text-destructive text-xs'>
        {t(
          'The saved manual override also blocks {{endpoints}}. The override no longer covers these entries, so saving removes that restriction; set them to Not served in Upstream Protocols instead.',
          {
            endpoints: legacyGovernedBlocks
              .map((endpoint) => t(endpointLabel(endpoint)))
              .join(', '),
          }
        )}
      </p>
    )
  }

  const endpoints = support.endpoints
  const description = (() => {
    switch (support.source) {
      case 'preset':
        return t('Fixed by the built-in route preset of this channel type.')
      case 'routes':
        return t(
          'Determined by the Advanced Custom routes. Requests for other endpoints are not routed to this channel.'
        )
      case 'legacy-custom':
        return t(
          'Custom channels without relay routes accept every endpoint. Add Advanced Custom routes to restrict them.'
        )
      default:
        if (overridden) {
          return t(
            'Automatic list for this channel type; replaced by the manual override below.'
          )
        }
        return endpoints === null
          ? t(
              'This channel type accepts every endpoint; requests are matched by model.'
            )
          : t(
              'Derived automatically from the channel type. Requests for other endpoints are routed to other channels.'
            )
    }
  })()

  return (
    <div className='bg-muted/40 space-y-2 rounded-lg border p-3'>
      <div className='flex flex-wrap items-center gap-1.5'>
        {endpoints === null ? (
          <Badge variant='secondary'>{t('All endpoints')}</Badge>
        ) : endpoints.length === 0 ? (
          <Badge variant='outline'>{t('No relay endpoints')}</Badge>
        ) : (
          endpoints.map((endpoint) => (
            <Badge
              key={endpoint}
              variant={overridden ? 'outline' : 'secondary'}
              className={overridden ? 'line-through opacity-70' : undefined}
            >
              {t(endpointLabel(endpoint))}
            </Badge>
          ))
        )}
        {(support.source === 'routes' ||
          support.source === 'legacy-custom') && (
          <Button
            type='button'
            variant='ghost'
            size='sm'
            className='ml-auto h-7'
            onClick={onEditRoutes}
          >
            <Route className='mr-1.5 size-3.5' aria-hidden='true' />
            {t('Edit routes')}
          </Button>
        )}
      </div>
      <p className='text-muted-foreground text-xs'>{description}</p>
      {support.source === 'type' && currentType === CHANNEL_TYPE_CODEX && (
        <p className='text-muted-foreground text-xs'>
          {t(
            'Chat Completions and Anthropic Messages are also accepted when the global Chat→Responses policy covers this channel.'
          )}
        </p>
      )}
    </div>
  )
}
