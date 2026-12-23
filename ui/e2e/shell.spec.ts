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
