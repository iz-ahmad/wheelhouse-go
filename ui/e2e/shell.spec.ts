import type { Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn, test } from './fixtures'

const products = { level: 1, name: 'Products' } as const
const ended = 'Your session has ended.'

const mobile = (page: Page) => (page.viewportSize()?.width ?? 1280) < 1024

async function open(page: Page, path = '/admin', who: 'admin' | 'support' = 'admin') {
  await signIn(page, who)
  await page.goto(path)
}

// The sidebar is a drawer on small screens.
async function menu(page: Page) {
  if (mobile(page)) {
    await page.getByRole('button', { name: 'Open menu' }).click()
  }

  return page.getByRole('navigation', { name: 'Resources' })
}

async function theme(page: Page, name: 'System' | 'Light' | 'Dark') {
  await page.getByRole('button', { name: /Ada Admin/ }).click()
  await page.getByRole('menuitemradio', { name }).click()
}

test('the shell loads its interface once, compressed', async ({ page }) => {
  await signIn(page, 'admin')
  const requested: string[] = []
  const encodings: (string | undefined)[] = []
  page.on('request', (request) => requested.push(new URL(request.url()).pathname))
  page.on('response', (response) => {
    // A font is compressed by its own format.
    if (/^\/admin\/assets\/.*\.(js|css)$/.test(new URL(response.url()).pathname)) {
      encodings.push(response.headers()['content-encoding'])
    }
  })

  await page.goto('/admin')

  await expect(page.getByRole('heading', products)).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/products')
  await expect(page).toHaveTitle('Products · Wheelhouse sample')
  expect(requested.filter((path) => /^\/admin\/assets\/main-[^/]+\.js$/.test(path))).toHaveLength(1)
  expect(requested.filter((path) => /^\/admin\/assets\/List-[^/]+\.js$/.test(path))).toHaveLength(1)
  expect(encodings.length).toBeGreaterThanOrEqual(3)
  for (const encoding of encodings) {
    expect(['br', 'gzip']).toContain(encoding)
  }
  await expectAccessible(page)
  await shot(page, 'shell', 'ready')
})

test('the menu lists what the user may open, under its groups', async ({ page }) => {
  await open(page)

  const nav = await menu(page)

  for (const name of ['Categories', 'Suppliers', 'Users', /^Products\s*128$/, 'Customers']) {
    await expect(nav.getByRole('link', { name, exact: typeof name === 'string' })).toBeVisible()
  }
  await expect(nav.getByRole('list', { name: 'Shop' }).getByRole('link')).toHaveText([/Products/])
  await expect(nav.getByRole('list', { name: 'People' }).getByRole('link')).toHaveText([/Customers/])
  await expect(nav.getByRole('link', { name: /Products/ })).toHaveAttribute('aria-current', 'page')
  await expectAccessible(page)
  await shot(page, 'shell', 'menu')
})

test('support is not offered suppliers', async ({ page }) => {
  await open(page, '/admin', 'support')

  const nav = await menu(page)

  await expect(nav.getByRole('link', { name: 'Customers' })).toBeVisible()
  await expect(nav.getByRole('link', { name: 'Suppliers' })).toHaveCount(0)
})

test('choosing a resource moves to it, by mouse', async ({ page }) => {
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()

  await (await menu(page)).getByRole('link', { name: 'Customers' }).click()

  const heading = page.getByRole('heading', { level: 1, name: 'Customers' })
  await expect(heading).toBeFocused()
  await expect(page).toHaveTitle('Customers · Wheelhouse sample')
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Customers')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(new URL(page.url()).pathname).toBe('/admin/customers')

  await page.goBack()
  await expect(page.getByRole('heading', products)).toBeVisible()
})

