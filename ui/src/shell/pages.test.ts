import { describe, expect, it } from 'vitest'
import type { NavigationItem } from '../api/queries'
import { inMenuOrder, matchingPages } from './pages'

const page = (label: string, group = ''): NavigationItem => ({
  slug: label.toLowerCase(),
  label,
  singular: label,
  group,
  icon: 'table',
  count: false,
  can_create: false,
  actions: [],
})
const labels = (items: NavigationItem[]) => items.map((item) => item.label)
const items = [page('Products', 'Shop'), page('Categories'), page('Cafés', 'Places'), page('Customers', 'People'), page('Orders', 'Shop')]

describe('the order of the menu', () => {
  it('puts the ungrouped first, then each group as it first appears', () => {
    expect(labels(inMenuOrder(items))).toEqual(['Categories', 'Products', 'Orders', 'Cafés', 'Customers'])
  })
})

describe('the pages that match', () => {
  it('lists every page for a blank text, in the menu’s order', () => {
    expect(labels(matchingPages(items, '  '))).toEqual(labels(inMenuOrder(items)))
  })

  it('matches a label or a group, ignoring case', () => {
    expect(labels(matchingPages(items, 'ORD'))).toEqual(['Orders'])
    expect(labels(matchingPages(items, 'shop'))).toEqual(['Products', 'Orders'])
    expect(labels(matchingPages(items, 'zzz'))).toEqual([])
  })

  it('ignores accents, in the text and in the label', () => {
    expect(labels(matchingPages(items, 'cafe'))).toEqual(['Cafés'])
    expect(labels(matchingPages(items, 'prödu'))).toEqual(['Products'])
  })

  it('puts the labels that start with the text first', () => {
    expect(labels(matchingPages(items, 'c'))).toEqual(['Categories', 'Cafés', 'Customers', 'Products'])
  })
})
