import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')
const searchBox = (page: Page) => page.getByRole('searchbox', { name: 'Search' })
const header = (page: Page, name: string) => page.getByRole('columnheader', { name })
const count = (page: Page) => page.getByRole('status').filter({ hasText: /\d/ })
const query = (page: Page) => new URL(page.url()).searchParams

async function open(page: Page, path = '/admin/products', who: 'admin' | 'support' = 'admin') {
  await signIn(page, who)
  await page.goto(path)
}

test('products are listed with their values written out', async ({ page }) => {
  await open(page)

  await expect(rows(page)).toHaveCount(25)
  await expect(count(page)).toHaveText('1–25 of 128')
  const first = rows(page).first()
  await expect(first).toContainText('Cast iron skillet')
  await expect(first).toContainText('Kitchen')
  await expect(first).toContainText('Live')
  await expect(first).toContainText('€4.50')
  await expect(header(page, 'Created')).toHaveAttribute('aria-sort', 'descending')

  const since = first.getByRole('button', { name: '2 hours ago' })
  await expect(since.locator('time')).toHaveAttribute('datetime', /^\d{4}-\d\d-\d\dT/)
  await since.focus()
  await expect(page.locator('[data-tooltip]')).toContainText(/\d{4}/)
  await since.blur()
  // Focusing the date scrolled the table on small screens.
  await page.getByRole('region', { name: 'Products' }).evaluate((element) => (element.scrollLeft = 0))
  await expectAccessible(page)
  await shot(page, 'list', 'products')
})

test('a date’s tooltip can be pointed at and dismissed', async ({ page }) => {
  await open(page)
  const since = rows(page).first().getByRole('button', { name: '2 hours ago' })
  const tooltip = page.locator('[data-tooltip]')
  await expect(since).toHaveAccessibleDescription(/\d{4}/)

  if (!test.info().project.use.hasTouch) {
    await since.hover()
    await expect(tooltip).toContainText(/\d{4}/)
    const bubble = (await tooltip.boundingBox())!
    await page.mouse.move(bubble.x + bubble.width / 2, bubble.y + bubble.height / 2, { steps: 5 })
    await page.waitForTimeout(300)
    await expect(tooltip).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(tooltip).toBeHidden()
    await page.mouse.move(0, 0)
  }

  await header(page, 'Created').getByRole('button').focus()
  await page.keyboard.press('Tab')
  await since.focus()
  await expect(tooltip).toBeVisible()
  await since.blur()
  await expect(tooltip).toBeHidden()
})

test('search finds what was typed, and stays in the address', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)

  await searchBox(page).fill('50%')

  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page)).toContainText('50% wool blanket')
  expect(query(page).get('search')).toBe('50%')
  await shot(page, 'list', 'searched')
  await page.reload()
  await expect(searchBox(page)).toHaveValue('50%')
  await expect(rows(page)).toHaveCount(1)

  await searchBox(page).press('Escape')
  await expect(searchBox(page)).toHaveValue('')
  await expect(rows(page)).toHaveCount(25)
  expect(query(page).has('search')).toBe(false)
})

test('text that looks encoded is searched as typed', async ({ page }) => {
  await open(page, '/admin/products?search=%2541')

  await expect(searchBox(page)).toHaveValue('%41')
})

test('nothing found says so and offers the way back', async ({ page }) => {
  await open(page)
  await searchBox(page).fill('xyzzy')

  await expect(page.getByRole('heading', { name: 'Nothing in Products matches “xyzzy”' })).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'list', 'no_match')
  await page.getByRole('button', { name: 'Clear search' }).last().click()

  await expect(searchBox(page)).toBeFocused()
  await expect(searchBox(page)).toHaveValue('')
  await expect(rows(page)).toHaveCount(25)
})

test('headers sort up, down and back', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  const price = header(page, 'Price').getByRole('button')

  await price.click()
  await expect(header(page, 'Price')).toHaveAttribute('aria-sort', 'ascending')
  await expect(rows(page).first()).toContainText('Hair turban')
  await expect(rows(page).nth(1)).toContainText('Cast iron skillet')
  expect(query(page).get('sort')).toBe('price')
  await expect(price).toBeFocused()

  await price.click()
  await expect(header(page, 'Price')).toHaveAttribute('aria-sort', 'descending')
  expect(query(page).get('sort')).toBe('-price')

  await price.click()
  await expect(header(page, 'Created')).toHaveAttribute('aria-sort', 'descending')
  expect(query(page).has('sort')).toBe(false)
  await expect(header(page, 'Category').getByRole('button')).toHaveCount(0)
})

