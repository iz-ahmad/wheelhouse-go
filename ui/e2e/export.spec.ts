import { readFile } from 'node:fs/promises'
import { createServer, request } from 'node:http'
import type { AddressInfo } from 'node:net'
import { inflateRawSync } from 'node:zlib'
import type { Download, Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const exports = /\/export(\?|$)/
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const exportButton = (page: Page) => page.getByRole('main').getByRole('button', { name: 'Export', exact: true }).first()
const choice = (page: Page, name: string) => page.getByRole('menuitem', { name, exact: true })
const bar = (page: Page) => page.getByRole('region', { name: 'Selection' })
const notice = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text })
const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')

async function open(page: Page, path: string, server = process.env.E2E_OPEN_URL) {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
  await expect(rows(page).first()).toBeVisible()
}

async function download(page: Page, from: () => Promise<void>): Promise<{ name: string; file: Buffer }> {
  const arrived: Promise<Download> = page.waitForEvent('download')
  await from()
  const got = await arrived

  return { name: got.suggestedFilename(), file: await readFile(await got.path()) }
}

const lines = (file: Buffer) => file.toString('utf8').trimEnd().split('\r\n')
// The first value of a line, which a comma in it puts in quotes.
const first = (line: string) => {
  const [, quoted, plain] = /^(?:"((?:[^"]|"")*)"|([^,]*))/.exec(line) ?? []

  return quoted?.replaceAll('""', '"') ?? (plain as string)
}

async function listed(page: Page, query: string): Promise<{ total: number; names: string[] }> {
  const response = await page.request.get(`${process.env.E2E_OPEN_URL}/admin/api/v1/resources/products/records?per_page=100&${query}`)
  expect(response.status()).toBe(200)
  const body = (await response.json()) as { total: number; data: { cells: { name: { value: string } } }[] }

  return { total: body.total, names: body.data.map((record) => record.cells.name.value) }
}

/** The files of a zip, which an Excel file is. */
function unzipped(file: Buffer): Record<string, string> {
  const out: Record<string, string> = {}
  const end = file.lastIndexOf(Buffer.from('PK\x05\x06'))
  let at = file.readUInt32LE(end + 16)
  for (let entry = 0; entry < file.readUInt16LE(end + 10); entry++) {
    const [method, size, name, extra, comment, local] = [
      file.readUInt16LE(at + 10),
      file.readUInt32LE(at + 20),
      file.readUInt16LE(at + 28),
      file.readUInt16LE(at + 30),
      file.readUInt16LE(at + 32),
      file.readUInt32LE(at + 42),
    ]
    const start = local + 30 + file.readUInt16LE(local + 26) + file.readUInt16LE(local + 28)
    const held = file.subarray(start, start + size)
    out[file.toString('utf8', at + 46, at + 46 + name)] = (method === 8 ? inflateRawSync(held) : held).toString('utf8')
    at += 46 + name + extra + comment
  }

  return out
}

test('an export holds the list as it is filtered, sorted and showing', async ({ page, ownServer }) => {
  await open(page, '/products?search=li&sort=-price', ownServer)
  await button(page, 'Columns').click()
  await page.getByRole('dialog', { name: 'Columns' }).getByRole('checkbox', { name: 'Category', exact: true }).uncheck()
  await page.keyboard.press('Escape')
  const response = await page.request.get(`${ownServer}/admin/api/v1/resources/products/records?per_page=100&search=li&sort=-price`)
  const list = (await response.json()) as { total: number; data: { cells: { name: { value: string } } }[] }

  await exportButton(page).click()
  await expect(page.getByRole('menu')).toContainText(`${list.total} products, in the columns showing`)
  await shot(page, 'export', 'menu')
  await expectAccessible(page)
  const got = await download(page, () => choice(page, 'CSV').click())

  expect(got.name).toMatch(/^products-\d{4}-\d{2}-\d{2}\.csv$/)
  expect(lines(got.file)[0]).toBe('Name,Status,Price,Price currency,Stock,Created (UTC)')
  expect(lines(got.file).slice(1).map(first)).toEqual(list.data.map((record) => record.cells.name.value))
  await expect(notice(page, `Exported ${list.total} products.`)).toBeVisible()
  await expect(exportButton(page)).toBeFocused()
})

test('Excel holds the same rows on one sheet', async ({ page }) => {
  await open(page, '/products?search=li&sort=name')
  const list = await listed(page, 'search=li&sort=name')

  await exportButton(page).click()
  const got = await download(page, () => choice(page, 'Excel').click())

  expect(got.name).toMatch(/\.xlsx$/)
  const parts = unzipped(got.file)
  expect(Object.keys(parts).filter((name) => name.startsWith('xl/worksheets/'))).toEqual(['xl/worksheets/sheet1.xml'])
  const sheet = parts['xl/worksheets/sheet1.xml'] as string
  expect(sheet.match(/<row>/g)).toHaveLength(list.total + 1)
  for (const name of list.names) {
    expect(sheet).toContain(`>${name}</t>`)
  }
})

