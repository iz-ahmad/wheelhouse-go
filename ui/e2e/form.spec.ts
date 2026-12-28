import type { Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn, test } from './fixtures'

type Who = 'admin' | 'support'

async function open(page: Page, server: string, path: string, who: Who = 'admin') {
  await signIn(page, who, server)
  await page.goto(`${server}/admin${path}`)
}

const heading = (page: Page, name: string | RegExp) => page.getByRole('heading', { level: 1, name })
const field = (page: Page, name: string) => page.getByLabel(name, { exact: false })
const textbox = (page: Page, name: RegExp) => page.getByRole('textbox', { name })
const tab = (page: Page, name: RegExp) => page.getByRole('tab', { name })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

interface Detail {
  values: Record<string, { value: string | null }>
}

async function record(page: Page, server: string, key: string | number): Promise<Detail['values']> {
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records/${key}`)
  expect(response.status()).toBe(200)

  return ((await response.json()) as Detail).values
}

async function fill(page: Page, name: string) {
  await textbox(page, /^Name/).fill(name)
  await field(page, 'Status').selectOption('live')
  await textbox(page, /^Price(?! currency)/).fill('12.50')
  await page.getByRole('combobox', { name: 'Price currency' }).selectOption('EUR')
}

test('creating, editing and reloading a product', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await page.getByRole('link', { name: 'New product' }).click()
  await expect(heading(page, 'New product')).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'form', 'create')

  await fill(page, 'Ash stool')
  await button(page, 'Create').click()

  await expect(heading(page, 'Ash stool')).toBeFocused()
  expect(new URL(page.url()).pathname).toBe('/admin/products/129')
  await expect(page.getByRole('status').filter({ hasText: 'Product created.' })).toBeVisible()
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumb' })
  await expect(crumbs.getByRole('link', { name: 'Products' })).toBeVisible()
  await expect(crumbs).toContainText('Ash stool')
  await page.getByRole('main').getByRole('link', { name: 'Edit', exact: true }).click()
  // A primary button stays readable under the pointer.
  await button(page, 'Save').hover()
  await expectAccessible(page)
  await shot(page, 'form', 'record')

  await textbox(page, /^Name/).fill('Ash footstool')
  await button(page, 'Save').click()

  await expect(page.getByRole('status').filter({ hasText: 'Changes saved.' })).toBeVisible()
  await expect(heading(page, 'Ash footstool')).toBeVisible()
  await page.reload()
  await expect(textbox(page, /^Name/)).toHaveValue('Ash footstool')
  await expect(textbox(page, /^Price(?! currency)/)).toHaveValue('12.50')

  await crumbs.getByRole('link', { name: 'Products' }).click()
  await page.getByRole('searchbox', { name: 'Search' }).fill('footstool')
  await page.getByRole('link', { name: 'Ash footstool' }).click()
  await expect(heading(page, 'Ash footstool')).toBeFocused()
})

test('errors sit by their fields, and focus moves to the first, in another tab too', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/products/new')
  await tab(page, /Stock/).click()
  await textbox(page, /^Stock/).fill('-1')
  await tab(page, /Details/).click()

  await button(page, 'Create').click()

  const name = textbox(page, /^Name/)
  await expect(name).toBeFocused()
  await expect(name).toHaveAttribute('aria-invalid', 'true')
  await expect(name).toHaveAccessibleDescription(/name field is required/)
  await expect(page.getByRole('heading', { name: 'Check the form' })).toBeVisible()
  await expect(tab(page, /Stock/)).toContainText('has errors')
  await expectAccessible(page)
  await shot(page, 'form', 'errors')

  await fill(page, 'Ash stool')
  await button(page, 'Create').click()

  const stock = textbox(page, /^Stock/)
  await expect(tab(page, /Stock/)).toHaveAttribute('aria-selected', 'true')
  await expect(stock).toBeFocused()
  await expect(stock).toHaveAccessibleDescription(/at least 0/)

  await tab(page, /Details/).click()
  await page.getByRole('link', { name: /stock field/ }).click()
  await expect(stock).toBeFocused()
})

test('a field says it is wrong when it is left', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/products/new')
  await tab(page, /Stock/).click()
  const stock = textbox(page, /^Stock/)

  await stock.fill('many')
  await stock.blur()

  await expect(stock).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByRole('heading', { name: 'Check the form' })).toHaveCount(0)
  await stock.fill('4')
  await expect(stock).not.toHaveAttribute('aria-invalid')
})

test('a double click creates one record', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  let posts = 0
  await page.route('**/resources/products/records', async (route) => {
    if (route.request().method() === 'POST' && !route.request().headers()['precognition']) {
      posts++
      await new Promise((resolve) => setTimeout(resolve, 400))
    }
    await route.continue()
  })
  await fill(page, 'Ash stool')

  await button(page, 'Create').dblclick()

  await expect(heading(page, 'Ash stool')).toBeVisible()
  expect(posts).toBe(1)
})

test('create and create another keeps going', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  await fill(page, 'Ash stool')

  await button(page, 'Create & create another').click()

  await expect(page.getByRole('status').filter({ hasText: 'Product created.' })).toBeVisible()
  await expect(textbox(page, /^Name/)).toHaveValue('')
  await expect(textbox(page, /^Name/)).toBeFocused()
  expect(new URL(page.url()).pathname).toBe('/admin/products/new')
  expect((await record(page, ownServer, 129)).name?.value).toBe('Ash stool')
})

test('saving one field leaves a precise time alone', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/1/edit')
  await expect(textbox(page, /^Name/)).toBeVisible()
  const before = await record(page, ownServer, 1)
  expect(before.restocked_at?.value).toContain('.123456')

  await textbox(page, /^Name/).fill('Renamed')
  await button(page, 'Save').click()

  await expect(page.getByRole('status').filter({ hasText: 'Changes saved.' })).toBeVisible()
  const after = await record(page, ownServer, 1)
  expect(after.name?.value).toBe('Renamed')
  expect(after.restocked_at?.value).toBe(before.restocked_at?.value)
})

test('a field appears with its condition, and its value isn’t saved while hidden', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  const available = field(page, 'Available from')
  await expect(available).toHaveCount(0)

  await fill(page, 'Ash stool')
  await field(page, 'Status').selectOption('draft')
  await available.fill('2027-03-01')
  await field(page, 'Status').selectOption('live')
  await expect(available).toHaveCount(0)
  await button(page, 'Create').click()

  await expect(heading(page, 'Ash stool')).toBeVisible()
  expect((await record(page, ownServer, 129)).available_on?.value).toBeNull()
})

test('support can open a user and not edit it', async ({ page }) => {
  await open(page, process.env.E2E_OPEN_URL as string, '/users/1', 'support')

  await expect(heading(page, 'Ada Admin')).toBeVisible()
  await expect(page.getByRole('definition').filter({ hasText: 'admin@example.com' })).toBeVisible()
  await expect(button(page, 'Save')).toHaveCount(0)
  await expect(page.getByRole('textbox')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'form', 'read_only')
})

test('a member is refused by address, and another region’s customer isn’t found', async ({ page, problems }) => {
  problems.allowConsole(/status of 40[34]/)
  const server = process.env.E2E_OPEN_URL as string
  await signIn(page, 'member', server)
  expect((await page.goto(`${server}/admin/products/1/edit`))?.status()).toBe(403)

  await page.context().clearCookies()
  // Customer 16 is the first outside the EU.
  await open(page, server, '/customers/16', 'support')
  await expect(heading(page, 'Page not found')).toBeVisible()
})

test('the whole form works from the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  const name = textbox(page, /^Name/)
  await name.focus()
  await page.keyboard.type('Ash stool')
  await field(page, 'Status').focus()
  await page.keyboard.type('Live')
  await textbox(page, /^Price(?! currency)/).focus()
  await page.keyboard.type('3')
  await page.getByRole('combobox', { name: 'Price currency' }).focus()
  await page.keyboard.type('EUR')
  await tab(page, /Details/).focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  await textbox(page, /^Stock/).focus()
  await page.keyboard.type('7')

  await page.keyboard.press('Enter')

  await expect(heading(page, 'Ash stool')).toBeVisible()
  expect((await record(page, ownServer, 129)).stock?.value).toBe('7')
})

test('the heading takes focus when the form arrives after the record', async ({ page }) => {
  await open(page, process.env.E2E_OPEN_URL as string, '/products')
  await page.route('**/resources/products/form', async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 300))
    await route.continue()
  })

  await page.getByRole('table').getByRole('link').first().click()

  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

test('a price and its currency share their row, inside the window', async ({ page }) => {
  await open(page, process.env.E2E_OPEN_URL as string, '/products/new')
  const price = textbox(page, /^Price(?! currency)/)
  const currency = page.getByRole('combobox', { name: 'Price currency' })

  for (const width of [360, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    const amount = (await price.boundingBox())!
    const code = (await currency.boundingBox())!

    expect(amount.width, `amount at ${width}`).toBeGreaterThan(code.width)
    expect(code.x, `overlap at ${width}`).toBeGreaterThanOrEqual(amount.x + amount.width)
    expect(code.x + code.width, `edge at ${width}`).toBeLessThanOrEqual(width)
  }
})

test('a resource that can’t be created says so', async ({ page }) => {
  await open(page, process.env.E2E_OPEN_URL as string, '/users/new')

  await expect(heading(page, "You can't create Users")).toBeVisible()
  await expect(button(page, 'Create')).toHaveCount(0)
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).not.toContainText('create')
  await expectAccessible(page)
  await shot(page, 'form', 'creating_off')
})

test('a record the user may not view says so, outside the breadcrumb', async ({ page, problems }) => {
  problems.allowConsole(/status of 403/)
  // The policy refuses this one record of a resource that is in the menu.
  await page.route('**/resources/products/records/1', (route) => route.fulfill({ status: 403, json: { message: 'No.' } }))
  await signIn(page, 'admin')
  await page.goto('/admin/products/1/edit')

  await expect(heading(page, /^You can.t open/)).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Products')
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).not.toContainText('open')
})

test('the breadcrumb of a record that isn’t there ends at the resource', async ({ page, problems }) => {
  problems.allowConsole(/status of 404/)
  await signIn(page, 'admin')
  await page.goto('/admin/products/999999')

  await expect(heading(page, 'Page not found')).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('listitem').last()).toHaveText('Products')
})

test('a record that didn’t load can be tried again', async ({ page, problems }) => {
  problems.allowConsole(/status of 500/)
  const server = process.env.E2E_OPEN_URL as string
  await signIn(page, 'admin', server)
  let down = true
  await page.route('**/resources/products/records/1', (route) => (down ? route.fulfill({ status: 500, json: { message: 'Server Error' } }) : route.continue()))
  await page.goto(`${server}/admin/products/1/edit`)

  // The query tries again by itself first.
  await expect(page.getByRole('heading', { name: 'This record couldn’t load.' })).toBeVisible({ timeout: 15_000 })
  down = false
  await button(page, 'Retry').click()

  await expect(textbox(page, /^Name/)).toBeVisible()
})

test('every field sits on a card, and no card in a card', async ({ page }) => {
  const server = process.env.E2E_OPEN_URL as string
  for (const [path, who] of [['/products/1/edit', 'admin'], ['/products/new', 'admin'], ['/suppliers/new', 'admin'], ['/users/1', 'support']] as const) {
    await open(page, server, path, who)
    await expect(page.locator('main :is(input, select, dd)').first()).toBeAttached()

    const bare = () =>
      page.locator('main :is(input, select, textarea, dd, [role=combobox])').evaluateAll((all) =>
        all.filter((one) => !one.closest('[data-card], [aria-hidden=true]')).map((one) => one.outerHTML),
      )

    // The picker takes its button's place once its script is here.
    await expect.poll(bare, path).toEqual([])
    await expect(page.locator('[data-card] [data-card]'), path).toHaveCount(0)
  }
})

test('a yes-or-no field is a switch', async ({ page, ownServer }) => {
  await open(page, ownServer, '/suppliers/new')
  const active = page.getByRole('switch', { name: 'Active' })
  await expect(active).toBeVisible()
  await active.setChecked(false)

  await active.press('Space')
  await expect(active).toBeChecked()
  await page.getByText('Active', { exact: true }).click()
  await expect(active).not.toBeChecked()
  await active.click()
  await textbox(page, /^Name/).fill('North Mill')
  await textbox(page, /email/i).fill('hello@example.com')
  await textbox(page, /^Country/).fill('SE')
  await button(page, 'Create').click()

  await expect(heading(page, 'North Mill')).toBeVisible()
  await page.reload()
  await expect(active).toBeChecked()
})

test('controls can be seen in high contrast', async ({ page, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit has no forced colors')
  const server = process.env.E2E_OPEN_URL as string
  await page.emulateMedia({ forcedColors: 'active' })
  await open(page, server, '/suppliers/new')

  await expect(page.getByRole('switch', { name: 'Active' })).toHaveCSS('appearance', 'auto')

  await open(page, server, '/products/1/edit')
  await textbox(page, /^Name/).focus()
  await expect(textbox(page, /^Name/)).toHaveCSS('outline-style', 'solid')
  const line = page.locator('[data-tab-line]')
  await expect(line).toBeVisible()
  const [painted, behind] = await line.evaluate((element) => [
    getComputedStyle(element).backgroundColor,
    getComputedStyle(element.closest('[data-card]') as Element).backgroundColor,
  ])
  expect(painted).not.toBe(behind)
})

test('an open choice is picked with the mouse', async ({ page, browserName, ownServer }) => {
  test.skip(browserName === 'firefox', 'Firefox opens the system’s own list')
  await open(page, ownServer, '/products/1/edit')
  const status = page.getByRole('combobox', { name: 'Status' })
  await expect(status).toHaveValue('live')

  await status.click()
  await expect(page.getByRole('option', { name: 'Draft' })).toBeInViewport()
  await expectAccessible(page)
  await shot(page, 'form', 'open_select')
  await page.getByRole('option', { name: 'Draft' }).click()

  await expect(status).toHaveValue('draft')
  await button(page, 'Save').click()
  await expect(page.getByText('Changes saved.')).toBeVisible()
  expect((await record(page, ownServer, 1)).status).toMatchObject({ value: 'draft' })
})

test('every shape of layout puts each field on one card', async ({ page }) => {
  const server = process.env.E2E_OPEN_URL as string
  const leaf = (name: string) => ({ kind: 'field', field: name })
  const stack = (...children: object[]) => ({ kind: 'stack', children })
  const grid = (...children: object[]) => ({ kind: 'grid', columns: 2, children })
  const shapes = {
    'a grid at the root': grid(leaf('name'), leaf('weight')),
    'a field at the root': leaf('name'),
    'stacks in a grid': grid(stack(leaf('name'), leaf('category')), stack(leaf('weight'))),
    'a stack in a section': stack({ kind: 'section', title: 'Basics', children: [stack(leaf('name'))] }),
    'a stack in a tab': stack({ kind: 'tabs', children: [{ kind: 'tab', title: 'One', children: [stack(leaf('name'))] }] }),
  }
  let layout: object = {}
  await page.route('**/resources/products/form', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), layout } })
  })

  for (const [shape, tree] of Object.entries(shapes)) {
    layout = tree
    await open(page, server, '/products/1/edit')
    await expect(textbox(page, /^Name/)).toBeVisible()

    const bare = await page
      .locator('main :is(input, textarea)')
      .evaluateAll((all) => all.filter((one) => !one.closest('[data-card], [aria-hidden=true]')).length)

    expect(bare, shape).toBe(0)
    await expect(page.locator('[data-card] [data-card]'), shape).toHaveCount(0)
  }
})

test('the picker shows what Enter would take in high contrast', async ({ page, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit has no forced colors')
  await page.emulateMedia({ forcedColors: 'active' })
  await open(page, process.env.E2E_OPEN_URL as string, '/products/1/edit')
  await page.getByRole('combobox', { name: /^Category/ }).click()
  await expect(page.getByRole('option', { name: 'Kitchen' })).toBeVisible()

  await page.keyboard.press('ArrowDown')

  await expect(page.locator('[role=option][data-highlighted]')).toHaveCSS('outline-style', 'solid')
})

test('a long choice fits a narrow screen', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'only where the open list is ours to draw')
  const long = 'Held back until the supplier confirms the next delivery window in writing'
  await page.setViewportSize({ width: 360, height: 740 })
  await page.route('**/resources/products/form', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.fields.find((one: { name: string }) => one.name === 'status').options[1].label = long
    await route.fulfill({ response, json })
  })
  await open(page, process.env.E2E_OPEN_URL as string, '/products/1/edit')
  const status = page.getByRole('combobox', { name: 'Status' })
  await expect(status).toHaveValue('live')
  const closed = (await status.boundingBox())!

  expect(closed.height).toBeLessThanOrEqual(40)
  await status.click()
  const option = page.getByRole('option', { name: long })
  await expect(option).toBeVisible()
  await settled(page)
  const box = (await option.boundingBox())!

  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(360)
})

test('the saving sign waits like every loading state', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/1/edit')
  await textbox(page, /^Name/).fill('Held')
  await page.route('**/resources/products/records/1', async (route) => {
    if (route.request().method() !== 'PUT') return route.continue()
  })

  await button(page, 'Save').click()

  const sign = page.locator('[data-savebar] svg')
  await expect(sign).toBeAttached()
  const delay = await sign.evaluate((icon) => {
    const style = getComputedStyle(icon.parentElement as Element)
    return `${style.animationName} ${style.animationDelay}`
  })
  expect(delay).toBe('wh-wait 0.15s')
})