test('pages and page sizes survive a reload and Back', async ({ page }) => {
  await open(page)
  await expect(page.getByRole('button', { name: 'Previous' })).toBeDisabled()

  await page.getByRole('button', { name: 'Next' }).click()

  await expect(count(page)).toHaveText('26–50 of 128')
  await expect(rows(page).first()).toContainText('Linen duvet cover')
  await page.reload()
  await expect(count(page)).toHaveText('26–50 of 128')
  await page.goBack()
  await expect(count(page)).toHaveText('1–25 of 128')

  await page.getByRole('button', { name: 'Next' }).click()
  await page.getByRole('combobox', { name: 'Rows per page' }).selectOption('50')
  await expect(rows(page)).toHaveCount(50)
  await expect(count(page)).toHaveText('1–50 of 128')
  expect(query(page).get('per_page')).toBe('50')
  await page.reload()
  await expect(rows(page)).toHaveCount(50)
})

test('focus stays put when a control has nothing left to do', async ({ page }) => {
  await open(page, '/admin/products?page=5')
  const next = page.getByRole('button', { name: 'Next' })
  await expect(count(page)).toHaveText('101–125 of 128')

  await next.focus()
  await page.keyboard.press('Enter')

  await expect(count(page)).toHaveText('126–128 of 128')
  await expect(next).toBeDisabled()
  await expect(next).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(count(page)).toHaveText('126–128 of 128')

  await searchBox(page).fill('rug')
  await page.getByRole('button', { name: 'Clear search' }).click()
  await expect(searchBox(page)).toBeFocused()
})

test('a resource with no code of its own is listed', async ({ page }) => {
  await open(page, '/admin/categories')

  await expect(rows(page)).toHaveCount(8)
  await expect(header(page, 'Name')).toBeVisible()
  await expect(header(page, 'Slug')).toBeVisible()
  await shot(page, 'list', 'derived')
})

test('a resource with no records says so', async ({ page }) => {
  await open(page, '/admin/suppliers')

  await expect(page.getByRole('heading', { name: 'Nothing in Suppliers yet' })).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'list', 'empty')
})

test('support lists its own customers and is refused suppliers', async ({ page, problems }) => {
  problems.allowConsole(/status of 403/)
  await open(page, '/admin/customers', 'support')

  await expect(count(page)).toHaveText('1–15 of 15')

  await page.goto('/admin/suppliers')
  await expect(page.getByRole('heading', { level: 1, name: "You can't open Suppliers" })).toBeVisible()
  await expect(page.getByRole('table')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'list', 'denied')
})

test('every kind of value has words', async ({ page }) => {
  await signIn(page, 'admin')
  // The sample's Active is a switch: here it is a value only read.
  await page.route('**/api/v1/resources/suppliers', async (route) => {
    const response = await route.fetch()
    const resource = await response.json()
    const columns = resource.columns.map((column: { edits: string }) => ({ ...column, edits: '' }))
    await route.fulfill({ response, json: { ...resource, columns } })
  })
  await page.route('**/resources/suppliers/records*', (route) =>
    route.fulfill({
      json: {
        data: [
          {
            key: '1',
            cells: {
              name: { value: 'Acme' },
              contact_email: { value: null },
              country: { value: 'DK' },
              active: { value: 'true' },
              created_at: { value: '2026-01-02T03:04:00Z' },
            },
          },
          {
            key: '2',
            cells: {
              name: { value: 'Borealis '.repeat(30) },
              contact_email: { value: 'b@example.com' },
              country: { value: '' },
              active: { value: 'false' },
              created_at: { value: null },
            },
          },
        ],
        page: 1,
        per_page: 25,
        total: null,
        has_more: false,
        sort: '-created_at',
      },
    }),
  )

  await page.goto('/admin/suppliers')

  await expect(rows(page).first()).toContainText('Empty')
  await expect(rows(page).first().getByText('Yes')).toBeVisible()
  await expect(rows(page).nth(1).getByText('No', { exact: true })).toBeVisible()
  await expect(rows(page).first().locator('time')).toHaveAttribute('datetime', '2026-01-02T03:04:00Z')
  await expect(rows(page).nth(1).getByTitle('Borealis '.repeat(30))).toBeVisible()
  await expect(count(page)).toHaveText('1–2')
})

