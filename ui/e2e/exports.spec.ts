import { execFileSync } from 'node:child_process'
import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { readFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { Download, Page } from '@playwright/test'
import type { components } from '../src/api/schema'
import { expect, expectAccessible, shot, signIn, test as base } from './fixtures'
import { environment, freePort, serve } from './server'

type Export = components['schemas']['ApiExport']

// A server that queues an export of more than three records, and the worker that writes it.
const test = base.extend<{ queued: { url: string; work: () => void } }>({
  queued: async ({ page }, use) => {
    const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-queue-'))
    const database = join(directory, 'database.sqlite')
    cpSync(process.env.E2E_TEMPLATE as string, database)
    const port = await freePort()
    const env = environment(database, port, { BASIC_EXPORT_DIRECT: '3' })
    const binary = process.env.E2E_BINARY as string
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
const said = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text })

async function open(page: Page, server: string, path: string) {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
}

/** Asks for the list of products, which is too long to download at once, and answers its length. */
async function queueProducts(page: Page, server: string): Promise<number> {
  await open(page, server, '/products')
  await expect(page.getByRole('table').locator('tbody').getByRole('row').first()).toBeVisible()
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records`)
  const { total } = (await response.json()) as { total: number }
  await main(page).getByRole('button', { name: 'Export', exact: true }).first().click()
  await page.getByRole('menuitem', { name: 'CSV', exact: true }).click()
  await expect(said(page, `Preparing ${total} products. You’ll be told when the file is ready.`)).toBeVisible()

  return total
}

async function download(page: Page, from: () => Promise<void>): Promise<{ name: string; lines: string[] }> {
  const arrived: Promise<Download> = page.waitForEvent('download')
  await from()
  const got = await arrived

  return { name: got.suggestedFilename(), lines: (await readFile(await got.path(), 'utf8')).trimEnd().split('\r\n') }
}

const made = '2030-01-02T09:30:00Z'
const an = (over: Partial<Export>): Export => ({
  id: 1,
  resource: 'products',
  label: 'Products',
  format: 'csv',
  name: 'products-2030-01-02.csv',
  state: 'waiting',
  done: 0,
  total: 0,
  size: 0,
  problem: '',
  slow: false,
  createdAt: made,
  expiresAt: '2030-01-03T09:30:00Z',
  ...over,
})

/** Answers the list of exports with these, until one is removed. */
async function holding(page: Page, ...held: Export[]) {
  let list = held
  await page.route('**/api/v1/exports', (route) => route.fulfill({ json: { exports: list } }))
  await page.route('**/api/v1/exports/*', (route) => {
    const id = Number(route.request().url().split('/').pop())
    list = list.filter((one) => one.id !== id)

    return route.fulfill({ status: 204 })
  })
}

test('a large list is prepared, and downloads', async ({ page, queued }) => {
  const total = await queueProducts(page, queued.url)
  await shot(page, 'exports', 'queued')
  await said(page, 'Preparing').getByRole('link', { name: 'Background tasks' }).click()
  await expect(heading(page)).toBeFocused()
  await expect(main(page)).toContainText('Waiting to start')
  await shot(page, 'exports', 'waiting')

  queued.work()

  const link = page.getByRole('link', { name: /^Download Products/ })
  await expect(link).toBeVisible()
  await expect(main(page)).toContainText('Removed tomorrow at')
  await expect(said(page, 'Products: Ready')).toBeAttached()
  await expectAccessible(page)
  await shot(page, 'exports', 'ready')
  const got = await download(page, async () => {
    await link.focus()
    await page.keyboard.press('Enter')
  })
  expect(got.name).toMatch(/^products-\d{4}-\d{2}-\d{2}\.csv$/)
  expect(got.lines).toHaveLength(total + 1)

  await page.getByRole('button', { name: /^Remove Products/ }).click()
  await expect(main(page)).toContainText('Nothing here yet')
  await expect(heading(page)).toBeFocused()
})

test('it says when it is ready on another page', async ({ page, queued, isMobile }) => {
  await queueProducts(page, queued.url)
  // Moving in the panel, which keeps what it is watching.
  if (isMobile) {
    // The notice lies over the drawer until it leaves.
    await said(page, 'Preparing').getByRole('button', { name: 'Close' }).click()
    await page.getByRole('button', { name: 'Open menu' }).click()
  }
  await page.getByRole('link', { name: 'Categories' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeVisible()

  queued.work()

  const ready = said(page, 'Your export of Products is ready.')
  // It asks every five seconds.
  await expect(ready).toBeVisible({ timeout: 15_000 })
  await expectAccessible(page)
  await shot(page, 'exports', 'told')
  const got = await download(page, () => ready.getByRole('link', { name: 'Download' }).click())
  expect(got.lines.length).toBeGreaterThan(4)
})

test('one that doesn’t start says so', async ({ page, queued }) => {
  await holding(page, an({ slow: true }))
  await open(page, queued.url, '/tasks')
  await expect(main(page)).toContainText('It hasn’t started yet. If this stays, tell whoever runs this site that the queue may not be running.')
  await expectAccessible(page)
  await shot(page, 'exports', 'slow')
})

test('one that runs shows how far it is, and can be stopped', async ({ page, queued }) => {
  await holding(page, an({ state: 'running', done: 12_000, total: 48_210 }))
  await open(page, queued.url, '/tasks')
  await expect(page.getByRole('progressbar', { name: /^Progress of Products/ })).toHaveAttribute('value', '12000')
  await expect(main(page)).toContainText('12,000 of 48,210')
  await expectAccessible(page)
  await shot(page, 'exports', 'running')

  await page.getByRole('button', { name: /^Stop Products/ }).click()

  await expect(main(page)).toContainText('Nothing here yet')
})

test('two formats of one list are told apart by name', async ({ page, queued }) => {
  await holding(page, an({ id: 2, state: 'ready', format: 'xlsx', size: 10 }), an({ state: 'ready', size: 10 }))
  await open(page, queued.url, '/tasks')

  for (const format of ['CSV', 'Excel']) {
    await expect(page.getByRole('link', { name: new RegExp(`^Download Products, ${format}`) })).toHaveCount(1)
    await expect(page.getByRole('button', { name: new RegExp(`^Remove Products, ${format}`) })).toHaveCount(1)
  }
})

test('a failed one says why and can be removed', async ({ page, queued }) => {
  const problem = 'The export couldn’t be made. Try again.'
  await holding(
    page,
    an({ id: 2, state: 'failed', problem }),
    an({ state: 'ready', size: 4_200_000, label: 'A resource with quite a long name that has to wrap' }),
  )
  await open(page, queued.url, '/tasks')
  await expect(main(page)).toContainText(problem)
  await expect(main(page)).toContainText('4.2 MB')
  await expectAccessible(page)
  await shot(page, 'exports', 'failed')
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
  await shot(page, 'exports', 'rtl')

  await page.getByRole('button', { name: /^Remove Products/ }).click()

  await expect(main(page)).not.toContainText(problem)
})

test('the page is in the user menu, and says when there is nothing', async ({ page, queued, problems }) => {
  problems.allowConsole(/500/)
  await open(page, queued.url, '/categories')
  await page.getByRole('button', { name: /Ada Admin/ }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menu')).toBeVisible()
  // The menu may open before it has focus, when its script arrives late.
  const item = page.getByRole('menuitem', { name: 'Background tasks' })
  await expect(async () => {
    await page.keyboard.press('Home')
    await expect(item).toBeFocused({ timeout: 500 })
  }).toPass()
  await shot(page, 'exports', 'menu')
  await page.keyboard.press('Enter')

  await expect(heading(page)).toBeFocused()
  await expect(page.getByRole('menu')).toBeHidden()
  await expect(main(page)).toContainText('Nothing here yet')
  await expectAccessible(page)
  await shot(page, 'exports', 'empty')

  await page.route('**/api/v1/exports', (route) => route.fulfill({ status: 500, json: { message: 'Server Error' } }))
  await page.reload()
  await expect(page.getByRole('alert')).toContainText('Server Error')
  await expect(page.getByRole('button', { name: 'Retry' })).toBeVisible()
})

test('the old address leads to the page', async ({ page, queued }) => {
  await open(page, queued.url, '/exports')

  await expect(page).toHaveURL(/\/admin\/tasks$/)
  await expect(heading(page)).toBeVisible()
})
