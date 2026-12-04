export interface ApiAddress {
  url: string
  route: string
  description?: string
}

/**
 * eflow: 按上游 585c4610e，密钥页可直接查看并复制后台配置的 API 地址；
 * 未配置时回退到服务器地址或当前域名。
 */
export function resolveApiAddresses(params: {
  items: ApiAddress[]
  serverAddress: unknown
  origin: string
  t: (key: string) => string
}): ApiAddress[] {
  const items = params.items.filter((item) => item.url?.trim())
  if (items.length) return items
  const serverAddress =
    typeof params.serverAddress === 'string' ? params.serverAddress.trim() : ''
  return [
    {
      url: serverAddress || params.origin,
      route: serverAddress
        ? params.t('Default API address')
        : params.t('Current domain'),
    },
  ]
}
