import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { Page, Request } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test as base } from './fixtures'
import { environment, freePort, migrate, serve } from './server'

// A server with 1,200 more drafts, each named "Sample print".
const test = base.extend<{ bigServer: string }>({
  bigServer: async ({ page }, use) => {
    const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-big-'))
    const port = await freePort()
    const env = environment(join(directory, 'database.sqlite'), port, { BASIC_SAMPLE_PRINTS: '1200' })
    migrate(process.env.E2E_BINARY as string, env)
    const server = await serve(process.env.E2E_BINARY as string, port, env, directory)

    await use(server.url)

    await page.close()
    await server.stop()
    rmSync(directory, { recursive: true, force: true })
  },
})

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const box = (page: Page, record: string) => page.getByRole('checkbox', { name: `Select ${record}`, exact: true })
const pageBox = (page: Page) => page.getByRole('checkbox', { name: 'Select all on this page' })
const bar = (page: Page) => page.getByRole('region', { name: 'Selection' })
const inBar = (page: Page, name: string) => bar(page).getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.getByRole('alertdialog')
const inDialog = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true })
const title = (page: Page, text: string) => dialog(page).getByRole('heading', { name: text, exact: true })
const notice = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text })
const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')

async function open(page: Page, server: string, path = '/products', who: 'admin' | 'support' = 'admin') {
  await signIn(page, who, server)
  await page.goto(`${server}/admin${path}`)
  await expect(rows(page).first()).toBeVisible()
}

async function act(page: Page, action: string) {
  await inBar(page, 'Actions').click()
  await page.getByRole('menuitem', { name: action, exact: true }).click()
}

async function selectAll(page: Page, matches: string) {
  await pageBox(page).check()
  await inBar(page, `Select all ${matches}`).click()
  await expect(bar(page)).toContainText(`${matches} selected`)
}

