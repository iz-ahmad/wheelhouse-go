import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const admin = () => process.env.E2E_OPEN_URL as string
const category = (page: Page) => page.getByRole('combobox', { name: /^Category/ })
const search = (page: Page) => page.getByRole('combobox', { name: 'Search Category' })
const options = (page: Page) => page.getByRole('listbox').getByRole('option')
const save = (page: Page) => page.getByRole('button', { name: 'Save', exact: true })
const saved = (page: Page) => page.getByRole('status').filter({ hasText: 'Changes saved.' })

async function open(page: Page, server: string, path = '/products/1/edit') {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
  await expect(category(page)).toBeVisible()
}

async function stored(page: Page, server: string): Promise<string | null> {
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records/1`)

  return ((await response.json()) as { values: Record<string, { value: string | null }> }).values.category!.value
}

test('choosing a category by typing, with the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await expect(category(page)).toContainText('Kitchen')

  await category(page).focus()
  await page.keyboard.press('Enter')
  await expect(search(page)).toBeFocused()
  await expect(options(page).first()).toBeVisible()
  await shot(page, 'record', 'picker')
  await page.keyboard.type('Gard')
  await expect(options(page)).toHaveText(['Garden'])
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')

  await expect(category(page)).toContainText('Garden')
  await expect(category(page)).toBeFocused()
  await save(page).click()
  await expect(saved(page)).toBeVisible()
  expect(await stored(page, ownServer)).toBe('6')
  await page.reload()
  await expect(category(page)).toContainText('Garden')
})

test('escape closes the picker and changes nothing', async ({ page }) => {
  await open(page, admin())
  await category(page).click()
  await expect(search(page)).toBeFocused()

  await page.keyboard.press('Escape')

  await expect(search(page)).toHaveCount(0)
  await expect(category(page)).toBeFocused()
  await expect(category(page)).toContainText('Kitchen')
})

test('a choice can be cleared', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await category(page).click()
  await page.getByRole('button', { name: 'Clear' }).click()

  await expect(category(page)).not.toContainText('Kitchen')
  await expect(category(page)).toBeFocused()
  await save(page).click()
  await expect(saved(page)).toBeVisible()
  expect(await stored(page, ownServer)).toBeNull()
})

test('a slow answer never replaces a newer one', async ({ page }) => {
  await open(page, admin())
  await page.route('**/options/category*', async (route) => {
    await new Promise((done) => setTimeout(done, route.request().url().includes('search=Gar') ? 800 : 50))
    await route.continue().catch(() => {})
  })
  await category(page).click()

  const slow = page.waitForRequest(/search=Gar/)
  await search(page).fill('Gar')
  await slow
  await search(page).fill('Off')

  await expect(options(page)).toHaveText(['Office'])
  await page.waitForTimeout(1000)
  await expect(options(page)).toHaveText(['Office'])
})

test('more matches than fit ask for more typing', async ({ page }) => {
  await open(page, admin())
  await page.route('**/options/category*', (route) => route.fulfill({ json: { options: [{ value: '1', label: 'Kitchen' }], more: true } }))

  await category(page).click()

  await expect(page.getByText('More match: keep typing')).toBeVisible()
})

test('a list the reader may not see says so', async ({ page, problems }) => {
  problems.allowConsole(/status of 403/)
  await open(page, admin())
  await page.route('**/options/category*', (route) => route.fulfill({ status: 403, json: { message: 'Forbidden' } }))

  await category(page).click()

  await expect(page.getByText('You may not see Category')).toBeVisible()
})

test('a link to something the reader can’t see is kept', async ({ page, ownServer }) => {
  await page.route('**/resources/products/records/1', async (route) => {
    if (route.request().method() !== 'GET') {
      return route.continue()
    }
    const response = await route.fetch()
    const record = await response.json()
    record.values.category = { value: '1', label: '', hidden: true }
    await route.fulfill({ response, json: record })
  })
  await open(page, ownServer)
  await expect(category(page)).toContainText("A record you can't see")

  await page.getByRole('textbox', { name: /^Name/ }).fill('Renamed')
  const sent = page.waitForRequest((request) => request.method() === 'PUT' && !request.headers()['precognition'])
  await save(page).click()

  expect((await sent).postDataJSON().category).toBe('1')
  await expect(saved(page)).toBeVisible()
  expect(await stored(page, ownServer)).toBe('1')
})

for (const dir of ['ltr', 'rtl']) {
  test(`the open picker is accessible and inside the window, ${dir}`, async ({ page, isMobile }) => {
    await open(page, admin())
    await page.evaluate((to) => (document.documentElement.dir = to), dir)

    for (const width of [360, 1280]) {
      await page.setViewportSize({ width, height: 800 })
      await category(page).click()
      await expect(options(page).filter({ hasText: 'Garden' })).toBeVisible()
      await expectAccessible(page)
      const box = (await page.getByRole('listbox').boundingBox())!
      expect(box.x, `start at ${width}`).toBeGreaterThanOrEqual(0)
      expect(box.x + box.width, `end at ${width}`).toBeLessThanOrEqual(width)
      // Each project pictures the width it stands for.
      if (width === (isMobile ? 360 : 1280)) {
        await shot(page, 'form', `picker_${dir}`)
      }
      await page.keyboard.press('Escape')
      await expect(search(page)).toHaveCount(0)
    }
  })
}
