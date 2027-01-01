import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const palette = (page: Page) => page.getByRole('dialog', { name: 'Search pages and records' })
const input = (page: Page) => palette(page).getByRole('combobox', { name: 'Search' })
const option = (page: Page, name: string | RegExp) => palette(page).getByRole('option', { name })
const said = (page: Page) => palette(page).getByRole('status')
const button = (page: Page) => page.getByRole('banner').getByRole('button', { name: 'Search' })
const highlighted = (page: Page) => palette(page).locator('[role="option"][data-highlighted]')
const path = (page: Page) => new URL(page.url()).pathname
const searched = '**/admin/api/v1/search*'

// Each test has its own server, so the searches of one don't count for another.
async function open(page: Page, server: string, at = '/admin/products') {
  await signIn(page, 'admin', server)
  await page.goto(server + at)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

async function summon(page: Page) {
  await page.keyboard.press('Control+k')
  await expect(input(page)).toBeFocused()
}

test('Ctrl+K finds a record and opens it', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/customers')
  await summon(page)

  await input(page).fill('skillet')

  await expect(option(page, /Cast iron skillet/)).toBeVisible()
  await expect(said(page)).toContainText('Results: 1')
  await expectAccessible(page)
  await shot(page, 'palette', 'results')
  await page.keyboard.press('Enter')
  await expect(palette(page)).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Cast iron skillet' })).toBeFocused()
  expect(path(page)).toMatch(/^\/admin\/products\/\d+$/)
})

test('with nothing typed it lists the pages, in the menu’s order', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await summon(page)

  await expect(palette(page).getByRole('group', { name: 'Pages' }).getByRole('option')).toHaveText([
    'Categories',
    'Suppliers',
    'Tags',
    'Users',
    'Products',
    'Customers',
    'Events',
    'Notes',
  ])
  await expect(highlighted(page)).toHaveText('Categories')
  await expectAccessible(page)
  await shot(page, 'palette', 'pages')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expectAccessible(page)
})

test('typing part of a name goes to a page without the server', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/api\/v1\/search/)
  await page.route(searched, (route) => route.abort())
  await open(page, ownServer)
  await summon(page)

  await input(page).fill('cust')
  await expect(option(page, 'Customers')).toBeVisible()
  await page.keyboard.press('Enter')

  await expect(page.getByRole('heading', { level: 1, name: 'Customers' })).toBeFocused()
  expect(path(page)).toBe('/admin/customers')
})

test('a late answer for earlier text is never shown', async ({ page, ownServer }) => {
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route(searched, async (route) => {
    if (new URL(route.request().url()).searchParams.get('search') === 'skillet') {
      await held
    }
    // The page gives up on a search its text has moved past.
    await route.continue().catch(() => {})
  })
  await open(page, ownServer)
  await summon(page)
  const asked = page.waitForRequest((request) => request.url().includes('search=skillet'))
  await input(page).fill('skillet')
  await asked

  await input(page).fill('percale')
  await expect(option(page, /Percale sheet set/)).toBeVisible()
  release()

  await expect(option(page, /Percale sheet set/)).toBeVisible()
  await expect(option(page, /skillet/i)).toHaveCount(0)
})

test('Enter straight after typing doesn’t open an old result', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await summon(page)
  await input(page).fill('skillet')
  await expect(option(page, /Cast iron skillet/)).toBeVisible()

  await input(page).fill('percale')
  await page.keyboard.press('Enter')

  await expect(option(page, /skillet/i)).toHaveCount(0)
  await expect(option(page, /Percale sheet set/)).toBeVisible()
  expect(path(page)).toBe('/admin/products')
  await expect(highlighted(page)).toContainText('Percale sheet set')
})