test('a search too long for the server is cut before it is sent', async ({ page }) => {
  await open(page, `/admin/products?search=${'a'.repeat(101)}`)

  await expect(page.getByRole('heading', { name: /^Nothing in Products matches/ })).toBeVisible()
  await expect(searchBox(page)).toHaveValue('a'.repeat(100))
})

test('an old link opens with defaults and offers page 1', async ({ page }) => {
  await open(page, '/admin/products?sort=gone&per_page=7&page=99')

  await expect(page.getByRole('heading', { name: 'This page is empty' })).toBeVisible()
  await shot(page, 'list', 'old_link')
  await page.getByRole('button', { name: 'Go to page 1' }).click()

  await expect(rows(page)).toHaveCount(25)
  await expect(header(page, 'Created')).toHaveAttribute('aria-sort', 'descending')
  expect(query(page).has('page')).toBe(false)
})

test('the list works from the keyboard', async ({ page, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit reaches buttons with Tab only when the system setting says so')
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  const focused = page.locator(':focus')
  const tabTo = async (target: ReturnType<Page['getByRole']>) => {
    // Each row is six stops: its checkbox, its link, three editable cells and its menu.
    for (let i = 0; i < 200; i++) {
      if (await target.evaluate((element) => element === document.activeElement)) {
        break
      }
      await page.keyboard.press('Tab')
    }
    await expect(target).toBeFocused()
    await expect(focused).toHaveCSS('outline-style', 'solid')
  }

  await searchBox(page).focus()
  await tabTo(page.getByRole('region', { name: 'Products' }))
  await tabTo(header(page, 'Name').getByRole('button'))
  await page.keyboard.press('Enter')
  await expect(header(page, 'Name')).toHaveAttribute('aria-sort', 'ascending')
  await tabTo(rows(page).first().getByRole('link'))
  await tabTo(page.getByRole('button', { name: 'Next' }))
  await page.keyboard.press('Enter')
  await expect(count(page)).toHaveText('26–50 of 128')
})

test('an older answer never replaces a newer one', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await page.route('**/products/records*', async (route) => {
    await new Promise((done) => setTimeout(done, route.request().url().includes('search=Linen') ? 800 : 50))
    await route.continue().catch(() => {})
  })

  const slow = page.waitForRequest(/search=Linen/)
  await searchBox(page).fill('Linen')
  await slow
  await searchBox(page).fill('Jute')

  await expect(rows(page)).toContainText(['Jute rug'])
  await page.waitForTimeout(1000)
  await expect(rows(page)).toHaveCount(1)
  await expect(searchBox(page)).toHaveValue('Jute')
})

test('rows stay, marked busy, until the next ones arrive', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/products/records*', async (route) => {
    await held
    await route.continue()
  })

  await page.getByRole('button', { name: 'Next' }).click()

  await expect(page.getByRole('table')).toHaveAttribute('aria-busy', 'true')
  await expect(rows(page)).toHaveCount(25)
  await expect(rows(page).first()).toContainText('2 hours ago')
  release()
  await expect(count(page)).toHaveText('26–50 of 128')
  await expect(page.getByRole('table')).not.toHaveAttribute('aria-busy', 'true')
})

test('offline keeps the search, and Retry finishes it', async ({ page, context, problems }) => {
  problems.allowConsole(/Failed to load resource|ERR_INTERNET_DISCONNECTED|NetworkError|access control|Load failed|offline/i)
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await context.setOffline(true)

  await searchBox(page).fill('Jute')

  await expect(page.getByRole('alert')).toContainText('This list couldn’t load.')
  await expect(page.getByRole('alert')).toContainText("The server can't be reached.")
  await expect(searchBox(page)).toHaveValue('Jute')
  await expectAccessible(page)
  await shot(page, 'list', 'error')
  const heading = page.getByRole('heading', { level: 1 })
  await page.getByRole('button', { name: 'Retry' }).press('Enter')
  await expect(heading).toBeFocused()
  await expect(page.getByRole('alert')).toContainText('This list couldn’t load.')
  await context.setOffline(false)
  await page.getByRole('button', { name: 'Retry' }).press('Enter')
  await expect(rows(page)).toContainText(['Jute rug'])
  await expect(heading).toBeFocused()
})