test('the whole shell works from the keyboard', async ({ page, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit reaches links with Tab only when the system setting says so')
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()

  await page.keyboard.press('Tab')
  const skip = page.getByRole('link', { name: 'Skip to content' })
  await expect(skip).toBeFocused()
  await expect(skip).toBeInViewport()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', products)).toBeFocused()

  await page.goto('/admin/products')
  await expect(page.getByRole('heading', products)).toBeVisible()
  if (mobile(page)) {
    const trigger = page.getByRole('button', { name: 'Open menu' })
    await trigger.focus()
    await page.keyboard.press('Enter')
    const drawer = page.getByRole('dialog', { name: 'Menu' })
    await expect(drawer).toBeVisible()
    for (let i = 0; i < 12; i++) {
      await page.keyboard.press('Tab')
      await expect(drawer.locator(':focus')).toHaveCount(1)
    }
    await expectAccessible(page)
    await shot(page, 'shell', 'drawer')
    await page.keyboard.press('Escape')
    await expect(drawer).toHaveCount(0)
    await expect(trigger).toBeFocused()
    await page.keyboard.press('Enter')
  }
  const link = page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: 'Customers' })
  await link.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { level: 1, name: 'Customers' })).toBeFocused()
})

test('a trailing slash still marks the current page', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })

  await open(page, '/admin/products/')

  await expect(page.getByRole('heading', products)).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByText('Products')).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: /Products/ })).toHaveAttribute('aria-current', 'page')
})

test('choosing the current page in the drawer keeps the focus', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()
  const trigger = page.getByRole('button', { name: 'Open menu' })
  await trigger.click()

  await page.getByRole('dialog', { name: 'Menu' }).getByRole('link', { name: /Products/ }).click()

  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(trigger).toBeFocused()
})

test('Back brings the search back to its box', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await open(page)
  const box = page.getByRole('searchbox', { name: 'Search' })
  await box.fill('Jute')
  await expect(page).toHaveURL(/search=Jute/)
  await page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: /Products/ }).click()
  await expect(box).toHaveValue('')

  await page.goBack()

  await expect(box).toHaveValue('Jute')
})

test('a collapsed sidebar stays collapsed, and still names its links', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()
  const saved = page.waitForResponse('**/api/v1/preferences')

  await page.getByRole('button', { name: 'Collapse sidebar' }).click()
  expect((await saved).status()).toBe(204)
  await page.reload()

  await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeVisible()
  const customers = page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: 'Customers' })
  await customers.hover()
  await expect(page.getByRole('tooltip').or(page.locator('[data-tooltip]'))).toHaveText('Customers')
  await expectAccessible(page)
  await shot(page, 'shell', 'collapsed')
  const boxes = async () => [(await customers.boundingBox())!, (await page.locator('[data-tooltip]').boundingBox())!] as const
  const [link, beside] = await boxes()
  expect(beside.x).toBeGreaterThanOrEqual(link.x + link.width)
  await page.mouse.move(600, 400)
  // It is still there while it fades, so the next check could pass on it.
  await expect(page.locator('[data-tooltip]')).toBeHidden()
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  await customers.hover()
  await expect(page.locator('[data-tooltip]')).toBeVisible()
  const [mirrored, before] = await boxes()
  expect(before.x + before.width).toBeLessThanOrEqual(mirrored.x)
  await page.evaluate(() => (document.documentElement.dir = 'ltr'))
  await page.getByRole('button', { name: 'Expand sidebar' }).click()
  await expect(page.getByRole('button', { name: 'Collapse sidebar' })).toBeVisible()
})

test('a long menu scrolls by itself', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  await page.route('**/api/v1/meta', async (route) => {
    const response = await route.fetch()
    const meta = await response.json()
    const items = Array.from({ length: 40 }, (_, index) => ({
      ...meta.navigation[0],
      slug: `resource-${index}`,
      label: `A resource with quite a long name ${index}`,
    }))

    return route.fulfill({ response, json: { ...meta, navigation: [...meta.navigation, ...items] } })
  })
  await open(page, '/admin/categories')
  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeVisible()
  const last = page.getByRole('link', { name: 'A resource with quite a long name 39' })
  const bar = page.getByRole('banner')

  for (const dir of ['ltr', 'rtl']) {
    await page.evaluate((to) => (document.documentElement.dir = to), dir)
    const before = await bar.boundingBox()
    await last.scrollIntoViewIfNeeded()

    await expect(last).toBeInViewport()
    expect(await bar.boundingBox()).toEqual(before)
    expect(await page.evaluate(() => [scrollY, document.documentElement.scrollWidth - document.documentElement.clientWidth])).toEqual([0, 0])
  }
})

test('the menu stays in sight on a long page', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  await open(page, '/admin/products?per_page=100')
  await expect(page.getByRole('heading', products)).toBeVisible()
  await expect(page.getByRole('row').nth(60)).toBeAttached()

  await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))

  expect(await page.evaluate(() => scrollY)).toBeGreaterThan(500)
  await expect(page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: 'Users' })).toBeInViewport()
})

