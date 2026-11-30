import { fixedAmount, isFree, parsePrice } from '@/lib/price'
import { mentorTaxonomy } from '@/config/mentor-taxonomy'
import type { FiltersConfig } from '@/types'

const ecologicalCategories = mentorTaxonomy.map(({ label, tags }) => ({ label, tags: tags.map((tag) => tag.label) }))

/**
 * The bucket label a stored price falls into — the SAME six strings byPrice
 * uses, in the same order, first match wins. This is the price dimension
 * analytics events send (`mentor_price_tier`, and `trackFilterChange('price',
 * label)` already spoke this vocabulary): six stable values, where the raw
 * price would be an unbounded-feeling ~1002-value dimension that turns every
 * PostHog breakdown into a long tail. Free deliberately reports 'Free', not
 * '≤$50', even though it matches both buckets.
 */
export function priceTierLabel(price: string): string {
  for (const [label, matches] of Object.entries(filters.byPrice)) {
    if (matches(price)) return label
  }
  // Unreachable: byPrice's Negotiable bucket collects everything unparseable.
  return 'Negotiable'
}

const filters: FiltersConfig = {
  tags: ecologicalCategories.flatMap(category => category.tags),
  categories: ecologicalCategories,
  experience: {
    '2-5 years': '2-5',
    '5-10 years': '5-10',
    '10+ years': '10+',
  },
  // Price filter buckets. The bucket LABELS are deliberately unchanged from the
  // free-text era (D3): they are the values `trackFilterChange('price', label)`
  // sends to PostHog, so renaming one silently splits a funnel.
  //
  // The predicates no longer classify free text — `mentors.price` is a closed
  // grammar since D87, so each is an integer comparison via lib/price.
  byPrice: {
    Free: (price) => isFree(price),
    // Free is in the cheapest bucket, as it was before: a mentee filtering for
    // "up to $50" wants the free sessions too.
    '≤$50': (price) => {
      if (isFree(price)) return true
      const amount = fixedAmount(price)
      return amount !== null && amount <= 50
    },
    '$50–100': (price) => {
      const amount = fixedAmount(price)
      return amount !== null && amount > 50 && amount <= 100
    },
    '$100–200': (price) => {
      const amount = fixedAmount(price)
      return amount !== null && amount > 100 && amount <= 200
    },
    '$200+': (price) => {
      const amount = fixedAmount(price)
      return amount !== null && amount > 200
    },
    // A value that does not parse lands here rather than nowhere, which is
    // where the free-text classifier put it too. Nothing in the database should
    // reach this branch since mentors_price_chk, but a bucket that silently
    // drops a mentor from every filter is worse than one that over-collects.
    Negotiable: (price) => {
      const value = parsePrice(price)
      return value === null || value.kind === 'negotiable'
    },
  },
}

export default filters