test('an empty answer is said aloud', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  // A live region is only heard if it was there before its text changed.
  const announcer = await count(page).elementHandle()

  await searchBox(page).fill('xyzzy')

  await expect.poll(() => announcer!.textContent()).toBe('Nothing in Products matches “xyzzy”')
  await page.goto('/admin/products?page=99')
  await expect(page.getByRole('status').filter({ hasText: 'This page is empty' })).toHaveCount(1)
})

test('controls follow the address while rows are on their way', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  let release = () => {}
  let held = Promise.resolve()
  const hold = () => (held = new Promise<void>((done) => (release = done)))
  await page.route('**/products/records*', async (route) => {
    await held
    await route.continue().catch(() => {})
  })
  const perPage = page.getByRole('combobox', { name: 'Rows per page' })
  const next = page.getByRole('button', { name: 'Next' })

  hold()
  await perPage.selectOption('50')
  await expect(perPage).toHaveValue('50')
  release()
  await expect(rows(page)).toHaveCount(50)

  hold()
  await next.click()
  await next.click()
  release()
  await expect(count(page)).toHaveText('51–100 of 128')
  await page.goBack()
  await expect(count(page)).toHaveText('1–50 of 128')
})

test('a locale the browser refuses still gets a panel', async ({ page }) => {
  await page.route('**/api/v1/meta', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), locale: 'sr@latin' } })
  })

  await open(page)

  await expect(rows(page)).toHaveCount(25)
  // In the drawer on small screens, so hidden there.
  await expect(page.getByRole('link', { name: /Products/, includeHidden: true }).first()).toContainText('128')
})

test('a label keeps its capitals in the empty sentences', async ({ page }) => {
  await page.route('**/api/v1/resources/suppliers', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), label: 'API keys' } })
  })

  await open(page, '/admin/suppliers')

  await expect(page.getByRole('heading', { name: 'Nothing in API keys yet' })).toBeVisible()
})

test('rows stay when a refresh fails, and Retry clears the notice', async ({ page, problems }) => {
  problems.allowConsole(/Failed to load resource|ERR_FAILED|NetworkError|access control|Load failed|Blocked by/i)
  await page.clock.install()
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await page.route('**/products/records*', (route) => route.abort())

  await page.clock.fastForward('00:31')
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))

  await expect(page.getByRole('alert')).toContainText('This list couldn’t be refreshed.')
  await expect(rows(page)).toHaveCount(25)
  await expectAccessible(page)
  await shot(page, 'list', 'refresh_failed')
  await page.unroute('**/products/records*')
  await page.getByRole('button', { name: 'Retry' }).press('Enter')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

test('Escape in an empty search stays on the page', async ({ page }) => {
  await open(page, '/admin/products?page=2')
  await expect(count(page)).toHaveText('26–50 of 128')

  await searchBox(page).press('Escape')

  await expect(count(page)).toHaveText('26–50 of 128')
  expect(query(page).get('page')).toBe('2')
})

test('a newer search cancels the one still on its way', async ({ page, problems }) => {
  problems.allowConsole(/Failed to load resource|cancelled|aborted/i)
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/products/records*search=Linen*', async (route) => {
    await held
    await route.continue().catch(() => {})
  })
  const asked = page.waitForRequest(/search=Linen/)
  await searchBox(page).fill('Linen')
  await asked
  const cancelled = page.waitForEvent('requestfailed', (request) => request.url().includes('search=Linen'))

  await searchBox(page).fill('Jute')

  await cancelled
  release()
  await expect(rows(page)).toContainText(['Jute rug'])
})

test('right-to-left text reads its own way inside a left-to-right list', async ({ page }) => {
  const name = 'حقيبة 40 لتر (جديدة)'
  await page.route('**/products/records*', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.data[0].cells.name.value = name
    await route.fulfill({ response, json })
  })

  await open(page)

  const text = rows(page).first().getByText(name)
  await expect(text).toHaveCSS('direction', 'rtl')
  // The text stays at the start of its column.
  const cell = rows(page).first().getByRole('cell').filter({ has: page.getByText(name) })
  const [inner, outer] = [await text.boundingBox(), await cell.boundingBox()]
  expect(inner!.x - outer!.x).toBeLessThan(20)
})

