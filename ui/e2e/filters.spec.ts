import type { Locator, Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn } from './fixtures'
import { now, test } from './frozen'

const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')
const count = (page: Page) => page.getByRole('status').filter({ hasText: /\d/ })
const filtersButton = (page: Page) => page.getByRole('button', { name: /^Filters/ })
const panel = (page: Page) => page.getByRole('dialog', { name: 'Filters' })
const group = (page: Page, name: string) => panel(page).getByRole('group', { name, exact: true })
const chips = (page: Page) => page.getByRole('list', { name: 'Filters in use' }).getByRole('listitem')
const tabs = (page: Page) => page.getByRole('navigation', { name: 'Products' })
const tab = (page: Page, name: string) => tabs(page).getByRole('link', { name: new RegExp(`^${name}`) })
const filtered = (page: Page) => new URL(page.url()).searchParams.getAll('filter')

async function open(page: Page, query = '', server?: string) {
  await signIn(page, 'admin', server)
  await page.goto(`${server ?? ''}/admin/products${query}`)
}

async function show(page: Page): Promise<Locator> {
  await filtersButton(page).click()
  await expect(panel(page)).toBeVisible()

  return panel(page)
}

async function close(page: Page) {
  await page.keyboard.press('Escape')
  await expect(panel(page)).toHaveCount(0)
}

test('a filter narrows the list and stays in the address', async ({ page }) => {
  await open(page)
  await expect(count(page)).toContainText('1–25 of 128')
  await show(page)

  await group(page, 'Status').getByRole('checkbox', { name: 'Draft' }).check()
  await group(page, 'Status').getByRole('checkbox', { name: 'Live' }).check()

  await expectAccessible(page)
  await shot(page, 'filters', 'panel')
  await close(page)
  await expect(count(page)).toContainText('1–25 of 120')
  await expect(chips(page)).toHaveText([/^Status: Draft, Live/])
  expect(filtered(page)).toEqual(['status:draft', 'status:live'])
  await expect(filtersButton(page)).toHaveAccessibleName('Filters 1 in use')
  await expectAccessible(page)
  await shot(page, 'filters', 'chips')

  await page.reload()
  await expect(count(page)).toContainText('1–25 of 120')
  await expect(chips(page)).toHaveText([/^Status: Draft, Live/])
  await show(page)
  await expect(group(page, 'Status').getByRole('checkbox', { name: 'Draft' })).toBeChecked()
})

test('the panel hangs below its button, or is a sheet on a phone', async ({ page }) => {
  await open(page)
  await show(page)
  const box = async (of: Locator) => (await of.boundingBox())!
  const width = page.viewportSize()!.width

  if (width < 640) {
    await expect.poll(async () => (await box(panel(page))).width).toBe(width)
    await expect.poll(async () => Math.round((await box(panel(page))).y + (await box(panel(page))).height)).toBe(page.viewportSize()!.height)
  } else {
    const button = await box(page.getByRole('button', { name: /^Filters/, includeHidden: true }))
    await expect.poll(async () => (await box(panel(page))).y).toBeGreaterThanOrEqual(button.y + button.height)
    expect((await box(panel(page))).y + (await box(panel(page))).height).toBeLessThanOrEqual(page.viewportSize()!.height)
  }
})

test('a press isn’t lost when the panel arrives in the middle of it', async ({ page }) => {
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/FilterPanel-*.js', async (route) => {
    await held
    await route.continue()
  })
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await filtersButton(page).hover()
  await page.mouse.down()

  const arrived = page.waitForResponse('**/FilterPanel-*.js')
  release()
  await arrived
  await page.waitForTimeout(300)
  await page.mouse.up()

  await expect(panel(page)).toBeVisible()
})

