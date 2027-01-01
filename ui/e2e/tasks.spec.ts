import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import type { components } from '../src/api/schema'
import { expect, expectAccessible, shot, signIn, test as base } from './fixtures'
import { environment, freePort, migrate, serve } from './server'

type Run = components['schemas']['ApiRun']

// A server with 12,000 drafts, each named "Sample print", and its worker.
const test = base.extend<{ big: { url: string; work: () => void } }>({
  big: async ({ page }, use) => {
    const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-runs-'))
    const port = await freePort()
    const env = environment(join(directory, 'database.sqlite'), port, { BASIC_SAMPLE_PRINTS: '12000' })
    const binary = process.env.E2E_BINARY as string
    migrate(binary, env)
    const server = await serve(binary, port, env, directory)
    const work = () => void execFileSync(binary, ['queue:work', '--stop-when-empty'], { env, cwd: directory, stdio: 'pipe' })

    await use({ url: server.url, work })

    await page.close()
    await server.stop()
    rmSync(directory, { recursive: true, force: true })
  },
})

const main = (page: Page) => page.getByRole('main')
const heading = (page: Page) => page.getByRole('heading', { level: 1, name: 'Background tasks' })
const notice = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text })
const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')
const bar = (page: Page) => page.getByRole('region', { name: 'Selection' })
const dialog = (page: Page) => page.getByRole('alertdialog')
const title = (page: Page, text: string) => dialog(page).getByRole('heading', { name: text, exact: true })
const confirm = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true })

async function open(page: Page, server: string, path: string) {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
}

