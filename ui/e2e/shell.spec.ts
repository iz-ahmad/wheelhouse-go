import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const ready = { name: 'wheelhouse-go is ready' }

test('the shell loads its interface once, compressed', async ({ page }) => {
  await signIn(page, 'admin')
  const requested: string[] = []
  const encodings: (string | undefined)[] = []
  page.on('request', (request) => requested.push(new URL(request.url()).pathname))
  page.on('response', (response) => {
    if (new URL(response.url()).pathname.startsWith('/admin/assets/')) {
      encodings.push(response.headers()['content-encoding'])
    }
  })

  await page.goto('/admin')

  await expect(page.getByRole('heading', ready)).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name: 'Wheelhouse sample' })).toBeVisible()
  expect(requested.filter((path) => /^\/admin\/assets\/main-[^/]+\.js$/.test(path))).toHaveLength(1)
  expect(requested.filter((path) => /^\/admin\/assets\/Status-[^/]+\.js$/.test(path))).toHaveLength(1)
  expect(encodings.length).toBeGreaterThanOrEqual(3)
  for (const encoding of encodings) {
    expect(['br', 'gzip']).toContain(encoding)
  }
  await expectAccessible(page)
  await shot(page, 'shell', 'ready')
})

test('a deep link opens the shell, and reloads to it', async ({ page }) => {
  await signIn(page, 'admin')

  await page.goto('/admin/anything/here')
  await expect(page.getByRole('heading', ready)).toBeVisible()
  await page.reload()

  await expect(page.getByRole('heading', ready)).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/anything/here')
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

  await page.keyboard.press('Tab')
  await expect(retry).toBeFocused()
  await page.keyboard.press('Enter')
  // It failed again: the new button has the focus, not the page.
  await expect(retry).toBeFocused()
  await page.keyboard.press('Enter')

  await expect(page.getByRole('heading', ready)).toBeVisible()
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

test('an ended session is said in words', async ({ page, problems }) => {
  problems.allowConsole(/status of 401/)
  await signIn(page, 'admin')
  await page.route('**/api/v1/meta', (route) =>
    route.fulfill({ status: 401, json: { message: 'Unauthenticated.' } }),
  )

  await page.goto('/admin')

  await expect(page.getByRole('alert')).toContainText('Your session has ended. Sign in again, then reload this page.')
  await shot(page, 'shell', 'session_ended')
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
  await page.goto('/admin')
  await expect(page.getByRole('heading', ready)).toBeVisible()
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    expect(await fits()).toBeLessThanOrEqual(0)
  }
})

// What the browsers say when a script doesn't arrive, and React when it
// catches the error (Firefox prints the logged Error as JSHandle@object).
const brokenScript = /JSHandle@object|Failed to load|ERR_FAILED|dynamically imported module|module script|access control|Load failed|TypeError|Cannot read|null is not|can't access property|error/i

test('a script that fails to load leaves a way back, not a blank page', async ({ page, problems }) => {
  problems.allowConsole(brokenScript)
  await signIn(page, 'admin')
  await page.route('**/assets/Status-*.js', (route) => route.abort(), { times: 1 })

  await page.goto('/admin')

  const alert = page.getByRole('alert')
  await expect(alert).toContainText('The panel couldn’t load.')
  await expectAccessible(page)
  await shot(page, 'shell', 'script_failed')
  await page.getByRole('button', { name: 'Reload' }).click()
  await expect(page.getByRole('heading', ready)).toBeVisible()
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

  // What is on screen: Playwright's text search skips <noscript>.
  expect((await page.locator('body').innerText()).trim()).toBe('Turn on JavaScript to use this panel.')
  await context.close()
})

