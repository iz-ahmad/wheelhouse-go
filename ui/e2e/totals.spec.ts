import type { Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn, test } from './fixtures'

const totalsOf = '**/resources/products/totals*'

/** The row under the list, whose name says which records it adds up. */
const footer = (page: Page) => page.getByRole('row').filter({ has: page.getByRole('rowheader') })
const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')
const range = (page: Page) => page.getByRole('navigation', { name: 'Pagination' }).getByText(/of \d/)
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

async function open(page: Page, server: string | undefined, path = '/products') {
  await signIn(page, 'admin', server)
  await page.goto(`${server ?? ''}/admin${path}`)
  await expect(rows(page).first()).toBeVisible()
}

interface Records {
  data: { cells: Record<string, { value: string | null; currency?: string }> }[]
  has_more: boolean
}

test('totals cover every page', async ({ page }) => {
  await open(page, undefined)
  let stock = 0
  let euros = 0
  let priced = 0
  for (let at = 1, more = true; more; at++) {
    const answer = (await (await page.request.get(`/admin/api/v1/resources/products/records?per_page=100&page=${at}`)).json()) as Records
    for (const { cells } of answer.data) {
      stock += Number(cells.stock?.value ?? 0)
      if (cells.price?.currency === 'EUR' && cells.price.value !== null) {
        euros += Number(cells.price.value)
        priced++
      }
    }
    more = answer.has_more
  }
  const money = (cents: number) => new Intl.NumberFormat('en', { style: 'currency', currency: 'EUR' }).format(cents / 100)

  await expect(footer(page)).toContainText('All 128 products')
  await expect(footer(page)).toContainText(`Sum ${new Intl.NumberFormat('en').format(stock)}`)
  await expect(footer(page)).toContainText(`Sum ${money(euros)}`)
  await expect(footer(page)).toContainText(`Average ${money(Math.round(euros / priced))}`)
  // Each currency has its own line.
  await expect(footer(page)).toContainText('¥1,800')
  await expect(footer(page)).toContainText(/KWD\s4\.250/)
  const whole = await footer(page).innerText()

  await button(page, 'Next').click()
  await expect(range(page)).toHaveText('26–50 of 128')
  expect(await footer(page).innerText()).toBe(whole)
  await expectAccessible(page)
  await footer(page).scrollIntoViewIfNeeded()
  await shot(page, 'totals', 'footer')
})

test('a filter changes the totals', async ({ page }) => {
  await open(page, undefined, '/products?filter=category:1')

  await expect(footer(page)).toContainText('All 16 products')
  await expect(footer(page)).toContainText('Sum 1,140')
  await expect(footer(page)).toContainText('Sum €2,107.20')
  await expect(footer(page)).toContainText('Average €131.70')
  await page.getByRole('button', { name: 'Remove filter: Category' }).click()
  await expect(footer(page)).toContainText('All 128 products')
  await expect(footer(page)).not.toContainText('Sum 1,140')
})

test('old totals never stand under new rows', async ({ page }) => {
  await open(page, undefined, '/products?filter=category:1')
  await expect(footer(page)).toContainText('Sum 1,140')
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route(totalsOf, async (route) => {
    await held
    await route.continue()
  })

  await page.getByRole('button', { name: 'Remove filter: Category' }).click()
  await expect(range(page)).toHaveText('1–25 of 128')
  await expect(footer(page)).toContainText('All 128 products')
  await expect(footer(page)).not.toContainText('1,140')
  await settled(page)
  await footer(page).scrollIntoViewIfNeeded()
  await shot(page, 'totals', 'loading')
  release()
  await expect(footer(page)).toContainText('Sum')
})

test('totals follow an edit in a cell', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products?search=Jute+rug')
  await expect(footer(page)).toContainText('1 product')
  await expect(footer(page)).toContainText('Sum 39')

  await page.getByRole('button', { name: 'Edit Stock for Jute rug, 39', exact: true }).click()
  const input = page.getByRole('textbox', { name: 'Stock for Jute rug', exact: true })
  await expect(input).toHaveValue('39')
  await input.fill('12')
  await input.press('Enter')

  await expect(footer(page)).toContainText('Sum 12')
})

