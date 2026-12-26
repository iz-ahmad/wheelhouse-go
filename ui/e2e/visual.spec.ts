import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import type { Page } from '@playwright/test'
import { expect, signIn, test as base } from './fixtures'
import { environment, freePort, serve } from './server'

const now = '2027-01-15T12:00:00Z'

// The seed dates follow the clock, so a copy of the database gets fixed ones.
function freeze(database: string) {
  const db = new DatabaseSync(database)
  db.exec(`
    UPDATE products SET
      created_at = datetime('${now}', '-' || (id * 19) || ' hours'),
      updated_at = datetime('${now}', '-' || (id * 19) || ' hours'),
      restocked_at = CASE WHEN restocked_at IS NULL THEN NULL ELSE datetime('${now}', '-' || id || ' days') END,
      available_on = CASE WHEN available_on IS NULL THEN NULL ELSE date('${now}', '+30 days') END
  `)
  db.close()
}

const test = base.extend<{ frozen: string }>({
  // oxlint-disable-next-line no-empty-pattern
  frozen: async ({}, use) => {
    const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-visual-'))
    const database = join(directory, 'database.sqlite')
    cpSync(process.env.E2E_TEMPLATE as string, database)
    freeze(database)
    const port = await freePort()
    const server = await serve(process.env.E2E_BINARY as string, port, environment(database, port), directory)

    await use(server.url)

    await server.stop()
    rmSync(directory, { recursive: true, force: true })
  },
})

// Fonts differ between machines, so images are compared only where CI made them.
test.skip(({ browserName, isMobile, colorScheme }) => !process.env.CI || browserName !== 'chromium' || isMobile || colorScheme === 'dark')
// A retry would pass against the image the first try wrote.
test.describe.configure({ retries: 0 })
test.use({ locale: 'en-US', timezoneId: 'UTC' })

const variants = [
  ['light', 'light', 'ltr'],
  ['dark', 'dark', 'ltr'],
  ['rtl', 'light', 'rtl'],
] as const

const pages: [string, string, (page: Page) => Promise<void>][] = [
  ['list', '/products', async (page) => expect(page.getByRole('row').nth(1)).toBeVisible()],
  ['form', '/products/1', async (page) => expect(page.getByRole('combobox', { name: /^Category/ })).toContainText('Kitchen')],
  [
    'form-errors',
    '/products/new',
    async (page) => {
      await page.getByRole('button', { name: 'Create', exact: true }).click()
      await expect(page.getByText('Check the form')).toBeVisible()
    },
  ],
  ['sign-in', '/login', async (page) => expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()],
]

for (const [name, path, ready] of pages) {
  test(`${name} looks as before`, async ({ page, frozen, problems }) => {
    problems.allowConsole(/status of 422/)
    await page.clock.setFixedTime(new Date(now))
    if (name !== 'sign-in') {
      await signIn(page, 'admin', frozen)
    }
    // The server writes the direction, so it is there before anything is measured.
    let direction = 'ltr'
    await page.route(`${frozen}/admin${path}`, async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, body: (await response.text()).replace('dir="ltr"', `dir="${direction}"`) })
    })

    for (const [variant, colorScheme, dir] of variants) {
      direction = dir
      await page.emulateMedia({ colorScheme })
      await page.goto(`${frozen}/admin${path}`)
      await ready(page)
      await expect(page.locator('html')).toHaveAttribute('dir', dir)
      await expect(page).toHaveScreenshot(`${name}-${variant}.png`, { fullPage: true, maxDiffPixelRatio: 0.01 })
    }
  })
}
