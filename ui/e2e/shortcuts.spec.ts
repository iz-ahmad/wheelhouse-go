import type { Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn, test } from './fixtures'

const heading = (page: Page, name: string | RegExp) => page.getByRole('heading', { level: 1, name })
const list = (page: Page) => page.getByRole('dialog', { name: 'Keyboard shortcuts' })
const row = (page: Page, does: string) => list(page).getByRole('listitem').filter({ hasText: does })
const single = (page: Page) => list(page).getByRole('switch', { name: 'Shortcuts of a single key' })
const search = (page: Page) => page.getByRole('main').getByRole('searchbox', { name: 'Search' })
const created = (page: Page) => page.getByRole('main').getByRole('link', { name: 'New product' })
const user = (page: Page) => page.getByRole('banner').getByRole('button', { name: /Ada Admin/ })
const path = (page: Page) => new URL(page.url()).pathname

async function open(page: Page, server: string | undefined, at = '/products', title: string | RegExp = 'Products') {
  await signIn(page, 'admin', server)
  await page.goto(`${server ?? ''}/admin${at}`)
  await expect(heading(page, title)).toBeVisible()
}

test('? lists the shortcuts and what works here', async ({ page }) => {
  await open(page, undefined)
  await expect(search(page)).toBeVisible()

  await page.keyboard.press('?')

  await expect(list(page)).toBeVisible()
  await expect(row(page, 'New record')).not.toContainText('Not on this page')
  await expect(row(page, 'Search this list')).not.toContainText('Not on this page')
  await expect(row(page, 'Edit the record')).toContainText('Not on this page')
  await expect(row(page, 'Save the form')).toContainText('Not on this page')
  await expect(row(page, 'Search pages and records')).not.toContainText('Not on this page')
  await expect(single(page)).toBeChecked()
  await settled(page)
  await expectAccessible(page)
  await shot(page, 'shortcuts', 'list')
  await page.keyboard.press('Escape')
  await expect(list(page)).toHaveCount(0)
})

test('the list opens from the user menu, and gives focus back', async ({ page }) => {
  await open(page, undefined)
  await user(page).click()

  await page.getByRole('menuitem', { name: 'Keyboard shortcuts' }).click()
  await expect(list(page)).toBeVisible()
  await list(page).getByRole('button', { name: 'Close' }).click()

  await expect(list(page)).toHaveCount(0)
  await expect(user(page)).toBeFocused()
})

test('/ goes to the search, where the other keys are typed', async ({ page }) => {
  await open(page, undefined)
  await expect(search(page)).toHaveAttribute('aria-keyshortcuts', '/')

  await page.keyboard.press('/')
  await expect(search(page)).toBeFocused()
  await expect(search(page)).toHaveValue('')
  await page.keyboard.type('n/e?')

  await expect(search(page)).toHaveValue('n/e?')
  await expect(list(page)).toHaveCount(0)
  expect(path(page)).toBe('/admin/products')
})

test('n opens a new record, and e edits the one being read', async ({ page }) => {
  await open(page, undefined)
  await expect(created(page)).toHaveAttribute('aria-keyshortcuts', 'n')

  await page.keyboard.press('n')

  await expect(heading(page, 'New product')).toBeFocused()

  await page.goto('/admin/products/4')
  await expect(page.getByRole('main').getByRole('link', { name: 'Edit', exact: true })).toHaveAttribute('aria-keyshortcuts', 'e')
  await page.keyboard.press('e')

  await expect(page.getByRole('textbox', { name: /^Name/ })).toBeVisible()
  expect(path(page)).toBe('/admin/products/4/edit')
})

test('n does nothing where nothing can be created', async ({ page }) => {
  await open(page, undefined, '/events', 'Events')
  await expect(page.getByRole('main').getByRole('row').nth(1)).toBeVisible()

  await page.keyboard.press('n')
  await page.keyboard.press('?')

  await expect(row(page, 'New record')).toContainText('Not on this page')
  expect(path(page)).toBe('/admin/events')
})

test('nothing behind an open dialog answers', async ({ page }) => {
  await open(page, undefined, '/products/4', 'Jute rug')
  await page.getByRole('main').getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page.getByRole('alertdialog')).toBeVisible()

  await page.keyboard.press('e')
  await page.keyboard.press('?')

  await expect(list(page)).toHaveCount(0)
  expect(path(page)).toBe('/admin/products/4')
})

test('turning them off lasts, and Ctrl+K stays', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await expect(search(page)).toBeVisible()
  await page.keyboard.press('?')
  const saved = page.waitForResponse('**/preferences')

  await single(page).click()
  await expect(single(page)).not.toBeChecked()
  await expect(row(page, 'New record')).toContainText('Turned off')
  await saved
  await page.keyboard.press('Escape')
  await page.reload()
  await expect(search(page)).toBeVisible()

  for (const key of ['n', '/', '?']) await page.keyboard.press(key)

  await expect(list(page)).toHaveCount(0)
  await expect(search(page)).not.toBeFocused()
  await expect(search(page)).not.toHaveAttribute('aria-keyshortcuts')
  await expect(created(page)).not.toHaveAttribute('aria-keyshortcuts')
  expect(path(page)).toBe('/admin/products')
  await page.keyboard.press('Control+k')
  await expect(page.getByRole('dialog', { name: 'Search pages and records' })).toBeVisible()
  await page.keyboard.press('Escape')
  // The way back is in the menu.
  await user(page).click()
  await page.getByRole('menuitem', { name: 'Keyboard shortcuts' }).click()
  await single(page).click()
  await page.keyboard.press('Escape')
  await expect(list(page)).toHaveCount(0)
  await page.keyboard.press('n')
  await expect(heading(page, 'New product')).toBeVisible()
})

test('Ctrl+S saves the form as its button does', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/products/new', 'New product')
  // The browser's own dialog would be opened by a press nobody prevented.
  await page.evaluate(() => {
    const seen = window as unknown as { taken: boolean[] }
    seen.taken = []
    addEventListener('keydown', (event) => event.key.toLowerCase() === 's' && seen.taken.push(event.defaultPrevented))
  })
  const name = page.getByRole('textbox', { name: /^Name/ })
  await expect(name).toBeVisible()

  await page.keyboard.press('Control+s')

  await expect(page.getByRole('heading', { level: 2, name: 'Check the form' })).toBeVisible()
  await name.fill('Ash stool')
  await page.getByLabel('Status', { exact: false }).selectOption('live')
  await page.getByRole('textbox', { name: /^Price(?! currency)/ }).fill('12.50')
  await page.getByRole('combobox', { name: 'Price currency' }).selectOption('EUR')
  await page.keyboard.press('Control+s')

  await expect(heading(page, 'Ash stool')).toBeFocused()
  expect(await page.evaluate(() => (window as unknown as { taken: boolean[] }).taken)).toEqual([true, true])
})

test('a layout with no Latin letters saves and searches by where the key is', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/products/new', 'New product')
  await expect(page.getByRole('textbox', { name: /^Name/ })).toBeVisible()
  // No layout can be chosen here, so the press is made as such a keyboard sends it.
  const press = (key: string, code: string) =>
    page.evaluate(
      (init) => !document.body.dispatchEvent(new KeyboardEvent('keydown', { ...init, ctrlKey: true, bubbles: true, cancelable: true })),
      { key, code },
    )

  expect(await press('ы', 'KeyS')).toBe(true)
  await expect(page.getByRole('heading', { level: 2, name: 'Check the form' })).toBeVisible()

  expect(await press('л', 'KeyK')).toBe(true)
  await expect(page.getByRole('dialog', { name: 'Search pages and records' })).toBeVisible()
})