test('focus stays on the button when the panel takes its place', async ({ page }) => {
  // React draws in a later task, which this holds back until the button has
  // focus: a focus that comes after the script, but before the swap.
  await page.addInitScript(() => {
    const port = MessagePort.prototype
    const post = port.postMessage
    const channel = window.MessageChannel
    const held: (() => void)[] = []
    let draw: ((event: MessageEvent) => void) | null = null
    window.MessageChannel = class extends channel {
      constructor() {
        super()
        const from = this.port1
        const to = this.port2
        to.postMessage = (message: unknown) => {
          if (!('slow' in window)) return post.call(to, message)
          draw = from.onmessage as typeof draw
          held.push(() => draw?.(new MessageEvent('message')))
        }
      }
    }
    addEventListener(
      'focusin',
      () => {
        for (const run of held.splice(0)) run()
        Reflect.deleteProperty(window, 'slow')
      },
      true,
    )
  })
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/FilterPanel-*.js', async (route) => {
    await held
    await route.continue()
  })
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await page.evaluate(() => Object.assign(window, { slow: true }))
  const arrived = page.waitForResponse('**/FilterPanel-*.js')
  release()
  await arrived
  await page.waitForTimeout(300)

  await filtersButton(page).focus()

  await expect(filtersButton(page)).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(panel(page)).toBeVisible()
})

test('back undoes one visit to the filters', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await show(page)
  await group(page, 'Status').getByRole('checkbox', { name: 'Draft' }).check()
  await group(page, 'Stock').getByRole('textbox', { name: 'At least' }).fill('1')
  await expect.poll(() => filtered(page)).toEqual(['status:draft', 'stock:1..'])
  await close(page)

  await page.goBack()

  await expect(count(page)).toContainText('1–25 of 128')
  await expect(chips(page)).toHaveCount(0)
  await page.goForward()
  await expect(chips(page)).toHaveCount(2)
  expect(filtered(page)).toEqual(['status:draft', 'stock:1..'])
})

test('removing a chip moves on to the next, and then to the button', async ({ page }) => {
  await open(page, '?filter=status:live&filter=stock:1..')
  await expect(chips(page)).toHaveCount(2)

  await page.getByRole('button', { name: 'Remove filter: Status' }).press('Enter')

  await expect(chips(page)).toHaveCount(1)
  await expect(page.getByRole('button', { name: 'Remove filter: Stock' })).toBeFocused()
  await page.getByRole('button', { name: 'Remove filter: Stock' }).press('Enter')
  await expect(chips(page)).toHaveCount(0)
  await expect(filtersButton(page)).toBeFocused()
  await expect(count(page)).toContainText('1–25 of 128')
})

test('a tab shows its records, and keeps the filters', async ({ page, context }) => {
  await open(page)
  await expect(tab(page, 'All')).toHaveText(/All\s*128/)
  await expect(tab(page, 'Drafts')).toHaveText(/Drafts\s*12/)
  await expect(tab(page, 'Low stock')).toHaveText(/Low stock\s*10/)
  await expect(tab(page, 'All')).toHaveAttribute('aria-current', 'page')

  await tab(page, 'Drafts').click()

  await expect(count(page)).toContainText('1–12 of 12')
  await expect(tab(page, 'Drafts')).toHaveAttribute('aria-current', 'page')
  await expectAccessible(page)
  await shot(page, 'filters', 'tabs')

  const other = await context.newPage()
  await other.goto((await tab(page, 'Low stock').getAttribute('href')) ?? '')
  await expect(count(other)).toContainText('1–10 of 10')
  await other.close()

  await page.goto('/admin/products?filter=category:1&page=1')
  await expect(count(page)).toContainText('1–16 of 16')
  await tab(page, 'Low stock').click()
  await expect(count(page)).toContainText('1–1 of 1')
  await expect(chips(page)).toHaveText([/^Category: Kitchen/])
  // A tab's count is of its records, whatever is filtered.
  await expect(tab(page, 'Low stock')).toHaveText(/Low stock\s*10/)
})

