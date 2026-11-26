import type { Block } from '../api/home'
import { DealGrid } from './DealGrid'
import { HeroBanner } from './HeroBanner'
import { ProductRail } from './ProductRail'

/**
 * Maps each block from GET /home to its component. The frontend knows
 * component kinds only, never which products, banners or order: that is
 * all data. Error blocks and kinds this build doesn't know render nothing,
 * so one failing block (or a new kind the backend shipped first) never
 * breaks the page.
 */
export function BlockRenderer({ block }: { block: Block }) {
  if (block.status !== 'ok') return null
  switch (block.component) {
    case 'hero_banner':
      return <HeroBanner data={block.data} />
    case 'product_rail':
      return <ProductRail title={block.title} data={block.data} />
    case 'deal_grid':
      return <DealGrid title={block.title} data={block.data} />
    default:
      return null
  }
}
