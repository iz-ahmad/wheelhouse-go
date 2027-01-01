import type { Locator, Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const button = (scope: Page | Locator, name: string) => scope.getByRole('button', { name, exact: true })
const kind = (scope: Page | Locator) => scope.getByRole('combobox', { name: 'Subject type', exact: true })
const subject = (scope: Page | Locator) => scope.getByRole('combobox', { name: /^Subject \(required\)/ })
const search = (page: Page) => page.getByRole('combobox', { name: 'Search Subject', exact: true })
const title = (scope: Page | Locator) => scope.getByRole('textbox', { name: 'Title (required)', exact: true })
const notes = (page: Page) => page.getByRole('table', { name: 'Notes', exact: true })

const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)

async function open(page: Page, server: string, path: string) {
  await signIn(page, 'admin', server)
  await page.goto(server + path)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

// Opens the list of types, goes down one and takes it: the same keys in every browser.
async function nextType(page: Page, expected: string) {
  await kind(page).focus()
  for (const key of ['Enter', 'ArrowDown', 'Enter']) await page.keyboard.press(key)
  await expect(kind(page)).toHaveValue(expected)
  await expect(kind(page)).toBeFocused()
}

async function pick(page: Page, name: string) {
  await expect(subject(page)).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(search(page)).toBeFocused()
  await search(page).fill(name)
  await expect(page.getByRole('dialog', { name: 'Subject', exact: true }).getByRole('option')).toHaveText([name])
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(subject(page)).toContainText(name)
}

test('a note’s subject is a type, then a record, by keyboard, and the list names it', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/notes/new')
  await title(page).fill('Prefers to be called in the morning.')
  await expect(subject(page)).toBeDisabled()

  await nextType(page, 'products')
  await page.keyboard.press('Tab')
  await pick(page, "Chef's knife")

  // Another type takes the record with it.
  await nextType(page, 'customers')
  await expect(subject(page)).not.toContainText("Chef's knife")
  await page.keyboard.press('Tab')
  await pick(page, 'Blake Carter')
  await expectAccessible(page)
  await shot(page, 'morph', 'new_note')
  expect(await fits(page)).toBe(true)

  await button(page, 'Create').click()
  await expect(page.getByRole('status').filter({ hasText: 'Note created.' })).toBeVisible()
  await page.goto(`${ownServer}/admin/notes`)
  await expect(notes(page).getByRole('row', { name: /called in the morning/ })).toContainText('Blake Carter')
  await expectAccessible(page)
  await shot(page, 'morph', 'list')
})

test('a note can’t be saved about nothing', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/admin/notes/1/edit')
  await expect(kind(page)).toHaveValue('products')
  await expect(subject(page)).toContainText('Cast iron skillet')

  await kind(page).selectOption('customers')
  await button(page, 'Save').click()

  await expect(page.getByRole('link', { name: 'The subject field is required.' })).toBeVisible()
  await expect(kind(page)).toHaveValue('customers')
  await expectAccessible(page)
  await shot(page, 'morph', 'required')
})

test('a note made from a customer’s page is about that customer', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/customers/1/edit')
  await expect(notes(page)).toContainText('Asks for gift wrapping on every order.')

  await button(page, 'New note').click()
  const made = page.getByRole('alertdialog', { name: 'New note' })
  await expect(title(made)).toBeFocused()
  await expect(kind(made)).toHaveCount(0)
  await title(made).fill('Moved to a new address.')
  await button(made, 'Create').click()

  await expect(made).toHaveCount(0)
  await expect(notes(page)).toContainText('Moved to a new address.')
  await expectAccessible(page)
  await shot(page, 'morph', 'customer_notes')
  expect(await fits(page)).toBe(true)
})
