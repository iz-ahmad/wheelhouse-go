import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

// The sample's events: 30,000, newest first, paged by cursor and counted up to
// 10,000. Every seventh is an error.
const newest = 'Order 31000 was placed'
const onPageTwo = 'Sign-in 30975 from the web'
const many = 'More than 10,000 match. Narrow the list first.'

const pages = (page: Page) => page.getByRole('navigation', { name: 'Pagination' })
const next = (page: Page) => pages(page).getByRole('button', { name: 'Next' })
const previous = (page: Page) => pages(page).getByRole('button', { name: 'Previous' })
const firstRow = (page: Page) => page.getByRole('table').getByRole('row').nth(1)
const tabs = (page: Page) => page.getByRole('navigation', { name: 'Events' })
const bar = (page: Page) => page.getByRole('region', { name: 'Selection' })
const all = (page: Page) => page.getByRole('checkbox', { name: 'Select all on this page' })
const query = (page: Page) => new URL(page.url()).searchParams

async function open(page: Page, path = '/events') {
  await signIn(page, 'admin')
  await page.goto(`/admin${path}`)
  await expect(firstRow(page)).toBeVisible()
}

test('pages of a large list, forward and back', async ({ page }) => {
  await open(page)

  await expect(firstRow(page)).toContainText(newest)
  await expect(pages(page)).toContainText('25 of 10,000+')
  await expect(previous(page)).toBeDisabled()
  await expectAccessible(page)
  await shot(page, 'large', 'list')

  await next(page).click()
  await expect(firstRow(page)).toContainText(onPageTwo)
  expect(query(page).get('cursor')).toBeTruthy()
  expect(query(page).has('page')).toBe(false)
  await expect(pages(page)).toContainText('25 of 10,000+')
  await pages(page).scrollIntoViewIfNeeded()
  await shot(page, 'large', 'second-page')

  await previous(page).click()
  await expect(firstRow(page)).toContainText(newest)

  // Back returns to the page before.
  await page.goBack()
  await expect(firstRow(page)).toContainText(onPageTwo)
})

test('a new filter starts at the first page', async ({ page }) => {
  await open(page)
  const changes: [string, () => Promise<void>][] = [
    ['sort', () => page.getByRole('columnheader').getByRole('button', { name: /^Duration/ }).click()],
    ['tab', () => tabs(page).getByRole('link', { name: /^Errors/ }).click()],
    ['per_page', async () => void (await pages(page).getByRole('combobox', { name: 'Rows per page' }).selectOption('50'))],
  ]

  for (const [name, change] of changes) {
    await next(page).click()
    await expect(previous(page)).toBeEnabled()
    expect(query(page).has('cursor'), name).toBe(true)
    await change()
    await expect(previous(page)).toBeDisabled()
    expect(query(page).has('cursor'), name).toBe(false)
    expect(query(page).has(name), name).toBe(true)
  }
})

test('an address with a cursor opens the same page', async ({ page }) => {
  await open(page)
  await next(page).click()
  await expect(firstRow(page)).toContainText(onPageTwo)

  await page.reload()

  await expect(firstRow(page)).toContainText(onPageTwo)
  await expect(previous(page)).toBeEnabled()
})

test('10,000+ is said in the list, the tabs and the menu', async ({ page, isMobile }) => {
  await open(page)

  await expect(pages(page)).toContainText('25 of 10,000+')
  await expect(tabs(page).getByRole('link', { name: /^All\s*10,000\+$/ })).toBeVisible()
  await expect(tabs(page).getByRole('link', { name: /^Errors\s*4,285$/ })).toBeVisible()
  // A total of what is under them says so, and not a number it isn't.
  await expect(page.getByRole('table').getByText('All matching')).toBeVisible()
  if (isMobile) await page.getByRole('button', { name: 'Open menu' }).click()
  await expect(page.getByRole('link', { name: /^Events\s*10,000\+$/ })).toBeVisible()
})

test('select all in a list without a total', async ({ page }) => {
  // A panel without a queue, which stops at what the page can run.
  await page.route('**/api/v1/resources/events', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), most_matching: 10_000 } })
  })
  await page.route('**/api/v1/resources/events/matching*', async (route) => {
    const response = await route.fetch()
    const json = (await response.json()) as { count: number; more: boolean }
    await route.fulfill({ response, json: json.count > 10_000 ? { count: 10_000, more: true } : json })
  })
  await open(page)

  await all(page).check()
  await expect(bar(page)).toContainText(many)

  // With few enough, the number is known.
  await page.goto('/admin/events?filter=kind:error')
  await all(page).check()
  await expect(bar(page).getByRole('button', { name: 'Select all 4,285' })).toBeVisible()

  // And a list that isn't counted asks first.
  await page.route('**/api/v1/resources/events/records?*', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), total: null, total_capped: false } })
  })
  await page.reload()
  await expect(pages(page)).toContainText('25 events')
  await all(page).check()
  await bar(page).getByRole('button', { name: 'Select all that match' }).click()
  await expectAccessible(page)
  await shot(page, 'large', 'counted')
  await bar(page).getByRole('button', { name: 'Select all 4,285' }).click()
  await expect(bar(page)).toContainText('4,285 selected')

  await page.goto('/admin/events')
  await all(page).check()
  await bar(page).getByRole('button', { name: 'Select all that match' }).click()
  await expect(bar(page)).toContainText(many)
  await expect(bar(page).getByText(many)).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'large', 'too-many')
})

test('only the keyboard', async ({ page }) => {
  await open(page)

  await next(page).focus()
  await page.keyboard.press('Enter')
  await expect(firstRow(page)).toContainText(onPageTwo)
  await expect(next(page)).toBeFocused()

  await previous(page).focus()
  await page.keyboard.press('Enter')
  await expect(firstRow(page)).toContainText(newest)
  // It has just run out, and keeps the focus.
  await expect(previous(page)).toBeFocused()
})

// "25 of 10,000+" is the same on every page, so it has to go and come back.
test('turning a page is said aloud', async ({ page }) => {
  await open(page)
  // The list's own announcement is its last.
  const said = page.getByRole('main').getByRole('status').last()
  await expect(said).toHaveText(/25 of 10,000\+/)
  let answer = () => {}
  const held = new Promise<void>((resolve) => (answer = resolve))
  await page.route('**/api/v1/resources/events/records?*cursor=*', async (route) => {
    await held
    await route.continue()
  })

  await next(page).click()
  await expect(said).toHaveText('')

  answer()
  await expect(firstRow(page)).toContainText(onPageTwo)
  await expect(said).toHaveText(/25 of 10,000\+/)
})

test('counting what matches notices that the session ended', async ({ page, problems }) => {
  problems.allowConsole(/status of 401/)
  await open(page)
  await page.route('**/api/v1/resources/events/records?*', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), total: null, total_capped: false } })
  })
  await page.route('**/api/v1/resources/events/matching*', (route) => route.fulfill({ status: 401, json: { message: 'Unauthenticated.' } }))
  await page.reload()
  await expect(pages(page)).toContainText('25 events')

  await all(page).check()
  await bar(page).getByRole('button', { name: 'Select all that match' }).click()

  // Nothing is unsaved, so the page itself says it.
  await expect(page.getByRole('alert')).toContainText('Your session has ended.')
})

test('with a queue, more than a capped total counts first', async ({ page }) => {
  await open(page)
  await all(page).check()

  await bar(page).getByRole('button', { name: 'Select all that match' }).click()

  await bar(page).getByRole('button', { name: 'Select all 30,000' }).click()
  await expect(bar(page)).toContainText('30,000 selected')
})