test('leaving a changed form from the palette asks first', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/products/1/edit')
  const name = page.getByRole('textbox', { name: /^Name/ })
  await name.fill('Half written')
  await summon(page)
  await input(page).fill('cust')

  await page.keyboard.press('Enter')

  const question = page.getByRole('alertdialog')
  await expect(question).toBeVisible()
  await question.getByRole('button', { name: 'Stay' }).click()
  await expect(question).toHaveCount(0)
  await expect(name).toHaveValue('Half written')
  expect(path(page)).toBe('/admin/products/1/edit')
})

test('see all opens the list with the search', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/customers')
  await summon(page)
  await input(page).fill('a')

  await option(page, 'See all in Products').click()

  await expect(palette(page)).toHaveCount(0)
  await expect(page.getByRole('searchbox', { name: 'Search' })).toHaveValue('a')
  expect(path(page)).toBe('/admin/products')
  expect(new URL(page.url()).searchParams.get('search')).toBe('a')
})

test('a space in the empty box opens nothing', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await summon(page)

  await page.keyboard.press('Space')

  await expect(palette(page)).toBeVisible()
  await expect(input(page)).toHaveValue(' ')
  await input(page).fill('')
  await page.keyboard.press('Space')
  await expect(input(page)).toHaveValue(' ')
  expect(path(page)).toBe('/admin/products')
})

test('the rest of a list opens on the tab that shows it all, when there is one', async ({ page, ownServer }) => {
  const hits = [{ key: '1', title: 'Lamp', detail: '' }]
  await page.route(searched, (route) =>
    route.fulfill({
      json: {
        missing: [],
        groups: [
          { slug: 'products', label: 'Products', hits, more: true, tab: 'all' },
          { slug: 'customers', label: 'Customers', hits, more: true, partial: true },
        ],
      },
    }),
  )
  await open(page, ownServer)
  await summon(page)

  await input(page).fill('lamp')

  await expect(option(page, 'See all in Products')).toHaveAttribute('href', '/admin/products?search=lamp&tab=all')
  await expect(option(page, 'Search in Customers')).toHaveAttribute('href', '/admin/customers?search=lamp')
  await expect(option(page, 'See all in Customers')).toHaveCount(0)
})

test('a deleted record isn’t shown from an earlier answer', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await summon(page)
  await input(page).fill('skillet')
  await expect(option(page, /Cast iron skillet/)).toBeVisible()
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Move to trash' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  // The new answer is held back, so only an old one could show.
  await page.route(searched, () => {})
  await summon(page)
  const asked = page.waitForRequest(searched)

  await input(page).fill('skillet')

  await asked
  await expect(said(page)).toContainText('Searching…')
  await expect(option(page, /Cast iron skillet/)).toHaveCount(0)
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('results are links', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await summon(page)

  await input(page).fill('skillet')

  await expect(option(page, /Cast iron skillet/)).toHaveAttribute('href', /^\/admin\/products\/\d+$/)
  await expect(option(page, 'See all in Products')).toHaveCount(0)
})

test('nothing found is said', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await summon(page)

  await input(page).fill('zzzzzz')

  await expect(said(page)).toContainText('Nothing found')
  await expect(palette(page).getByRole('option')).toHaveCount(0)
  await shot(page, 'palette', 'nothing_found')
})

test('one resource that fails is named', async ({ page, ownServer }) => {
  await page.route(searched, (route) => route.fulfill({ json: { groups: [], missing: ['Orders'] } }))
  await open(page, ownServer)
  await summon(page)

  await input(page).fill('zzzzzz')

  await expect(said(page)).toContainText('Couldn’t search Orders')
  await expect(said(page)).not.toContainText('Nothing found')
  await expectAccessible(page)
  await shot(page, 'palette', 'missing')
})

test('too many searches says to wait', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/429/)
  await page.route(searched, (route) => route.fulfill({ status: 429, json: { message: 'Too Many Attempts.' } }))
  await open(page, ownServer)
  await summon(page)

  await input(page).fill('cust')

  await expect(said(page)).toContainText('Wait a moment, then try again')
  await expect(option(page, 'Customers')).toBeVisible()
})