test.describe('where the clocks are ahead', () => {
  test.use({ timezoneId: 'Pacific/Auckland' })

  test('dates cover whole days where the reader is', async ({ page, frozen }) => {
    await page.clock.setFixedTime(new Date(now))
    await open(page, '', frozen)
    await show(page)

    await group(page, 'Created').getByLabel('From').fill('2027-01-14')
    await group(page, 'Created').getByLabel('To').fill('2027-01-14')

    await expect.poll(() => filtered(page)).toEqual(['created_at:2027-01-14..2027-01-14'])
    await shot(page, 'filters', 'dates')
    await close(page)
    await expect(rows(page)).toHaveCount(1)
    await expect(rows(page)).toContainText('Percale sheet set')
    await expect(chips(page)).toHaveText([/^Created: Jan 14, 2027/])

    await show(page)
    await group(page, 'Created').getByRole('button', { name: 'Last 7 days' }).click()
    await expect.poll(() => filtered(page)).toEqual(['created_at:7d'])
    await close(page)
    await expect(chips(page)).toHaveText([/^Created: Last 7 days/])
    await expect(count(page)).toContainText('1–7 of 7')
  })
})

test('a category is picked by name and named after a reload', async ({ page }) => {
  await open(page)
  await show(page)
  // A click on what is still being placed would scroll the page.
  await settled(page)
  await group(page, 'Category').getByRole('combobox', { name: 'Choose Category' }).click()
  await settled(page)
  await page.getByRole('option', { name: 'Kitchen' }).click()

  await expect(group(page, 'Category').getByRole('checkbox', { name: 'Kitchen' })).toBeChecked()
  await shot(page, 'filters', 'picked')
  await close(page)
  await expect(count(page)).toContainText('1–16 of 16')
  await page.reload()
  await expect(chips(page)).toHaveText([/^Category: Kitchen/])
  await show(page)
  await group(page, 'Category').getByRole('checkbox', { name: 'Kitchen' }).click()
  await close(page)
  await expect(count(page)).toContainText('1–25 of 128')
})

test('a price range keeps to its currency', async ({ page }) => {
  await open(page)
  await show(page)

  await group(page, 'Price (EUR)').getByRole('textbox', { name: 'At least' }).fill('17')
  await group(page, 'Price (EUR)').getByRole('textbox', { name: 'At most' }).fill('19')

  await expect.poll(() => filtered(page)).toEqual(['price:17..19'])
  await shot(page, 'filters', 'numbers')
  await close(page)
  // The yen tea tin holds 1800, which would be 18 euros.
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page)).toContainText('Magazine rack')
  await expect(chips(page)).toHaveText([/^Price: €17\.00 – €19\.00/])
})

test('a resource that writes no filters gets them from its columns', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/customers')
  await show(page)

  await expect(group(page, 'Region').getByRole('checkbox')).toHaveCount(3)
  await expect(group(page, 'Joined').getByLabel('From')).toBeVisible()
  await group(page, 'Region').getByRole('checkbox', { name: 'Europe' }).check()
  await shot(page, 'filters', 'derived')
  await close(page)

  await expect(chips(page)).toHaveText([/^Region: Europe/])
  await expect(rows(page).filter({ hasNotText: 'Europe' })).toHaveCount(0)
  await expect(rows(page).first()).toContainText('Europe')
})