test('on the narrowest screen, the other columns can be scrolled into view', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 700 })
  await open(page)

  for (const name of ['Category', 'Price']) {
    const cell = page.getByRole('columnheader', { name })
    // Nothing that stays beside the others lies over it.
    const shown = await cell.evaluate((el) => {
      el.scrollIntoView({ block: 'center', inline: 'center' })
      const { x, y, width, height } = el.getBoundingClientRect()

      return el.contains(document.elementFromPoint(x + width / 2, y + height / 2))
    })
    expect(shown, name).toBe(true)
  }
})

test('a session that ends while listing replaces the page', async ({ page, problems }) => {
  problems.allowConsole(/status of 401/)
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await page.route('**/products/records*', (route) =>
    route.fulfill({ status: 401, json: { message: 'Unauthenticated.' } }),
  )

  await page.getByRole('button', { name: 'Next' }).click()

  await expect(page.getByRole('alert')).toContainText('Your session has ended.')
  await expect(page.getByRole('table')).toHaveCount(0)
})

for (const dir of ['ltr', 'rtl']) {
  test(`a wide table scrolls inside the page, ${dir}`, async ({ page }) => {
    await open(page)
    await expect(rows(page)).toHaveCount(25)

    for (const width of [390, 1280]) {
      await page.setViewportSize({ width, height: 800 })
      await page.evaluate((value) => (document.documentElement.dir = value), dir)

      expect(
        await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
      ).toBeLessThanOrEqual(0)
      if (width === 390) {
        const region = page.getByRole('region', { name: 'Products' })
        await region.evaluate((element) => (element.scrollLeft = 0))
        expect(await region.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeGreaterThan(0)
        await shot(page, 'list', `narrow_${dir}`)
      }
    }
    if (dir === 'rtl') {
      await shot(page, 'list', 'right_to_left')
    }
  })
}

test('a row opens its record', async ({ page }) => {
  await open(page)

  await rows(page).first().getByRole('cell', { name: 'Kitchen' }).click()

  await expect(page).toHaveURL(/\/admin\/products\/1$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Cast iron skillet' })).toBeVisible()
})

test('using a row without opening it', async ({ page, isMobile }) => {
  test.skip(isMobile, 'needs a mouse')
  await open(page)
  const row = rows(page).first()
  const cell = row.getByRole('cell', { name: 'Kitchen' })
  const text = (await cell.getByText('Kitchen').boundingBox())!

  await page.mouse.move(text.x + 1, text.y + text.height / 2)
  await page.mouse.down()
  await page.mouse.move(text.x + text.width - 1, text.y + text.height / 2, { steps: 5 })
  await page.mouse.up()
  expect(await page.evaluate(() => getSelection()?.toString())).not.toBe('')
  await expect(page).toHaveURL(/\/admin\/products$/)

  await page.evaluate(() => getSelection()?.removeAllRanges())
  await cell.click({ modifiers: ['ControlOrMeta'] })
  await cell.click({ modifiers: ['Shift'] })
  await cell.click({ button: 'middle' })
  await cell.click({ button: 'right' })
  await row.getByRole('button', { name: '2 hours ago' }).click()
  await page.waitForTimeout(200)
  await expect(page).toHaveURL(/\/admin\/products$/)
})

test('rows that can’t be opened don’t act as if they could', async ({ page }) => {
  await page.route('**/api/v1/resources/products', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), can_view: false } })
  })
  await open(page)
  const cell = rows(page).first().getByRole('cell', { name: 'Kitchen' })
  await expect(cell).toBeVisible()
  await expect(rows(page).first().getByRole('link')).toHaveCount(0)

  await cell.click()

  await expect(rows(page).first()).not.toHaveCSS('cursor', 'pointer')
  await page.waitForTimeout(200)
  await expect(page).toHaveURL(/\/admin\/products$/)
})

test('an empty list offers the first record', async ({ page }) => {
  await open(page, '/admin/suppliers')
  const empty = page.getByRole('main').locator('div', { has: page.getByRole('heading', { level: 2 }) }).last()

  await empty.getByRole('link', { name: 'New supplier' }).click()

  await expect(page).toHaveURL(/\/admin\/suppliers\/new$/)
  await page.route('**/api/v1/resources/suppliers', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), can_create: false } })
  })
  await page.goto('/admin/suppliers')
  await expect(page.getByRole('heading', { name: 'Nothing in Suppliers yet' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'New supplier' })).toHaveCount(0)
})