test('a search that fails can be tried again', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/500/)
  let failing = true
  await page.route(searched, (route) => (failing ? route.fulfill({ status: 500, json: { message: 'Server Error' } }) : route.continue()))
  await open(page, ownServer)
  await summon(page)
  await input(page).fill('skillet')
  await expect(said(page)).toContainText('Server Error')
  failing = false

  await palette(page).getByRole('button', { name: 'Retry' }).click()

  await expect(option(page, /Cast iron skillet/)).toBeVisible()
  await expect(input(page)).toBeFocused()
})

test('only the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await summon(page)
  await expect(highlighted(page)).toHaveText('Categories')

  await page.keyboard.press('ArrowDown')
  await expect(highlighted(page)).toHaveText('Suppliers')
  await page.keyboard.press('End')
  await expect(highlighted(page)).toHaveText('Notes')
  await page.keyboard.press('Home')
  await expect(highlighted(page)).toHaveText('Categories')
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('ArrowDown')
  await expect(highlighted(page)).toHaveText('Categories')
  await input(page).fill('us')
  await expect(highlighted(page)).toHaveText('Users')
  await page.keyboard.press('Escape')

  await expect(palette(page)).toHaveCount(0)
})

test('on a phone the button opens it', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await button(page).click()

  await expect(input(page)).toBeFocused()
  const box = await palette(page).boundingBox()
  const width = page.viewportSize()?.width ?? 0
  expect(box && box.x >= 0 && box.x + box.width <= width).toBe(true)
  await palette(page).getByRole('button', { name: 'Close' }).click()
  await expect(palette(page)).toHaveCount(0)
})

test('focus goes back where it was, and the text starts empty again', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const search = page.getByRole('searchbox', { name: 'Search' })
  await search.focus()
  await summon(page)
  await input(page).fill('cust')
  await page.keyboard.press('Escape')
  await expect(search).toBeFocused()

  await button(page).click()
  await expect(input(page)).toHaveValue('')
  await page.keyboard.press('Escape')

  await expect(button(page)).toBeFocused()
})

test('Ctrl+K leaves another dialog alone', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await page.getByRole('button', { name: 'Filters' }).click()
  const filters = page.getByRole('dialog', { name: 'Filters' })
  await expect(filters).toBeVisible()

  await page.keyboard.press('Control+k')

  await expect(filters).toBeVisible()
  await expect(palette(page)).toHaveCount(0)
})

async function pageAction(page: Page, action: string) {
  await summon(page)
  await input(page).fill(action)
  await option(page, new RegExp(`^${action}`)).click()
}

test('a page action keeps the list’s search and tab', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/products?tab=drafts&search=Jute')
  const rows = page.getByRole('table').locator('tbody').getByRole('row')
  await expect(rows).toHaveCount(1)
  const entries = await page.evaluate(() => window.history.length)

  await pageAction(page, 'Archive sold out')

  const question = page.getByRole('alertdialog')
  await expect(question).toBeVisible()
  await expect(page).toHaveURL(/\/admin\/products\?tab=drafts&search=Jute$/)
  // The same address isn't added again, so Back takes one press.
  expect(await page.evaluate(() => window.history.length)).toBe(entries)
  await shot(page, 'palette', 'page_action')
  await question.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(rows).toHaveCount(1)
})

test('after a page action that asks nothing, focus is on the page', async ({ page, ownServer }) => {
  // The sample's one page action asks first, so it is made not to.
  await page.route('**/api/v1/resources/products', async (route) => {
    const response = await route.fetch()
    const resource = (await response.json()) as { page_actions: { confirm: string; danger: boolean }[] }
    for (const action of resource.page_actions) Object.assign(action, { confirm: '', danger: false })
    await route.fulfill({ response, json: resource })
  })
  // On the list itself, where no new page takes the focus.
  await open(page, ownServer)
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()

  await pageAction(page, 'Archive sold out')

  await expect(page.getByRole('status').filter({ hasText: 'sold-out product' })).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeFocused()
})