async function total(page: Page, server: string, query: string): Promise<number> {
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records?${query}`)
  expect(response.status()).toBe(200)

  return ((await response.json()) as { total: number }).total
}

function requests(page: Page): Request[] {
  const made: Request[] = []
  page.on('request', (request) => request.url().endsWith('/selection') && made.push(request))

  return made
}

// Holds every run's part back until the returned function is called.
async function hold(page: Page, from = 1) {
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let part = 0
  await page.route('**/selection', async (route) => {
    if (++part >= from) await gate
    await route.continue().catch(() => {})
  })

  return () => release()
}

test('archiving a selection across two pages', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await box(page, 'Cast iron skillet').check()
  await expect(bar(page)).toContainText('1 selected')
  await expect(page).toHaveURL(/\/products$/)
  await button(page, 'Next').click()
  await box(page, 'Linen duvet cover').check()
  await expect(bar(page)).toContainText('2 selected')
  await expect(rows(page).filter({ has: box(page, 'Linen duvet cover') })).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'bulk', 'selected')

  await act(page, 'Archive')
  await expect(title(page, 'Archive: 2 products')).toBeVisible()
  await expect(dialog(page)).toContainText('Archived products are no longer for sale.')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await shot(page, 'bulk', 'question')
  await inDialog(page, 'Archive').click()

  await expect(notice(page, 'Archive: 2 done.')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await expect(bar(page)).toHaveCount(0)
  for (const key of [1, 26]) {
    const response = await page.request.get(`${ownServer}/admin/api/v1/resources/products/records/${key}`)
    expect(((await response.json()) as { values: { status: { value: string } } }).values.status.value).toBe('archived')
  }
})

test('rows are picked one by one, by range and by page, apart from being opened', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await box(page, 'Cast iron skillet').click()
  await box(page, 'Jute rug').click({ modifiers: ['Shift'] })
  await expect(bar(page)).toContainText('4 selected')
  await expect(page).toHaveURL(/\/products$/)
  await expect(pageBox(page)).not.toBeChecked()
  expect(await pageBox(page).evaluate((input: HTMLInputElement) => input.indeterminate)).toBe(true)

  await pageBox(page).click()
  await expect(bar(page)).toContainText('25 selected')
  await expect(pageBox(page)).toBeChecked()

  await inBar(page, 'Clear').click()
  await expect(bar(page)).toHaveCount(0)
  await expect(pageBox(page)).not.toBeChecked()
})

test('changing the search, filter or tab clears the selection', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await box(page, 'Cast iron skillet').check()

  await page.getByRole('searchbox', { name: 'Search' }).fill('Jute')

  await expect(rows(page)).toHaveCount(1)
  await expect(bar(page)).toHaveCount(0)
  await page.getByRole('searchbox', { name: 'Search' }).fill('')
  await expect(rows(page)).toHaveCount(25)
  await expect(box(page, 'Cast iron skillet')).not.toBeChecked()

  await box(page, 'Cast iron skillet').check()
  await page.getByRole('link', { name: /^Drafts/ }).click()
  await expect(bar(page)).toHaveCount(0)
})

test('publishing from Drafts reaches every draft', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products?tab=drafts&per_page=10')

  await selectAll(page, '12')
  await act(page, 'Publish')
  await expect(title(page, 'Publish: 12 products')).toBeVisible()
  await inDialog(page, 'Publish').click()

  await expect(notice(page, 'Publish: 12 done.')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await expect(bar(page)).toHaveCount(0)
  expect(await total(page, ownServer, 'tab=drafts')).toBe(0)
})

test('select all that match works on the whole set', async ({ page, bigServer }) => {
  test.slow()
  await open(page, bigServer, '/products?search=Sample+print')
  const made = requests(page)

  await selectAll(page, '1,200')
  // The limit on picking by hand has nothing to do with all that match.
  await expect(bar(page)).not.toContainText('by hand')
  await act(page, 'Publish')
  await expect(title(page, 'Publish: 1,200 products')).toBeVisible()
  await inDialog(page, 'Publish').click()

  await expect(notice(page, 'Publish: 1,200 done.')).toBeVisible({ timeout: 60_000 })
  expect(made.length).toBeGreaterThanOrEqual(12)
  expect(await total(page, bigServer, 'search=Sample+print&tab=drafts')).toBe(0)
  expect(await total(page, bigServer, 'search=Sample+print&tab=live')).toBe(1200)
  // What didn't match is as it was.
  expect(await total(page, bigServer, 'tab=drafts')).toBe(12)
})

test('the number changed, so it asks again', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 409/)
  await open(page, ownServer, '/products?tab=drafts&per_page=10')
  await selectAll(page, '12')
  await act(page, 'Publish')
  await expect(title(page, 'Publish: 12 products')).toBeVisible()
  // Someone else publishes one first. Product 4 is a draft.
  const other = await page.request.post(`${ownServer}/admin/api/v1/resources/products/records/4/actions/publish`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: {},
  })
  expect(other.status()).toBe(200)

  await inDialog(page, 'Publish').click()

  await expect(title(page, 'Publish: 11 products')).toBeVisible()
  await expect(dialog(page).getByRole('alert')).toHaveText('Matching now: 11. Check and confirm again.')
  expect(await total(page, ownServer, 'tab=drafts')).toBe(11)
  await inDialog(page, 'Publish').click()
  await expect(notice(page, 'Publish: 11 done.')).toBeVisible()
})

test('a refused record is named and stays selected', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  const made = await page.request.post(`${ownServer}/admin/api/v1/resources/categories/records`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { name: 'Empty shelf', slug: 'empty-shelf' },
  })
  expect(made.status()).toBe(201)
  await page.goto(`${ownServer}/admin/categories`)

  await box(page, 'Kitchen').check()
  await box(page, 'Empty shelf').check()
  await inBar(page, 'Delete').click()
  await expect(title(page, 'Delete: 2 categories')).toBeVisible()
  await expect(dialog(page)).toContainText('This can’t be undone.')
  // There, empty, before there is anything to say, so that it is read out when filled.
  const said = dialog(page).getByRole('status')
  await expect(said).toHaveText('')
  await inDialog(page, 'Delete').click()

  await expect(dialog(page)).toContainText('1 done.')
  await expect(dialog(page)).toContainText('1 refused')
  // The server's own words.
  await expect(said).toContainText('1 refused')
  await expect(dialog(page)).toContainText('Kitchen: Other records use this one, so it can\'t be deleted.')
  await expectAccessible(page)
  await shot(page, 'bulk', 'report')
  await inDialog(page, 'Close').click()

  await expect(dialog(page)).toHaveCount(0)
  await expect(bar(page)).toContainText('1 selected')
  await expect(box(page, 'Kitchen')).toBeChecked()
  await expect(box(page, 'Empty shelf')).toHaveCount(0)
})

test('support can’t delete', async ({ page, ownServer }) => {
  await open(page, ownServer, '/customers', 'support')
  await box(page, 'Amélie Laurent').check()

  await inBar(page, 'Delete').click()
  await inDialog(page, 'Delete').click()

  await expect(dialog(page)).toContainText('1 refused')
  await expect(dialog(page)).toContainText('Amélie Laurent: This action is unauthorized.')
  await inDialog(page, 'Close').click()
  await expect(box(page, 'Amélie Laurent')).toBeChecked()
})

test('Stop ends it between parts', async ({ page, bigServer }) => {
  await open(page, bigServer, '/products?search=Sample+print')
  await selectAll(page, '1,200')
  const release = await hold(page)
  const made = requests(page)
  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()

  await expect(dialog(page)).toContainText('0 of 1,200')
  await shot(page, 'bulk', 'running')
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeVisible()
  await inDialog(page, 'Stop').click()
  release()

  await expect(dialog(page)).toContainText('100 done.')
  await expect(dialog(page)).toContainText('Stopped. The rest weren’t changed.')
  expect(made).toHaveLength(1)
  expect(await total(page, bigServer, 'search=Sample+print&tab=drafts')).toBe(1100)
  await inDialog(page, 'Close').click()
  await expect(dialog(page)).toHaveCount(0)
})

test('a run over many records waits out the limit', async ({ page, bigServer, problems }) => {
  test.slow()
  problems.allowConsole(/status of 429/)
  await open(page, bigServer, '/products?search=Sample+print')
  await selectAll(page, '1,200')
  let part = 0
  await page.route('**/selection', async (route) => {
    if (++part !== 2) return route.continue()
    await route.fulfill({ status: 429, headers: { 'Retry-After': '3' }, json: { message: 'Too Many Attempts.' } })
  })
  const made = requests(page)

  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()

  await expect(dialog(page)).toContainText('Waiting a moment, then going on.')
  await expect(inDialog(page, 'Stop')).toBeEnabled()
  await shot(page, 'bulk', 'waiting')
  await expectAccessible(page)
  await expect(notice(page, 'Publish: 1,200 done.')).toBeVisible({ timeout: 60_000 })
  // The refused part was sent again, as it was.
  expect(made[2]?.postData()).toBe(made[1]?.postData())
  expect(await total(page, bigServer, 'search=Sample+print&tab=drafts')).toBe(0)
})

test('Stop keeps its name once pressed, and Close doesn’t take its press', async ({ page, bigServer }) => {
  await open(page, bigServer, '/products?search=Sample+print')
  await selectAll(page, '1,200')
  const release = await hold(page)
  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()

  await inDialog(page, 'Stop').click()

  await expect(inDialog(page, 'Stop')).toHaveAttribute('aria-disabled', 'true')
  await expect(inDialog(page, 'Cancel')).toHaveCount(0)
  await shot(page, 'bulk', 'stopping')
  release()
  // Where Stop was, for a moment a press does nothing.
  await inDialog(page, 'Close').click({ force: true })
  await expect(dialog(page)).toContainText('Stopped. The rest weren’t changed.')
  await expect(inDialog(page, 'Close')).not.toHaveAttribute('aria-disabled')
  await shot(page, 'bulk', 'stopped')
  await inDialog(page, 'Close').click()
  await expect(dialog(page)).toHaveCount(0)
})

test('leaving while it runs asks first, and stops after the part in hand', async ({ page, bigServer }) => {
  await signIn(page, 'admin', bigServer)
  await page.goto(`${bigServer}/admin/categories`)
  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeVisible()
  // Within the panel, so that Back is its own to ask about. A phone has no sidebar.
  await page.keyboard.press('Control+k')
  await page.getByRole('dialog').getByRole('option', { name: 'Products', exact: true }).click()
  await page.getByRole('searchbox', { name: 'Search' }).fill('Sample print')
  await expect(rows(page).first()).toContainText('Sample print')
  await selectAll(page, '1,200')
  const release = await hold(page)
  const made = requests(page)
  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()
  await expect(dialog(page)).toContainText('0 of 1,200')

  await page.evaluate(() => window.history.back())
  await expect(title(page, 'Leave while it runs?')).toBeVisible()
  await button(page, 'Leave').click()

  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeVisible()
  release()
  await expect(dialog(page)).toHaveCount(0)
  await expect(notice(page, 'Publish: 100 done. Stopped. The rest weren’t changed.')).toBeVisible()
  await expect.poll(() => total(page, bigServer, 'search=Sample+print&tab=drafts')).toBe(1100)
  expect(made).toHaveLength(1)
})

test('Back while the question is up closes it, and runs nothing', async ({ page, ownServer }) => {
  // Ten to a page, so that there is more to all of them than what is ticked.
  await open(page, ownServer, '/products?per_page=10')
  await page.getByRole('link', { name: /^Drafts/ }).click()
  await expect(page).toHaveURL(/tab=drafts/)
  await expect(rows(page)).toContainText(['Jute rug'])
  await selectAll(page, '12')
  const made = requests(page)
  await inBar(page, 'Delete').click()
  await expect(title(page, 'Move to trash: 12 products')).toBeVisible()

  await page.goBack()

  await expect(page).not.toHaveURL(/tab=drafts/)
  await expect(dialog(page)).toHaveCount(0)
  await expect(bar(page)).toHaveCount(0)
  expect(made).toHaveLength(0)
})

test('leaving a tab by Back stops the run made there', async ({ page, bigServer }) => {
  await open(page, bigServer, '/products?search=Sample+print')
  await page.getByRole('link', { name: /^Drafts/ }).click()
  await expect(page).toHaveURL(/tab=drafts/)
  await selectAll(page, '1,200')
  const release = await hold(page, 2)
  const made = requests(page)
  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()
  await expect(dialog(page)).toContainText('100 of 1,200')

  await page.evaluate(() => window.history.back())
  await expect(title(page, 'Leave while it runs?')).toBeVisible()
  await button(page, 'Leave').click()

  await expect(page).not.toHaveURL(/tab=drafts/)
  await expect(dialog(page)).toHaveCount(0)
  release()
  await expect(notice(page, 'Publish: 200 done. Stopped. The rest weren’t changed.')).toBeVisible()
  expect(made).toHaveLength(2)
  expect(await total(page, bigServer, 'search=Sample+print&tab=drafts')).toBe(1000)
})

test('rows left from another list can’t be picked', async ({ page, ownServer }) => {
  await open(page, ownServer)
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/records?*tab=drafts*', async (route) => {
    await gate
    await route.continue()
  })

  await page.getByRole('link', { name: /^Drafts/ }).click()

  await expect(pageBox(page)).toBeDisabled()
  await expect(box(page, 'Cast iron skillet')).toBeDisabled()
  release()
  await expect(rows(page)).toHaveCount(12)
  await expect(pageBox(page)).toBeEnabled()
})

test('a session that ends during a run is said, and nothing is lost', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of (401|403|419)/)
  await open(page, ownServer)
  await box(page, 'Jute rug').check()
  await act(page, 'Archive')
  await expect(title(page, 'Archive: 1 product')).toBeVisible()
  await page.context().clearCookies()

  await inDialog(page, 'Archive').click()

  const ended = page.getByRole('dialog', { name: 'Your session ended' })
  await expect(ended).toBeVisible()
  await signIn(page, 'admin', ownServer)
  await ended.getByRole('button', { name: 'Continue' }).click()
  await inDialog(page, 'Archive').click()
  await expect(notice(page, 'Archive: 1 done.')).toBeVisible()
})

test('what a lost run never sent stays selected', async ({ page, bigServer, problems }) => {
  problems.allowConsole(/\/selection/)
  await open(page, bigServer, '/products?search=Sample+print&per_page=100')
  for (const picked of [100, 200, 300]) {
    if (picked > 100) await button(page, 'Next').click()
    await expect(rows(page).first()).toContainText(`Sample print ${String(picked - 99).padStart(4, '0')}`)
    await pageBox(page).check()
    await expect(bar(page)).toContainText(`${picked} selected`)
  }
  let part = 0
  await page.route('**/selection', async (route) => {
    if (++part < 2) return route.continue()
    await route.fetch()
    await route.abort()
  })

  // Picked by hand and with no question of its own, it starts at once.
  await act(page, 'Publish')

  await expect(dialog(page)).toContainText('Done: 100. Up to 100 more may be.')
  await expect(dialog(page)).toContainText('Not tried and still selected: 100.')
  await inDialog(page, 'Close').click()
  await expect(bar(page)).toContainText('100 selected')
})

test('a run over before its dialog opens leaves nothing behind', async ({ page, ownServer }) => {
  await page.addInitScript(() => {
    const real = window.requestAnimationFrame.bind(window)
    let held: FrameRequestCallback[] | undefined
    window.requestAnimationFrame = (callback) => (held ? held.push(callback) : real(callback))
    Object.assign(window, {
      holdFrames: () => (held = []),
      releaseFrames: () => {
        const waiting = held ?? []
        held = undefined
        waiting.forEach(real)
      },
    })
  })
  await open(page, ownServer)
  await box(page, 'Jute rug').check()
  await inBar(page, 'Actions').click()
  await expect(page.getByRole('menuitem', { name: 'Publish' })).toBeVisible()
  const answered = page.waitForResponse('**/publish/selection')
  await page.evaluate(() => (window as unknown as { holdFrames: () => void }).holdFrames())
  await page.getByRole('menuitem', { name: 'Publish' }).click()
  await answered
  await page.evaluate(() => (window as unknown as { releaseFrames: () => void }).releaseFrames())
  await expect(notice(page, 'Publish: 1 done.')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)

  await box(page, 'Cast iron skillet').check()
  await inBar(page, 'Delete').click()

  await expect(title(page, 'Move to trash: 1 product')).toBeVisible()
  await expect(inDialog(page, 'Move to trash')).toBeVisible()
})

test('a lost connection never sends a part twice', async ({ page, bigServer, problems }) => {
  problems.allowConsole(/\/selection/)
  await open(page, bigServer, '/products?search=Sample+print')
  await selectAll(page, '1,200')
  let part = 0
  await page.route('**/selection', async (route) => {
    if (++part < 2) return route.continue()
    // The server does it, and the answer is lost on the way.
    await route.fetch()
    await route.abort()
  })
  const made = requests(page)

  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()

  await expect(dialog(page)).toContainText('Done: 100. Up to 100 more may be.')
  await shot(page, 'bulk', 'lost')
  await expectAccessible(page)
  expect(made).toHaveLength(2)
  await inDialog(page, 'Reload the list').click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(bar(page)).toHaveCount(0)
  expect(await total(page, bigServer, 'search=Sample+print&tab=drafts')).toBe(1000)
  expect(made).toHaveLength(2)
})

test('select all isn’t offered when the search service is down', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  await page.route('**/products/records?*', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...((await response.json()) as object), search_fallback: true } })
  })
  await page.goto(`${ownServer}/admin/products?search=a`)
  await expect(rows(page).first()).toBeVisible()

  await pageBox(page).check()

  await expect(bar(page)).toContainText('25 selected')
  await expect(bar(page).getByRole('button', { name: /^Select all/ })).toHaveCount(0)
})

test('the count is announced, and a run’s parts are not', async ({ page, bigServer }) => {
  await open(page, bigServer, '/products?search=Sample+print')
  await box(page, 'Sample print 0001').check()
  await expect(notice(page, '1 selected')).toHaveCount(1)
  await selectAll(page, '1,200')
  const release = await hold(page, 2)
  await act(page, 'Publish')
  await inDialog(page, 'Publish').click()

  await expect(dialog(page)).toContainText('100 of 1,200')
  await expect(page.getByRole('status').filter({ hasText: /100 of|100 done/ })).toHaveCount(0)
  await expect(dialog(page).getByRole('progressbar')).toHaveAttribute('value', '100')
  await inDialog(page, 'Stop').click()
  release()
  await expect(notice(page, '200 done.')).toHaveCount(1)
})

test('only the keyboard', async ({ page, ownServer, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit reaches buttons with Tab only when the system setting says so')
  await open(page, ownServer, '/products?search=Jute')
  const tabTo = async (target: ReturnType<Page['getByRole']>) => {
    for (let i = 0; i < 40; i++) {
      if (await target.evaluate((element) => element === document.activeElement)) break
      await page.keyboard.press('Tab')
    }
    await expect(target).toBeFocused()
  }

  await page.getByRole('searchbox', { name: 'Search' }).focus()
  await tabTo(box(page, 'Jute rug'))
  await page.keyboard.press('Space')
  await expect(box(page, 'Jute rug')).toBeChecked()
  await tabTo(inBar(page, 'Delete'))
  await page.keyboard.press('Enter')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(inBar(page, 'Delete')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await tabTo(inDialog(page, 'Move to trash'))
  await page.keyboard.press('Enter')

  await expect(notice(page, 'Move to trash: 1 done.')).toBeVisible()
  // The bar is gone, so the focus goes to the list.
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})