test('a slow page shows that it is working', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/products/records*', async (route) => {
    await held
    await route.continue()
  })

  await page.getByRole('button', { name: 'Next' }).click()

  const bar = page.getByRole('progressbar', { name: 'Loading' })
  await expect(bar).toBeVisible()
  await expect(bar).toHaveCSS('opacity', '1')
  await expect(page.getByRole('table')).toHaveCSS('opacity', '1')
  await expect(rows(page)).toHaveCount(25)
  release()
  await expect(bar).toHaveCount(0)
})

test('a dropdown says what it holds and takes the keyboard', async ({ page }) => {
  await open(page)
  const size = page.getByRole('combobox', { name: 'Rows per page' })
  await expect(size).toHaveValue('25')
  await expect(size).toHaveCSS('appearance', /none|base-select/)

  await size.focus()
  await page.keyboard.type('50')

  await expect(rows(page)).toHaveCount(50)
  await expect(size).toHaveValue('50')
})

test('the pages’ controls share one line on a phone', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 760 })
  await open(page)
  const middle = async (role: 'combobox' | 'button', name: string) => {
    const box = (await page.getByRole(role, { name }).boundingBox())!
    return Math.round(box.y + box.height / 2)
  }
  await expect(rows(page)).toHaveCount(25)

  const line = await middle('combobox', 'Rows per page')

  expect(await middle('button', 'Previous')).toBe(line)
  expect(await middle('button', 'Next')).toBe(line)
})

test('a date reached with Tab keeps its tooltip while the table scrolls to it', async ({ page, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit reaches buttons with Tab only when the system setting says so')
  await page.setViewportSize({ width: 500, height: 700 })
  await open(page)
  await expect(rows(page)).toHaveCount(25)

  await rows(page).first().getByRole('button', { name: /^Edit Stock for / }).focus()
  await page.keyboard.press('Tab')

  await expect(rows(page).first().getByRole('button', { name: '2 hours ago' })).toBeFocused()
  await page.waitForTimeout(300)
  await expect(page.locator('[data-tooltip]')).toBeVisible()
})

// The sample has no search service, so the answer says what one would.
async function answerAs(page: Page, change: (asked: URLSearchParams) => object) {
  await page.route('**/products/records*', async (route) => {
    const response = await route.fetch()
    const asked = new URL(route.request().url()).searchParams
    await route.fulfill({ response, json: { ...(await response.json()), ...change(asked) } })
  })
}

test('an engine’s results come best first, and a header still sorts', async ({ page }) => {
  await answerAs(page, (asked) => (asked.has('search') && !asked.has('sort') ? { sort: '' } : {}))
  await open(page, '/admin/products?search=a')
  const best = page.getByText('Best matches first', { exact: true })
  const created = header(page, 'Created')

  await expect(best).toBeVisible()
  await expect(created).not.toHaveAttribute('aria-sort')
  await expectAccessible(page)
  await shot(page, 'list', 'best_first')

  await created.getByRole('button').click()
  await expect(created).toHaveAttribute('aria-sort', 'ascending')
  await expect(best).toBeHidden()
  expect(query(page).get('sort')).toBe('created_at')

  // The resource’s own order, written down: without it the answer would be ranked again.
  await created.getByRole('button').click()
  await expect(created).toHaveAttribute('aria-sort', 'descending')
  await expect(best).toBeHidden()
  expect(query(page).get('sort')).toBe('-created_at')
})

test('the list says when the search service is down', async ({ page }) => {
  await answerAs(page, (asked) => (asked.has('search') ? { search_fallback: true } : {}))
  await open(page)
  const notice = page.getByText('The search service didn’t answer, so these are plain text matches.', { exact: true })
  await expect(rows(page)).toHaveCount(25)
  await expect(notice).toHaveCount(0)

  await searchBox(page).fill('a')

  await expect(notice.first()).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'list', 'search_down')
})

// The list stays mounted, hidden, while the next page's script loads, so its
// delayed search still runs.
test('a search still being typed doesn’t call back someone who opened a record', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/assets/Record-*.js', async (route) => {
    await held
    await route.continue()
  })
  await page.clock.install()

  await searchBox(page).fill('skillet')
  await page.getByRole('link', { name: 'Cast iron skillet' }).click()
  await page.clock.runFor(1000)
  release()

  await expect(page.getByRole('heading', { level: 1, name: 'Cast iron skillet' })).toBeVisible()
  expect(new URL(page.url()).pathname).toMatch(/\/products\/\d+$/)
})
