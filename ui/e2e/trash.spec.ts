import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.getByRole('alertdialog')
const inDialog = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true })
const question = (page: Page, name: string) => page.getByRole('alertdialog', { name, exact: true })
const bar = (page: Page) => page.getByRole('region', { name: 'Selection' })
const inBar = (page: Page, name: string) => bar(page).getByRole('button', { name, exact: true })
const box = (page: Page, record: string) => page.getByRole('checkbox', { name: `Select ${record}`, exact: true })
const rowMenu = (page: Page, record: string) => button(page, `Actions for ${record}`)
const items = (page: Page) => page.getByRole('menu').getByRole('menuitem')
const item = (page: Page, name: string) => page.getByRole('menuitem', { name, exact: true })
const notice = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text })
const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })
const row = (page: Page, name: string) => page.getByRole('table').getByRole('link', { name, exact: true })
const tab = (page: Page) => page.getByRole('navigation', { name: 'Products' }).getByRole('link', { name: 'Trash', exact: true })
const since = (page: Page) => page.getByText(/^In the trash since /)

// Product 1 is the Cast iron skillet, 2 the Percale sheet set, 4 the Jute rug, a
// draft with a long description.
const api = '/admin/api/v1/resources/products'
const sameSite = { 'Sec-Fetch-Site': 'same-origin' }

