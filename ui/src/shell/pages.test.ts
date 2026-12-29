import { describe, expect, it } from 'vitest'
import type { NavigationItem } from '../api/queries'
import { inMenuOrder, matchingActions, matchingPages } from './pages'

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

describe('the actions that match', () => {
  const action = (name: string, label: string) => ({ name, label, icon: '', confirm: '', danger: false, form: false, bulk: false, queue: false })
  const shop: NavigationItem[] = [
    { ...page('Products'), singular: 'Product', can_create: true, actions: [action('sync', 'Sync stock')] },
    { ...page('Cafés'), singular: 'Café', can_create: true },
    page('Orders'),
  ]
  const create = (item: NavigationItem) => `New ${item.singular.toLowerCase()}`
  const found = (text: string) => matchingActions(shop, text, create).map((one) => one.label)

  it('offers none for a blank text, and in the menu’s order otherwise', () => {
    expect(found(' ')).toEqual([])
    expect(found('n')).toEqual(['New product', 'New café', 'Sync stock'])
  })

  it('matches a label or its resource, ignoring case and accents', () => {
    expect(found('CAFE')).toEqual(['New café'])
    expect(found('product')).toEqual(['New product', 'Sync stock'])
    expect(found('sync')).toEqual(['Sync stock'])
    expect(found('orders')).toEqual([])
  })

  it('says which resource and which action each is', () => {
    expect(matchingActions(shop, 'sync', create)).toEqual([
      { slug: 'products', label: 'Sync stock', resource: 'Products', icon: 'table', action: 'sync' },
    ])
  })
})