test('a number the column can’t hold finds nothing and breaks nothing', async ({ page }) => {
  await open(page, '?filter=stock:99999999999..')

  await expect(page.getByRole('heading', { name: 'Nothing in Products matches these filters' })).toBeVisible()

  await page.goto('/admin/products?filter=stock:..4.5')
  await expect(count(page)).toContainText(/1–\d+ of \d+/)
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('an old link opens without the filter it no longer has', async ({ page }) => {
  await open(page, '?filter=colour:red&filter=status:gone&filter=created_at:soon&filter=category:999&tab=gone')

  await expect(count(page)).toContainText('1–25 of 128')
  await expect(chips(page)).toHaveCount(0)
  await expect(filtersButton(page)).toHaveAccessibleName('Filters')
  await expect(tab(page, 'All')).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await show(page)
  await group(page, 'Category').getByRole('checkbox', { name: 'A record you can\'t see' }).click()
  await expect.poll(() => filtered(page)).not.toContain('category:999')
})

test('removing a picked record keeps the keyboard in the panel', async ({ page }) => {
  await open(page, '?filter=category:1&filter=category:2')
  await show(page)
  const picked = group(page, 'Category').getByRole('checkbox')
  await expect(picked).toHaveCount(2)

  await picked.first().focus()
  await page.keyboard.press('Space')
  await expect(picked).toHaveCount(1)
  await expect(picked).toBeFocused()

  await page.keyboard.press('Space')
  await expect(picked).toHaveCount(0)
  await expect(group(page, 'Category').getByRole('combobox', { name: 'Choose Category' })).toBeFocused()
})

const departures = {
  Escape: (page: Page) => page.keyboard.press('Escape'),
  // The page's heading, or on a phone what dims it.
  'a click outside': async (page: Page) => {
    const box = (await page.getByRole('heading', { name: 'Products', includeHidden: true }).boundingBox())!
    await page.mouse.click(box.x + 5, box.y + box.height / 2)
  },
}

for (const [how, leave] of Object.entries(departures)) {
  test(`a number typed just before ${how} counts, in the same step for Back`, async ({ page }) => {
    await open(page)
    await show(page)
    await settled(page)
    await group(page, 'Status').getByRole('checkbox', { name: 'Draft' }).check()
    await expect.poll(() => filtered(page)).toEqual(['status:draft'])

    await group(page, 'Stock').getByRole('textbox', { name: 'At least' }).fill('1')
    await leave(page)

    await expect(panel(page)).toHaveCount(0)
    await expect(chips(page)).toHaveCount(2)
    expect(filtered(page)).toEqual(['status:draft', 'stock:1..'])
    await page.goBack()
    await expect(chips(page)).toHaveCount(0)
    expect(filtered(page)).toEqual([])
  })
}

test('a number is written as the panel’s language writes it', async ({ page }) => {
  await page.route('**/api/v1/meta', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), locale: 'de' } })
  })
  await open(page)
  await show(page)
  const least = group(page, 'Price (EUR)').getByRole('textbox', { name: 'At least' })

  await least.fill('17,50')
  await expect.poll(() => filtered(page)).toEqual(['price:17.50..'])
  await expect(least).toHaveValue('17,50')
  await page.reload()
  await show(page)
  await expect(least).toHaveValue('17,50')

  await least.fill('1.000')
  await expect(least).toHaveAttribute('aria-invalid', 'true')
  await expect(least).toHaveAccessibleDescription('Write a number such as 17,50.')
  await least.press('Enter')
  expect(filtered(page)).toEqual(['price:17.50..'])
})

test('a number that can’t be read says why', async ({ page }) => {
  await open(page)
  await show(page)
  const least = group(page, 'Price (EUR)').getByRole('textbox', { name: 'At least' })

  await least.fill('17,50')

  await expect(least).toHaveAccessibleDescription('Write a number such as 17.50.')
  // Not below the edge of a panel that scrolls, give or take a pixel.
  await expect(panel(page).getByText('Write a number such as 17.50.')).toBeInViewport({ ratio: 0.9 })
  await expectAccessible(page)
  await shot(page, 'filters', 'not_a_number')
  await least.fill('17.')
  await expect(least).not.toHaveAttribute('aria-invalid')
})

test('a yes-or-no filter narrows to either, or neither', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/suppliers')
  await show(page)
  const active = group(page, 'Active')
  await expect(active.getByRole('radio', { name: 'Any' })).toBeChecked()

  await active.getByRole('radio', { name: 'No' }).check()
  await expect.poll(() => filtered(page)).toEqual(['active:false'])
  await shot(page, 'filters', 'yes_no')
  await active.getByRole('radio', { name: 'Yes' }).check()
  await expect.poll(() => filtered(page)).toEqual(['active:true'])
  await close(page)
  await expect(chips(page)).toHaveText([/^Active: Yes/])
  await show(page)
  await active.getByRole('radio', { name: 'Any' }).check()
  await expect.poll(() => filtered(page)).toEqual([])
})