test('the theme applies at once and is there before the page paints', async ({ page }) => {
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()
  const saved = page.waitForResponse('**/api/v1/preferences')

  await theme(page, 'Dark')

  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  expect((await saved).status()).toBe(204)
  expect(await (await page.request.get('/admin')).text()).toContain('data-theme="dark"')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.getByRole('heading', products)).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: /Ada Admin/ }).click()
  await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toBeChecked()
  await expect(page.getByRole('menu')).toContainText('admin@example.com')
  await expectAccessible(page)
  await shot(page, 'shell', 'user_menu')
  await page.getByRole('menuitemradio', { name: 'System' }).click()
  await expect(page.locator('html')).not.toHaveAttribute('data-theme')
})

test('a theme that cannot be saved stays for the page, and the menu says so', async ({ page, problems }) => {
  problems.allowConsole(/status of 500/)
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()
  await page.route('**/api/v1/preferences', (route) => route.fulfill({ status: 500, json: { message: 'Server Error' } }))

  await theme(page, 'Dark')

  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  const button = page.getByRole('button', { name: /Ada Admin/ })
  if ((await page.getByRole('menu').count()) === 0) {
    await button.click()
  }
  await expect(page.getByRole('menu')).toContainText("Your choice couldn't be saved. It stays for this page.")
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test('a deep link opens the shell, and reloads to it', async ({ page }) => {
  await open(page, '/admin/customers')

  const heading = page.getByRole('heading', { level: 1, name: 'Customers' })
  await expect(heading).toBeVisible()
  await page.reload()

  await expect(heading).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/customers')
})

test('a page that does not exist says so', async ({ page, problems }) => {
  problems.allowConsole(/status of 404/)
  for (const path of ['/admin/nope', '/admin/anything/here']) {
    await open(page, path)
    await expect(page.getByRole('heading', { level: 1, name: 'Page not found' })).toBeVisible()
    await expect(page).toHaveTitle('Page not found · Wheelhouse sample')
  }
  await expectAccessible(page)
  await shot(page, 'shell', 'not_found')
})

test('a panel with no resources says what to add', async ({ page }) => {
  await signIn(page, 'admin')
  await page.route('**/api/v1/meta', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), navigation: [] } })
  })

  await page.goto('/admin')

  await expect(page.getByRole('heading', { level: 1, name: 'Nothing here yet' })).toBeVisible()
  await expect(page.getByText('Config.Resources')).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'shell', 'no_resources')
})

test('a failed request can be retried from the keyboard', async ({ page, problems }) => {
  problems.allowConsole(/Failed to load resource|ERR_FAILED|NetworkError|access control checks|Load failed/i)
  await signIn(page, 'admin')
  await page.route('**/api/v1/meta', (route) => route.abort(), { times: 2 })

  await page.goto('/admin')

  const alert = page.getByRole('alert')
  const retry = page.getByRole('button', { name: 'Retry' })
  await expect(alert).toContainText('The panel couldn’t load.')
  await expect(alert).toContainText("The server can't be reached.")
  await expectAccessible(page)
  await shot(page, 'shell', 'load_failed')

  await retry.focus()
  await page.keyboard.press('Enter')
  await expect(retry).toBeFocused()
  await page.keyboard.press('Enter')

  await expect(page.getByRole('heading', products)).toBeVisible()
})

test('an ended session is said in words', async ({ page, problems }) => {
  problems.allowConsole(/status of 401/)
  await signIn(page, 'admin')
  await page.route('**/api/v1/meta', (route) =>
    route.fulfill({ status: 401, json: { message: 'Unauthenticated.' } }),
  )

  await page.goto('/admin')

  await expect(page.getByRole('alert')).toContainText(ended)
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeFocused()
  await shot(page, 'shell', 'session_ended')
})

test('a session that ends midway replaces the page', async ({ page, problems }) => {
  problems.allowConsole(/status of 401/)
  await open(page)
  await expect(page.getByRole('heading', products)).toBeVisible()
  await page.route('**/api/v1/preferences', (route) =>
    route.fulfill({ status: 401, json: { message: 'Unauthenticated.' } }),
  )

  await theme(page, 'Dark')

  await expect(page.getByRole('alert')).toContainText(ended)
  await expect(page.getByRole('navigation')).toHaveCount(0)
})

