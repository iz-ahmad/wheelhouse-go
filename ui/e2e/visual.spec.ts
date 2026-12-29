import type { Page } from '@playwright/test'
import { expect, signIn } from './fixtures'
import { now, test } from './frozen'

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
  [
    'list-filtered',
    '/products?filter=status:draft&filter=stock:1..',
    async (page) => expect(page.getByRole('list', { name: 'Filters in use' }).getByRole('listitem')).toHaveCount(2),
  ],
  [
    'views-menu',
    '/products?tab=drafts',
    async (page) => {
      await expect(page.getByRole('row').nth(1)).toBeVisible()
      await page.locator('button[data-views]').click()
      await expect(page.getByRole('menuitem', { name: 'Save this view…' })).toBeVisible()
    },
  ],
  [
    'columns',
    '/customers',
    async (page) => {
      await expect(page.getByRole('row').nth(1)).toBeVisible()
      await page.getByRole('button', { name: 'Columns' }).click()
      await expect(page.getByRole('dialog', { name: 'Columns' })).toBeVisible()
    },
  ],
  ['form', '/products/1/edit', async (page) => expect(page.getByRole('combobox', { name: /^Category/ })).toContainText('Kitchen')],
  ['detail', '/products/4', async (page) => expect(page.getByRole('button', { name: 'Edit Price' })).toBeVisible()],
  [
    'form-errors',
    '/products/new',
    async (page) => {
      await page.getByRole('button', { name: 'Create', exact: true }).click()
      await expect(page.getByText('Check the form')).toBeVisible()
    },
  ],
  [
    'palette',
    '/customers',
    async (page) => {
      await expect(page.getByRole('row').nth(1)).toBeVisible()
      await page.keyboard.press('Control+k')
      await page.getByRole('combobox', { name: 'Search' }).fill('an')
      await expect(page.getByRole('option', { name: 'See all in Products' })).toBeVisible()
    },
  ],
  [
    'row-menu',
    '/products',
    async (page) => {
      await page.getByRole('button', { name: 'Actions for Jute rug' }).click()
      await expect(page.getByRole('menuitem', { name: 'Publish' })).toBeVisible()
    },
  ],
  [
    'action',
    '/products/4/edit',
    async (page) => {
      await page.getByRole('button', { name: 'Actions', exact: true }).click()
      await page.getByRole('menuitem', { name: 'Move to category' }).click()
      await expect(page.getByRole('alertdialog').getByRole('combobox', { name: /^Category/ })).toBeVisible()
    },
  ],
  [
    'selection',
    '/products',
    async (page) => {
      await page.getByRole('checkbox', { name: 'Select Jute rug' }).check()
      await expect(page.getByRole('region', { name: 'Selection' })).toBeVisible()
    },
  ],
  [
    'edit-cell',
    '/products',
    async (page) => {
      await page.getByRole('button', { name: /^Edit Stock for Jute rug, / }).click()
      await expect(page.getByRole('textbox', { name: 'Stock for Jute rug' })).toBeFocused()
    },
  ],
  ['sign-in', '/login', async (page) => expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()],
]

// These start with products in the trash.
const trash: typeof pages = [
  ['trash', '/products?tab=trash', async (page) => expect(page.getByRole('row').nth(2)).toBeVisible()],
  ['trashed-record', '/products/trash/4', async (page) => expect(page.getByRole('button', { name: 'Delete for good' })).toBeVisible()],
]

for (const [name, path, ready] of pages) {
  looks(name, path, ready)
}

test.describe(() => {
  test.use({ trashed: [1, 4] })
  for (const [name, path, ready] of trash) {
    looks(name, path, ready)
  }
})

// Queued exports need a worker, so these are written here.
const exported = { resource: 'products', label: 'Products', format: 'xlsx', done: 0, total: 0, size: 0, problem: '', slow: false }
const exportsHeld = [
  { ...exported, id: 3, name: 'products-2027-01-15.xlsx', state: 'running', done: 12_000, total: 48_210, createdAt: '2027-01-15T11:59:00Z' },
  { ...exported, id: 2, name: 'products-2027-01-15.xlsx', state: 'ready', size: 4_200_000, createdAt: '2027-01-15T09:30:00Z' },
  { ...exported, id: 1, name: 'products-2027-01-14.xlsx', state: 'failed', problem: 'The export couldn’t be made. Try again.', createdAt: '2027-01-14T16:05:00Z' },
].map((one) => ({ expiresAt: '2027-01-16T09:30:00Z', ...one }))

test.describe(() => {
  test.beforeEach(async ({ page }) => page.route('**/api/v1/exports', (route) => route.fulfill({ json: { exports: exportsHeld } })))
  looks('exports', '/exports', async (page) => expect(page.getByRole('link', { name: /^Download/ })).toBeVisible())
})

function looks(name: string, path: string, ready: (page: Page) => Promise<void>) {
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