test('totals that fail leave the rows alone', async ({ page, problems }) => {
  problems.allowConsole(/status of 500/)
  await page.route(totalsOf, (route) => route.fulfill({ status: 500, json: { message: 'Server Error' } }))
  await open(page, undefined)

  await expect(page.getByText('Totals couldn’t be loaded.')).toBeVisible()
  await expect(rows(page)).toHaveCount(25)
  await expectAccessible(page)
  await page.getByText('Totals couldn’t be loaded.').scrollIntoViewIfNeeded()
  await shot(page, 'totals', 'failed')

  await page.unroute(totalsOf)
  await button(page, 'Retry').click()
  await expect(footer(page)).toContainText('All 128 products')
  await expect(footer(page)).toContainText('Sum')
})

test('hiding the columns hides their totals and asks for none', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await expect(footer(page)).toContainText('Sum')
  await page.getByRole('button', { name: 'Columns' }).click()
  const panel = page.getByRole('dialog', { name: 'Columns' })
  await expect(panel).toBeVisible()
  await settled(page)

  await panel.getByRole('checkbox', { name: 'Stock', exact: true }).uncheck()
  await expect(footer(page)).not.toContainText('Sum 8')
  await expect(footer(page)).toContainText('Average')
  // Choices are saved after the last click, so the first one's answer may still be coming.
  const saved = page.waitForResponse(
    (response) => response.request().method() === 'PUT' && response.request().postDataJSON()?.columns?.price === false,
  )
  await panel.getByRole('checkbox', { name: 'Price', exact: true }).uncheck()
  await expect(footer(page)).toHaveCount(0)
  await saved

  let asked = 0
  page.on('request', (request) => {
    if (request.url().includes('/totals')) asked++
  })
  await page.reload()
  await expect(rows(page).first()).toBeVisible()
  await page.waitForLoadState('networkidle')
  await expect(footer(page)).toHaveCount(0)
  expect(asked).toBe(0)
})

test('totals fit a phone', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await open(page, undefined, '/products?filter=category:1')

  await expect(footer(page)).toContainText('Sum €2,107.20')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await expectAccessible(page)
  // The figures, which are off to the side of a list this narrow.
  await footer(page).getByText('€2,107.20').scrollIntoViewIfNeeded()
  await expect(footer(page).getByText('€2,107.20')).toBeInViewport()
  await shot(page, 'totals', 'phone')
})

// The search service may answer the rows and fail for the totals.
test('totals of another search than the rows are asked for again, then left out', async ({ page }) => {
  let asked = 0
  await page.route(totalsOf, async (route) => {
    asked++
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), search_fallback: true } })
  })

  await open(page, undefined, '/products?search=Jute+rug')

  await expect.poll(() => asked).toBe(2)
  await expect(footer(page)).toHaveCount(0)
  await page.waitForLoadState('networkidle')
  expect(asked).toBe(2)
})

test('totals that can’t be read again don’t stay under newer rows', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 500/)
  await open(page, ownServer, '/products?search=Jute+rug')
  await expect(footer(page)).toContainText('Sum 39')
  await page.route(totalsOf, (route) => route.fulfill({ status: 500, json: { message: 'Server Error' } }))

  await page.getByRole('button', { name: 'Edit Stock for Jute rug, 39', exact: true }).click()
  const input = page.getByRole('textbox', { name: 'Stock for Jute rug', exact: true })
  await expect(input).toHaveValue('39')
  await input.fill('12')
  await input.press('Enter')

  await expect(page.getByText('Totals couldn’t be loaded.')).toBeVisible()
  await expect(page.getByRole('table')).not.toContainText('Sum 39')
  await page.unroute(totalsOf)
  await button(page, 'Retry').click()
  await expect(footer(page)).toContainText('Sum 12')
})

test('the totals’ row keeps to the columns above it while the list is scrolled', async ({ page }) => {
  await page.setViewportSize({ width: 700, height: 740 })
  await open(page, undefined)
  await expect(footer(page)).toContainText('All 128 products')
  const columns = page.getByRole('columnheader')
  const cells = footer(page).getByRole('cell')
  // One for each column, also to someone who hears the table.
  await expect(cells).toHaveCount((await columns.count()) - 1)

  await page.getByRole('region', { name: 'Products' }).evaluate((area) => area.scrollBy(120, 0))

  const x = async (cell: typeof cells) => (await cell.boundingBox())!.x
  expect(await x(cells.first())).toBeCloseTo(await x(columns.first()), 0)
  expect(await x(cells.last())).toBeCloseTo(await x(columns.last()), 0)
})