/** Ticks the page, takes all 12,000 that match and asks to publish them. */
async function askToPublish(page: Page, server: string) {
  await open(page, server, '/products?search=Sample+print&tab=drafts')
  await expect(rows(page).first()).toBeVisible()
  await page.getByRole('checkbox', { name: 'Select all on this page' }).check()
  await bar(page).getByRole('button', { name: 'Select all 12,000', exact: true }).click()
  await bar(page).getByRole('button', { name: 'Actions', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Publish', exact: true }).click()
  await expect(title(page, 'Publish: 12,000 products')).toBeVisible()
}

async function drafts(page: Page, server: string): Promise<number> {
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records?tab=drafts&search=Sample+print`)

  return ((await response.json()) as { total: number }).total
}

const aRun = (over: Partial<Run>): Run => ({
  id: 1,
  resource: 'products',
  label: 'Products',
  action: 'publish',
  action_label: 'Publish',
  state: 'waiting',
  problem: '',
  total: 48_000,
  handled: 0,
  done: 0,
  not_applicable: 0,
  gone: 0,
  refused: 0,
  failed: 0,
  refusals: [],
  createdAt: '2030-01-02T09:30:00Z',
  slow: false,
  ...over,
})

/** Answers the list of runs with these, as stopping and removing would change it. */
async function holding(page: Page, ...held: Run[]) {
  let list = held
  await page.route('**/api/v1/runs', (route) => route.fulfill({ json: { runs: list } }))
  await page.route('**/api/v1/runs/**', (route) => {
    const [id, last] = new URL(route.request().url()).pathname.split('/runs/')[1]?.split('/') ?? []
    list =
      last === 'stop'
        ? list.map((one) => (one.id === Number(id) ? { ...one, state: 'stopped' } : one))
        : list.filter((one) => one.id !== Number(id))

    return route.fulfill({ status: 204 })
  })
}

test('all that match, over 10,000, run in the background and are reported', async ({ page, big }) => {
  // The worker writes 12,000 records to a file, one transaction each.
  test.setTimeout(300_000)
  await askToPublish(page, big.url)
  await expect(dialog(page)).toContainText('This runs in the background. You can leave the page.')
  await expectAccessible(page)
  await shot(page, 'tasks', 'question')

  await confirm(page, 'Publish').click()

  const started = notice(page, 'Publish: started in the background.')
  await expect(started).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await expect(bar(page)).toHaveCount(0)
  await shot(page, 'tasks', 'started')
  await started.getByRole('link', { name: 'Background tasks' }).click()
  await expect(heading(page)).toBeFocused()
  await expect(main(page)).toContainText('Publish: Products')
  await expect(main(page)).toContainText('Waiting to start')
  await expect(main(page)).toContainText('0 of 12,000')
  await shot(page, 'tasks', 'waiting')

  big.work()

  await expect(main(page)).toContainText('12,000 done.', { timeout: 15_000 })
  await expect(notice(page, 'Publish: Products: Done')).toBeAttached()
  await expectAccessible(page)
  await shot(page, 'tasks', 'done')
  expect(await drafts(page, big.url)).toBe(0)
  await page.getByRole('button', { name: /^Remove Publish/ }).click()
  await expect(main(page)).toContainText('Nothing here yet')
  await expect(heading(page)).toBeFocused()
})

test('the page can be left and the end is still said', async ({ page, big, isMobile }) => {
  await askToPublish(page, big.url)
  await confirm(page, 'Publish').click()
  const started = notice(page, 'Publish: started in the background.')
  await expect(started).toBeVisible()
  // Moving in the panel, which keeps what it is watching.
  if (isMobile) {
    await started.getByRole('button', { name: 'Close' }).click()
    await page.getByRole('button', { name: 'Open menu' }).click()
  }
  await page.getByRole('link', { name: 'Categories' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeVisible()

  // As the worker would leave it.
  await page.route('**/api/v1/runs', async (route) => {
    const response = await route.fetch()
    const { runs } = (await response.json()) as { runs: Run[] }
    await route.fulfill({ response, json: { runs: runs.map((one) => ({ ...one, state: 'done', handled: one.total, done: one.total })) } })
  })

  // It asks every five seconds.
  const ended = notice(page, 'Publish: 12,000 done.')
  await expect(ended).toBeVisible({ timeout: 15_000 })
  await expect(ended.getByRole('link', { name: 'Background tasks' })).toBeVisible()
  await shot(page, 'tasks', 'told')
})

// Nothing could call back the request that starts a run.
test('a run that is being started offers no Stop', async ({ page, big }) => {
  let answer = () => {}
  const held = new Promise<void>((resolve) => (answer = resolve))
  await page.route('**/actions/publish/queue', async (route) => {
    await held
    await route.continue()
  })
  await askToPublish(page, big.url)

  await confirm(page, 'Publish').click()

  await expect(confirm(page, 'Publish')).toHaveAttribute('aria-disabled', 'true')
  await expect(confirm(page, 'Cancel')).toHaveAttribute('aria-disabled', 'true')
  await expect(confirm(page, 'Stop')).toHaveCount(0)
  await expect(dialog(page).getByRole('progressbar')).toHaveCount(0)
  answer()
  await expect(notice(page, 'Publish: started in the background.')).toBeVisible()
})

test('a changed number asks again', async ({ page, big, problems }) => {
  problems.allowConsole(/status of 409/)
  await askToPublish(page, big.url)
  // Someone else publishes one first.
  const other = await page.request.post(`${big.url}/admin/api/v1/resources/products/records/1001/actions/publish`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: {},
  })
  expect(other.status()).toBe(200)

  await confirm(page, 'Publish').click()

  await expect(title(page, 'Publish: 11,999 products')).toBeVisible()
  await expect(dialog(page).getByRole('alert')).toHaveText('Matching now: 11,999. Check and confirm again.')
  await confirm(page, 'Publish').click()
  await expect(notice(page, 'Publish: started in the background.')).toBeVisible()
})

test('an action that stays off the queue says why', async ({ page, big }) => {
  await page.route(`${big.url}/admin/api/v1/resources/products`, async (route) => {
    const response = await route.fetch()
    const json = (await response.json()) as components['schemas']['ApiResource']
    await route.fulfill({
      response,
      json: { ...json, actions: json.actions.map((one) => (one.name === 'publish' ? { ...one, queue: false } : one)) },
    })
  })
  await open(page, big.url, '/products?search=Sample+print')
  await expect(rows(page).first()).toBeVisible()
  await page.getByRole('checkbox', { name: 'Select all on this page' }).check()
  await bar(page).getByRole('button', { name: 'Select all 12,000', exact: true }).click()

  await bar(page).getByRole('button', { name: 'Actions', exact: true }).click()

  const kept = page.getByRole('menuitem', { name: /^Publish/ })
  await expect(kept).toContainText('Runs on at most 10,000 records.')
  await expect(kept).toHaveAttribute('aria-disabled', 'true')
  await expect(page.getByRole('menuitem', { name: 'Move to category' })).not.toHaveAttribute('aria-disabled')
  await expectAccessible(page)
  await shot(page, 'tasks', 'kept-in-page')
})

test('stopping a run asks first, and keeps what was done', async ({ page, ownServer }) => {
  await holding(page, aRun({ state: 'running', handled: 100, done: 100 }))
  await open(page, ownServer, '/tasks')
  await expect(page.getByRole('progressbar', { name: /^Progress of Publish/ })).toHaveAttribute('value', '100')
  await expect(main(page)).toContainText('100 of 48,000')
  await shot(page, 'tasks', 'running')

  await page.getByRole('button', { name: /^Stop Publish/ }).click()

  await expect(title(page, 'Stop Publish?')).toBeVisible()
  await expect(dialog(page)).toContainText('What was done stays done.')
  await expect(confirm(page, 'Cancel')).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'tasks', 'stop')
  await confirm(page, 'Stop').click()
  await expect(main(page)).toContainText('100 done. Stopped. The rest weren’t changed.')
  await expect(heading(page)).toBeFocused()
  await expect(notice(page, 'Publish: Products: Stopped')).toBeAttached()

  await page.getByRole('button', { name: /^Remove Publish/ }).click()
  await expect(main(page)).toContainText('Nothing here yet')
})

test('a run that doesn’t move says so', async ({ page, ownServer }) => {
  await holding(page, aRun({ slow: true }), aRun({ id: 2, state: 'running', slow: true }))
  await open(page, ownServer, '/tasks')

  await expect(main(page)).toContainText('It hasn’t started yet. The background worker may not be running.')
  await expect(main(page)).toContainText('It hasn’t moved for a while. The background worker may have stopped.')
  await expectAccessible(page)
  await shot(page, 'tasks', 'slow')
})

const refused = aRun({
  state: 'done',
  total: 12_000,
  handled: 12_000,
  done: 11_610,
  refused: 390,
  refusals: Array.from({ length: 60 }, (_, i) => ({ key: String(i + 1), title: `Sample print ${i + 1}`, message: 'It is kept.' })),
})

test('refused records are listed with their reasons', async ({ page, ownServer }) => {
  await holding(page, refused)
  await open(page, ownServer, '/tasks')
  await expect(main(page)).toContainText('11,610 done. 390 refused.')
  const reason = page.getByText('Sample print 1: It is kept.')
  await expect(reason).toBeHidden()

  await page.getByText('Show what was refused').click()

  await expect(reason).toBeVisible()
  await expect(main(page).getByRole('group').getByRole('listitem').filter({ hasText: 'It is kept.' })).toHaveCount(50)
  await expect(main(page)).toContainText('and 340 more')
  await expectAccessible(page)
  await shot(page, 'tasks', 'refused')
})

test('the page fits a narrow screen in both themes', async ({ page, ownServer }) => {
  await holding(
    page,
    { ...refused, label: 'A resource with quite a long name that has to wrap' },
    aRun({ id: 2, state: 'running', handled: 12_400 }),
    aRun({ id: 3, state: 'failed', problem: 'It couldn’t go on. What was done stays done.' }),
  )
  await page.setViewportSize({ width: 360, height: 780 })
  await open(page, ownServer, '/tasks')
  await expect(main(page)).toContainText('12,400 of 48,000')
  await page.getByText('Show what was refused').click()

  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    await expectAccessible(page)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
    await shot(page, 'tasks', `narrow-${colorScheme}`)
  }
})