test('a long list of options can be searched, and keeps what is chosen', async ({ page }) => {
  await page.route(/\/api\/v1\/resources\/products$/, async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    const status = json.filters.find((one: { name: string }) => one.name === 'status')
    status.options.push(...Array.from({ length: 8 }, (_, i) => ({ value: `s${i}`, label: `Stage ${i}` })))
    await route.fulfill({ response, json })
  })
  await open(page)
  await show(page)
  const status = group(page, 'Status')
  await status.getByRole('checkbox', { name: 'Draft' }).check()
  const search = status.getByRole('searchbox', { name: 'Search Status' })

  await search.fill('liv')
  await expect(status.getByRole('checkbox')).toHaveCount(1)
  await shot(page, 'filters', 'searched')
  await status.getByRole('checkbox', { name: 'Live' }).check()

  await expect.poll(() => filtered(page)).toEqual(['status:draft', 'status:live'])
  await search.fill('nothing like it')
  await expect(status.getByRole('checkbox')).toHaveCount(0)
  await expect(status).toContainText('No matches')
})

test('nothing found says so and offers the way back', async ({ page }) => {
  await open(page, '?filter=price:..1')

  await expect(page.getByRole('heading', { name: 'Nothing in Products matches these filters' })).toBeVisible()
  await expect(page.getByRole('heading', { name: /Nothing in Products yet/ })).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'filters', 'none')

  await page.getByRole('button', { name: 'Clear filters' }).last().click()

  await expect(count(page)).toContainText('1–25 of 128')
  expect(filtered(page)).toEqual([])
})

test('filters work with the keyboard alone', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  await filtersButton(page).focus()
  await page.keyboard.press('Enter')
  await expect(panel(page)).toBeVisible()
  // The panel takes the focus a frame after it shows, which a Tab sent before would race.
  await expect(panel(page).locator(':focus')).toHaveCount(1)
  const draft = group(page, 'Status').getByRole('checkbox', { name: 'Draft' })
  for (let i = 0; i < 4 && !(await draft.evaluate((one) => one === document.activeElement)); i++) {
    await page.keyboard.press('Tab')
  }
  await expect(draft).toBeFocused()

  await page.keyboard.press('Space')
  await expect.poll(() => filtered(page)).toEqual(['status:draft'])
  await expect(draft).toBeFocused()
  await page.keyboard.press('Escape')

  await expect(panel(page)).toHaveCount(0)
  await expect(filtersButton(page)).toBeFocused()
  await expect(count(page)).toContainText('1–12 of 12')
})

test('a slow answer never replaces a newer one', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(25)
  let answered = 0
  await page.route('**/products/records*', async (route) => {
    const slow = new URL(route.request().url()).searchParams.getAll('filter').length === 1
    if (slow) await new Promise((done) => setTimeout(done, 1500))
    await route.continue()
    answered++
  })
  await show(page)

  await group(page, 'Status').getByRole('checkbox', { name: 'Draft' }).check()
  await group(page, 'Status').getByRole('checkbox', { name: 'Live' }).check()

  await expect.poll(() => answered, { timeout: 5000 }).toBeGreaterThanOrEqual(1)
  await page.waitForTimeout(2000)
  await close(page)
  await expect(count(page)).toContainText('1–25 of 120')
})

test('a failed refresh keeps the rows, the filters and Retry', async ({ page, problems }) => {
  problems.allowConsole(/Failed to load resource|ERR_FAILED|NetworkError|access control|Load failed|Blocked by/i)
  await page.clock.install()
  await open(page, '?filter=status:draft')
  await expect(rows(page)).toHaveCount(12)
  await page.route('**/products/records*', (route) => route.abort())

  await page.clock.fastForward('00:31')
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))

  await expect(page.getByRole('alert')).toContainText('This list couldn’t be refreshed.')
  await expect(rows(page)).toHaveCount(12)
  await expect(chips(page)).toHaveCount(1)
  await page.unroute('**/products/records*')
  await page.getByRole('button', { name: 'Retry' }).click()
  await expect(page.getByRole('alert')).toHaveCount(0)
})
