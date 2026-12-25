import { useTranslation } from 'react-i18next'
import { formatCreditedQuota } from '../lib/amount'
import { formatCreemPrice } from '../lib/format'
import type { CreemProduct } from '../types'

interface CreemProductsSectionProps {
  products: CreemProduct[]
  onProductSelect: (product: CreemProduct) => void
}

export function CreemProductsSection({
  products,
  onProductSelect,
}: CreemProductsSectionProps) {
  const { t } = useTranslation()

  return (
    <div className='grid grid-cols-[repeat(auto-fill,minmax(min(100%,9rem),1fr))] gap-2 sm:gap-3'>
      {products.map((product) => (
        <button
          key={product.productId}
          type='button'
          className='hover:border-foreground/50 focus-visible:ring-ring min-w-0 rounded-md border p-3 text-start transition-colors outline-none focus-visible:ring-2'
          onClick={() => onProductSelect(product)}
        >
          <span className='block text-sm font-medium break-words'>
            {product.name}
          </span>
          <span className='mt-1 block text-lg font-semibold tabular-nums'>
            {formatCreemPrice(product.price, product.currency)}
          </span>
          <span className='text-muted-foreground mt-1 block text-xs'>
            {t('Credited {{amount}}', {
              amount: formatCreditedQuota(product.quota, t),
            })}
          </span>
        </button>
      ))}
    </div>
  )
}