async function open(page: Page, server: string, path: string, who: 'admin' | 'support' = 'admin') {
  await signIn(page, who, server)
  await page.goto(`${server}/admin${path}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

// What someone else does, or did before the test.
async function trashed(page: Page, server: string, ...keys: number[]) {
  for (const key of keys) {
    const response = await page.request.delete(`${server}${api}/records/${key}`, { headers: sameSite })
    expect(response.status()).toBe(204)
  }
}

async function restored(page: Page, server: string, key: number) {
  const response = await page.request.post(`${server}${api}/trash/${key}/restore`, { headers: sameSite })
  expect(response.status()).toBe(204)
}

const status = async (page: Page, server: string, path: string) => (await page.request.get(server + api + path)).status()

const address = (page: Page) => {
  const url = new URL(page.url())

  return url.pathname + url.search
}

test('a deleted product goes to the trash and Undo brings it back', async ({ page, ownServer }) => {
  await page.clock.install()
  await open(page, ownServer, '/products?search=Jute+rug')

  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Delete').click()
  await expect(question(page, 'Move “Jute rug” to the trash?')).toContainText('It can be restored from the trash.')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'trash', 'question')
  await inDialog(page, 'Move to trash').click()

  await expect(notice(page, '“Jute rug” is in the trash.')).toBeVisible()
  await expect(row(page, 'Jute rug')).toHaveCount(0)
  await shot(page, 'trash', 'undo')
  // Longer than other notices, so that there is time to take it back.
  await page.clock.runFor(7000)
  await expect(button(page, 'Undo')).toBeVisible()
  await button(page, 'Undo').click()

  await expect(notice(page, '“Jute rug” is back.')).toBeVisible()
  await expect(row(page, 'Jute rug')).toBeVisible()

  // And from the record's own page.
  await row(page, 'Jute rug').click()
  await button(page, 'Delete').click()
  await inDialog(page, 'Move to trash').click()
  await expect(notice(page, '“Jute rug” is in the trash.')).toBeVisible()
  expect(address(page)).toBe('/admin/products')
  await button(page, 'Undo').click()
  await expect(notice(page, '“Jute rug” is back.')).toBeVisible()
  expect(await status(page, ownServer, '/records/4')).toBe(200)
})

test('restoring from the trash, one and many', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 1, 2, 4)
  await page.reload()

  await tab(page).click()

  expect(address(page)).toBe('/admin/products?tab=trash')
  await expect(row(page, 'Jute rug')).toHaveAttribute('href', '/admin/products/trash/4')
  await expect(page.getByRole('link', { name: 'New product' })).toHaveCount(0)
  await expect(page.getByRole('table').getByRole('button', { name: /^Edit / })).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'trash', 'tab')

  await rowMenu(page, 'Jute rug').click()
  await expect(items(page)).toHaveText(['Restore', 'Delete for good'])
  await item(page, 'Restore').click()
  await expect(notice(page, '“Jute rug” is back.')).toBeVisible()
  await expect(row(page, 'Jute rug')).toHaveCount(0)

  await box(page, 'Cast iron skillet').check()
  await box(page, 'Percale sheet set').check()
  await expect(bar(page).getByRole('button')).toHaveText(['Restore', 'Export', 'Delete for good', 'Clear'])
  await inBar(page, 'Restore').click()

  await expect(notice(page, 'Restore: 2 done.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'The trash is empty.' })).toBeVisible()
  await shot(page, 'trash', 'empty')
})

test('deleting for good asks, and starts on Cancel', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 1, 2, 4)
  await page.goto(`${ownServer}/admin/products/trash/4`)

  const purge = page.getByRole('main').getByRole('button', { name: 'Delete for good', exact: true })
  await purge.click()
  await expect(question(page, 'Delete “Jute rug” for good?')).toContainText('This can’t be undone.')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await shot(page, 'trash', 'for-good')
  await page.keyboard.press('Escape')
  await expect(purge).toBeFocused()
  await purge.click()
  await inDialog(page, 'Delete for good').click()

  await expect(notice(page, '“Jute rug” is deleted for good.')).toBeVisible()
  expect(address(page)).toBe('/admin/products?tab=trash')
  expect(await status(page, ownServer, '/trash/4')).toBe(404)

  await box(page, 'Cast iron skillet').check()
  await box(page, 'Percale sheet set').check()
  await inBar(page, 'Delete for good').click()
  await expect(dialog(page).getByRole('heading', { name: 'Delete for good: 2 products', exact: true })).toBeVisible()
  await expect(dialog(page)).toContainText('This can’t be undone.')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await inDialog(page, 'Delete for good').click()
  await expect(notice(page, 'Delete for good: 2 done.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'The trash is empty.' })).toBeVisible()
})

test('support may restore but not delete for good', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products', 'support')
  await trashed(page, ownServer, 4)
  await page.goto(`${ownServer}/admin/products?tab=trash`)

  await rowMenu(page, 'Jute rug').click()
  await expect(items(page)).toHaveText(['Restore'])
  await page.keyboard.press('Escape')
  await row(page, 'Jute rug').click()
  await expect(since(page)).toBeVisible()
  await expect(button(page, 'Delete for good')).toHaveCount(0)
  await button(page, 'Restore').click()

  await expect(notice(page, '“Jute rug” is back.')).toBeVisible()
  await expect(button(page, 'Delete')).toBeVisible()
  expect(address(page)).toBe('/admin/products/4')
})

test('a record in the trash can’t be changed', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 4)
  await page.goto(`${ownServer}/admin/products/trash/4`)

  const main = page.getByRole('main')
  await expect(heading(page, 'Jute rug')).toBeVisible()
  await expect(since(page)).toBeVisible()
  await expect(main.getByRole('definition').filter({ hasText: 'keep it away from standing water' })).toBeVisible()
  await expect(main.getByRole('button', { name: 'Restore', exact: true })).toBeVisible()
  await expect(main.getByRole('button', { name: 'Delete for good', exact: true })).toBeVisible()
  await expect(main.getByRole('button', { name: /^(Edit .*|Delete|Actions)$/ })).toHaveCount(0)
  await expect(main.getByRole('link', { name: 'Edit', exact: true })).toHaveCount(0)
  await expect(main.getByRole('textbox')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'trash', 'record')

  // A resource with no page to read its records on shows its form's values.
  await page.route('**/api/v1/resources/products', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...((await response.json()) as object), detail: false } })
  })
  await page.reload()
  await expect(since(page)).toBeVisible()
  await expect(main.getByRole('term').filter({ hasText: 'Weight (kg)' })).toBeVisible()
  await expect(main.getByRole('button', { name: /^(Edit .*|Delete|Actions|Save changes)$/ })).toHaveCount(0)
  await expect(main.getByRole('textbox')).toHaveCount(0)
})

test('the old address says not found and points to the trash', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/404/)
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 4)

  // For any key that isn't there, so it tells nobody which records exist.
  for (const path of ['/products/4', '/products/4/edit', '/products/99999']) {
    await page.goto(`${ownServer}/admin${path}`)
    await expect(heading(page, 'Page not found')).toBeVisible()
    await expect(page.getByRole('link', { name: 'Look in the trash' })).toBeVisible()
  }
  await shot(page, 'trash', 'not-found')
  await page.getByRole('link', { name: 'Look in the trash' }).click()
  await expect(row(page, 'Jute rug')).toBeVisible()
  expect(address(page)).toBe('/admin/products?tab=trash')

  await page.goto(`${ownServer}/admin/customers/99999`)
  await expect(heading(page, 'Page not found')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Look in the trash' })).toHaveCount(0)
})

test('filters and search work in the trash', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 1, 4)
  await page.goto(`${ownServer}/admin/products?tab=trash`)

  await page.getByRole('searchbox', { name: 'Search' }).fill('Jute')
  await expect(row(page, 'Cast iron skillet')).toHaveCount(0)
  await expect(row(page, 'Jute rug')).toBeVisible()

  await page.goto(`${ownServer}/admin/products?tab=trash&filter=status:live`)
  await expect(row(page, 'Cast iron skillet')).toBeVisible()
  await expect(row(page, 'Jute rug')).toHaveCount(0)

  await page.goto(`${ownServer}/admin/products?tab=trash&search=nothing+like+it`)
  await expect(page.getByRole('heading', { name: 'Nothing in Products matches “nothing like it”' })).toBeVisible()
})

test('someone else restored it first', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/404/)
  const gone = notice(page, '“Jute rug” is no longer in the trash.')
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 4)
  await page.goto(`${ownServer}/admin/products?tab=trash`)

  // From a row's menu, read before the other one got there.
  await rowMenu(page, 'Jute rug').click()
  await expect(item(page, 'Restore')).toBeVisible()
  await restored(page, ownServer, 4)
  await item(page, 'Restore').click()
  await expect(gone).toBeVisible()
  await expect(row(page, 'Jute rug')).toHaveCount(0)

  // From its page.
  await trashed(page, ownServer, 4)
  await page.goto(`${ownServer}/admin/products/trash/4`)
  await expect(since(page)).toBeVisible()
  await restored(page, ownServer, 4)
  await button(page, 'Restore').click()
  await expect(gone).toBeVisible()
  expect(address(page)).toBe('/admin/products?tab=trash')

  // Too late to undo.
  await page.goto(`${ownServer}/admin/products/4`)
  await button(page, 'Delete').click()
  await inDialog(page, 'Move to trash').click()
  await expect(button(page, 'Undo')).toBeVisible()
  await restored(page, ownServer, 4)
  await button(page, 'Undo').click()
  await expect(gone).toBeVisible()
})

test('someone else restored it before it was deleted for good', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/404/)
  await open(page, ownServer, '/products')
  await trashed(page, ownServer, 4)
  await page.goto(`${ownServer}/admin/products/trash/4`)
  await button(page, 'Delete for good').click()
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await restored(page, ownServer, 4)

  await inDialog(page, 'Delete for good').click()

  // The page no longer offers what can't be done.
  await expect(since(page)).toHaveCount(0)
  await expect(button(page, 'Restore')).toHaveCount(0)
  expect(await status(page, ownServer, '/records/4')).toBe(200)
})

test('only the keyboard', async ({ page, ownServer, browserName }) => {
  test.skip(browserName === 'webkit', 'WebKit reaches buttons with Tab only when the system setting says so')
  await open(page, ownServer, '/products/4')
  const tabTo = async (target: ReturnType<Page['getByRole']>, key = 'Tab') => {
    for (let i = 0; i < 60; i++) {
      if (await target.evaluate((element) => element === document.activeElement)) break
      await page.keyboard.press(key)
    }
    await expect(target).toBeFocused()
  }

  await tabTo(button(page, 'Delete'))
  await page.keyboard.press('Enter')
  await expect(inDialog(page, 'Cancel')).toBeFocused()
  await tabTo(inDialog(page, 'Move to trash'))
  await page.keyboard.press('Enter')
  await expect(heading(page, 'Products')).toBeFocused()
  await tabTo(button(page, 'Undo'), 'Shift+Tab')
  await page.keyboard.press('Enter')
  await expect(notice(page, '“Jute rug” is back.')).toBeVisible()
  // The button is gone with its notice.
  await expect(heading(page, 'Products')).toBeFocused()

  await trashed(page, ownServer, 4)
  await tabTo(tab(page))
  await page.keyboard.press('Enter')
  await tabTo(rowMenu(page, 'Jute rug'))
  await page.keyboard.press('Enter')
  // What a row offers arrives after its menu, which the arrows then walk.
  await expect(item(page, 'Restore')).toBeVisible()
  await page.keyboard.press('ArrowDown')
  await expect(item(page, 'Restore')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(notice(page, '“Jute rug” is back.')).toBeVisible()
})