test('right-to-left text never scrolls sideways', async ({ page, problems }) => {
  problems.allowConsole(/status of 401/)
  const fits = () =>
    page.evaluate(() => {
      document.documentElement.dir = 'rtl'
      return document.documentElement.scrollWidth - document.documentElement.clientWidth
    })

  await page.goto('/admin')
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    expect(await fits()).toBeLessThanOrEqual(0)
  }

  await signIn(page, 'admin')
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/admin')
    await expect(page.getByRole('heading', products)).toBeVisible()
    expect(await fits()).toBeLessThanOrEqual(0)
  }
  await shot(page, 'shell', 'right_to_left')
})

// Firefox logs a caught React error as JSHandle@object.
const brokenScript = /JSHandle@object|Failed to load|ERR_FAILED|dynamically imported module|module script|access control|Load failed|TypeError|Cannot read|null is not|can't access property|error/i

test('a script that fails to load leaves a way back, not a blank page', async ({ page, problems }) => {
  problems.allowConsole(brokenScript)
  await signIn(page, 'admin')
  await page.route('**/assets/List-*.js', (route) => route.abort(), { times: 1 })

  await page.goto('/admin')

  const alert = page.getByRole('alert')
  await expect(alert).toContainText('The panel couldn’t load.')
  await expectAccessible(page)
  await shot(page, 'shell', 'script_failed')
  await page.getByRole('button', { name: 'Reload' }).click()
  await expect(page.getByRole('heading', products)).toBeVisible()
})

test('an answer the interface cannot show leaves a way back', async ({ page, problems }) => {
  problems.allowConsole(brokenScript)
  await signIn(page, 'admin')
  await page.route('**/api/v1/meta', (route) => route.fulfill({ json: null }))

  await page.goto('/admin')

  await expect(page.getByRole('alert')).toContainText('The panel couldn’t load.')
  await expect(page.getByRole('button', { name: 'Reload' })).toBeVisible()
})

test('a first script that never arrives leaves words on the page', async ({ page, problems }) => {
  problems.allowConsole(brokenScript)
  await signIn(page, 'admin')
  await page.route('**/assets/main-*.js', (route) => route.abort())

  await page.goto('/admin')

  await expect(page.getByText('Loading… If this stays, reload the page.')).toBeVisible()
})

test('without JavaScript the page says only that it is needed', async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false, baseURL: process.env.E2E_OPEN_URL })
  const page = await context.newPage()
  await signIn(page, 'admin')

  await page.goto('/admin')

  // Playwright's text search skips <noscript>.
  expect((await page.locator('body').innerText()).trim()).toBe('Turn on JavaScript to use this panel.')
  await context.close()
})

test('the menu opens on the first press, on a slow connection', async ({ page }) => {
  await signIn(page, 'admin')
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/assets/UserMenu-*.js', async (route) => {
    await held
    await route.continue()
  })
  await page.goto('/admin')
  await expect(page.getByRole('heading', products)).toBeVisible()

  const button = page.getByRole('button', { name: /Ada Admin/ })
  await expect(button).toHaveAttribute('aria-expanded', 'false')
  await button.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menu')).toHaveCount(0)
  release()

  await expect(page.getByRole('menu')).toContainText('admin@example.com')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(button).toBeFocused()
})

test('a button keeps the focus when its script arrives', async ({ page }) => {
  await signIn(page, 'admin')
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/assets/UserMenu-*.js', async (route) => {
    await held
    await route.continue()
  })
  await page.goto('/admin')
  await expect(page.getByRole('heading', products)).toBeVisible()
  const button = page.getByRole('button', { name: /Ada Admin/ })
  await button.focus()
  const arrived = page.waitForResponse('**/assets/UserMenu-*.js')

  release()
  await arrived

  await expect(button).toHaveAttribute('aria-haspopup', 'menu')
  await expect(button).toBeFocused()
})