test('a selection exports what was picked', async ({ page }) => {
  await open(page, '/products?sort=name')
  const names = (await listed(page, 'sort=name')).names

  for (const name of [names[2], names[0]] as string[]) {
    await page.getByRole('checkbox', { name: `Select ${name}`, exact: true }).check()
  }
  await bar(page).getByRole('button', { name: 'Export', exact: true }).click()
  await expect(page.getByRole('menu')).toContainText('2 products, in the columns showing')
  await shot(page, 'export', 'selection')
  const got = await download(page, () => choice(page, 'CSV').click())

  expect(lines(got.file).slice(1).map(first)).toEqual([names[0], names[2]])
  await expect(notice(page, 'Exported 2 products.')).toBeVisible()
  await expect(bar(page)).toContainText('2 selected')
})

test('more than 100 picked records are not offered for export', async ({ page }) => {
  await open(page, '/products?per_page=100')
  const pageBox = page.getByRole('checkbox', { name: 'Select all on this page' })

  await pageBox.check()
  await button(page, 'Next').click()
  await expect(page).toHaveURL(/page=2/)
  await pageBox.check()
  await bar(page).getByRole('button', { name: 'Export', exact: true }).click()

  await expect(page.getByRole('menu')).toContainText('Pick at most 100 records to export them.')
  await expect(choice(page, 'Excel')).toHaveAttribute('aria-disabled', 'true')
  await expect(choice(page, 'CSV')).toHaveAttribute('aria-disabled', 'true')
  await shot(page, 'export', 'too-many')
})

test('an export is run by keyboard alone', async ({ page }) => {
  await open(page, '/products')

  await exportButton(page).focus()
  await page.keyboard.press('Enter')
  await expect(choice(page, 'Excel')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(choice(page, 'CSV')).toBeFocused()
  const got = await download(page, () => page.keyboard.press('Enter'))

  expect(got.name).toMatch(/\.csv$/)
  await expect(exportButton(page)).toBeFocused()
})

test('the button says an export is running, and keeps the focus', async ({ page }) => {
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await open(page, '/products')
  await page.route(exports, async (route) => {
    await gate
    await route.continue()
  })

  await exportButton(page).click()
  await choice(page, 'CSV').click()
  const running = button(page, 'Exporting…')
  await expect(running).toHaveAttribute('aria-disabled', 'true')
  await expect(running).toBeFocused()
  await download(page, async () => release())

  await expect(exportButton(page)).toHaveAttribute('aria-disabled', 'false')
  await expect(exportButton(page)).toBeFocused()
})

// The sample app, except that an export's connection drops half way through.
async function cuttingExports(): Promise<{ url: string; stop: () => void }> {
  const proxy = createServer((asked, answer) => {
    if (exports.test(asked.url ?? '')) {
      answer.writeHead(200, {
        'Content-Type': 'text/csv',
        'Content-Disposition': 'attachment; filename="products.csv"',
        'Content-Length': '1000',
      })
      answer.write('Name\r\nhalf', () => answer.socket?.destroy())

      return
    }
    const onward = request(`${process.env.E2E_OPEN_URL}${asked.url}`, { method: asked.method, headers: asked.headers }, (got) => {
      answer.writeHead(got.statusCode ?? 502, got.headers)
      got.pipe(answer)
    })
    asked.pipe(onward)
  })
  await new Promise<void>((resolve) => proxy.listen(0, '127.0.0.1', resolve))

  return {
    url: `http://127.0.0.1:${(proxy.address() as AddressInfo).port}`,
    stop: () => {
      proxy.closeAllConnections()
      proxy.close()
    },
  }
}

test('an export cut short is reported and saves nothing', async ({ page, problems }) => {
  problems.allowConsole(/ERR_|Failed to load|NetworkError|network connection was lost|cancelled/i)
  const cutting = await cuttingExports()
  let saved = 0
  page.on('download', () => saved++)
  await open(page, '/products', cutting.url)

  await exportButton(page).click()
  await choice(page, 'CSV').click()

  await expect(notice(page, 'The export was cut short. Try again.')).toBeVisible()
  await shot(page, 'export', 'cut')
  await expect(exportButton(page)).toHaveAttribute('aria-disabled', 'false')
  expect(saved).toBe(0)
  // A script still being fetched ahead would be logged as refused.
  await page.close()
  cutting.stop()
})

test('without the ability there is no button', async ({ page }) => {
  await open(page, '/users')

  await expect(button(page, 'Columns')).toBeVisible()
  await expect(button(page, 'Export')).toHaveCount(0)
})
