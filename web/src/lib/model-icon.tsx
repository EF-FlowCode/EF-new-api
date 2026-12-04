import { useCallback, useEffect, useState } from 'react'
import { toc } from '@lobehub/icons/es/toc'
import typeSafeIcon from '@/assets/brand-icons/typesafe.png'
import { IconWan } from '@/assets/custom/icon-wan'
import {
  importIconVariant,
  renderLobeIconFallback,
  type IconModule,
} from './lobe-icon'
import { parseLobeIconSpec } from './lobe-icon-spec'

const ICON_IDS = new Set(toc.map((icon) => icon.id))
const CATALOG_ICONS = new Map<string, Promise<IconModule>>()

function CatalogIconCandidate(props: {
  icon: string
  size: number
  onError: () => void
}) {
  const { icon, size, onError } = props
  const [loaded, setLoaded] = useState<IconModule | null>(null)
  const asset =
    /^\/api\/model-catalog\/assets\/[a-f0-9]{64}$/.test(icon) ||
    /^data:image\/(png|jpeg);base64,/.test(icon)
  useEffect(() => {
    if (asset || icon === 'TypeSafe' || icon === 'Wan') return
    const spec = parseLobeIconSpec(icon, size, (id) => ICON_IDS.has(id))
    if (!spec) {
      onError()
      return
    }
    let active = true
    const key = `${spec.baseKey}.${spec.variant}`
    let promise = CATALOG_ICONS.get(key)
    if (!promise) {
      promise = importIconVariant(spec.baseKey, spec.variant)
      CATALOG_ICONS.set(key, promise)
    }
    promise.then(
      (module) => {
        if (active) setLoaded(module)
      },
      () => {
        if (active) onError()
      }
    )
    return () => {
      active = false
    }
  }, [asset, icon, size, onError])
  if (asset || icon === 'TypeSafe')
    return (
      <img
        src={asset ? icon : typeSafeIcon}
        width={size}
        height={size}
        alt=''
        onError={onError}
      />
    )
  if (icon === 'Wan') return <IconWan size={size} />
  if (!loaded) return renderLobeIconFallback(icon, size)
  const Icon = loaded.default
  const spec = parseLobeIconSpec(icon, size, (id) => ICON_IDS.has(id))
  return <Icon {...spec?.props} />
}

function IconSequence(props: { candidates: readonly string[]; size: number }) {
  const [index, setIndex] = useState(0)
  const advance = useCallback(() => setIndex((value) => value + 1), [])
  const icon = props.candidates[index]
  if (!icon) return renderLobeIconFallback('', props.size)
  return (
    <CatalogIconCandidate
      key={icon}
      icon={icon}
      size={props.size}
      onError={advance}
    />
  )
}

/** Try each validated candidate even if an asset/chunk fails at runtime. */
export function ModelIcon({
  candidates,
  size = 20,
  assets,
}: {
  candidates: readonly string[]
  size?: number
  assets?: Record<string, string>
}) {
  if (candidates.length === 0) return null
  const resolved = [
    ...new Set(
      candidates
        .filter(Boolean)
        .map(
          (icon) =>
            assets?.[icon.replace('/api/model-catalog/assets/', '')] ?? icon
        )
    ),
  ]
  return (
    <IconSequence
      key={JSON.stringify(resolved)}
      candidates={resolved}
      size={size}
    />
  )
}