test('a drawer that fails to load can be tried again', async ({ page, problems }) => {
  problems.allowConsole(brokenScript)
  await page.setViewportSize({ width: 390, height: 800 })
  await signIn(page, 'admin')
  let broken = true
  let tries = 0
  await page.route('**/assets/Drawer-*.js*', (route) => {
    tries++
    return broken ? route.abort() : route.continue()
  })
  await page.goto('/admin')
  await expect(page.getByRole('heading', products)).toBeVisible()
  const trigger = page.getByRole('button', { name: 'Open menu' })
  await trigger.click()
  await expect.poll(() => tries).toBeGreaterThan(0)
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('heading', products)).toBeVisible()

  broken = false
  await trigger.click()

  await expect(page.getByRole('dialog', { name: 'Menu' })).toBeVisible()
})

test('a long name beside the folded menu leaves its link free', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  const long = 'Customer support conversations'
  await page.route('**/api/v1/meta', async (route) => {
    const response = await route.fetch()
    const meta = await response.json()
    // The last link in the menu.
    meta.navigation.find((item: { label: string }) => item.label === 'Events').label = long
    await route.fulfill({ response, json: meta })
  })
  await open(page)
  await page.getByRole('button', { name: 'Collapse sidebar' }).click()
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  // The menu is still folding, and a scroll or a move under the pointer hides a tooltip.
  await settled(page)
  const links = page.getByRole('navigation', { name: 'Resources' }).getByRole('link')
  const tooltip = page.locator('[data-tooltip]')
  await links.first().hover()
  await expect(tooltip).toBeVisible()

  await links.last().hover()

  await expect(tooltip).toHaveText(long)
  const [link, bubble] = [(await links.last().boundingBox())!, (await tooltip.boundingBox())!]
  expect(bubble.x + bubble.width).toBeLessThanOrEqual(link.x)
})

test('a folded menu keeps its width for the icons', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  await open(page)
  await page.getByRole('button', { name: 'Collapse sidebar' }).click()

  // A scrollbar that takes room would squeeze 64 px to nothing.
  const bar = page.getByRole('navigation', { name: 'Resources' }).locator('xpath=ancestor::*[contains(@class,"sticky")][1]')
  await expect(bar).toHaveCSS('scrollbar-width', 'none')
})

// Each part is one the reader asks for, on a page served before a new build.
for (const [script, path, press] of [
  [
    'ActionDialog',
    '/products/4/edit',
    async (page: Page) => {
      await page.getByRole('button', { name: 'Actions', exact: true }).click()
      await page.getByRole('menuitem', { name: 'Archive', exact: true }).click()
    },
  ],
  ['ActionMenu', '/products/4/edit', (page: Page) => page.getByRole('button', { name: 'Actions', exact: true }).click()],
  ['SelectionBar', '/products', (page: Page) => page.getByRole('checkbox', { name: 'Select Jute rug' }).check()],
  [
    'BulkDialog',
    '/products?search=Jute',
    async (page: Page) => {
      await page.getByRole('checkbox', { name: 'Select Jute rug' }).check()
      await page.getByRole('region', { name: 'Selection' }).getByRole('button', { name: 'Actions', exact: true }).click()
      await page.getByRole('menuitem', { name: 'Archive', exact: true }).click()
    },
  ],
  ['FilterPanel', '/products', (page: Page) => page.getByRole('button', { name: /^Filters/ }).click()],
] as const) {
  test(`a part that never arrives is said: ${script}`, async ({ page, problems }) => {
    problems.allowConsole(brokenScript)
    await page.route(`**/assets/${script}-*.js`, (route) => route.abort())
    await open(page, `/admin${path}`)

    await press(page)

    await expect(page.getByRole('status').filter({ hasText: 'Part of the panel didn’t load. Reload the page to try again.' })).toBeVisible()
    if (script === 'ActionDialog') {
      await expectAccessible(page)
      await shot(page, 'shell', 'part_missing')
    }
  })
}

test('a part that never arrives behind a dialog is read out too', async ({ page, problems }) => {
  problems.allowConsole(brokenScript)
  await page.route('**/assets/Picker-*.js', (route) => route.abort())
  await open(page, '/admin/products/4/edit')
  await page.getByRole('button', { name: 'Actions', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Move to category', exact: true }).click()

  await page.getByRole('alertdialog').getByRole('combobox', { name: /^Category/ }).click()

  // A query by role leaves out what a screen reader can't reach.
  await expect(page.getByRole('status').filter({ hasText: 'Part of the panel didn’t load.' })).toBeVisible()
})
