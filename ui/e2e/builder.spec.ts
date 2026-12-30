import { readFile } from 'node:fs/promises'
import type { Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn, test } from './fixtures'

const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')
const count = (page: Page) => page.getByRole('status').filter({ hasText: /\d/ })
const filtersButton = (page: Page) => page.getByRole('button', { name: /^Filters/ })
const builder = (page: Page) => page.getByRole('dialog', { name: 'Advanced filter' })
const group = (page: Page, name: string) => builder(page).getByRole('group', { name, exact: true })
const condition = (page: Page, number: number) => group(page, `Condition ${number}`)
const field = (page: Page, number: number) => condition(page, number).getByRole('combobox', { name: 'Field' })
const comparison = (page: Page, number: number) => condition(page, number).getByRole('combobox', { name: 'Comparison' })
const value = (page: Page, number: number, name = 'Value') => condition(page, number).getByRole('textbox', { name, exact: true })
const apply = (page: Page) => builder(page).getByRole('button', { name: 'Apply' })
const chips = (page: Page) => page.getByRole('list', { name: 'Filters in use' }).getByRole('listitem')
const chip = (page: Page) => page.getByRole('button', { name: /^Advanced:/ })
const where = (page: Page) => new URL(page.url()).searchParams.get('where')
const asking = (expression: unknown) => `?where=${encodeURIComponent(JSON.stringify(expression))}`

// Of the four with "linen" in their names, the apron is neither.
const linen = { all: [['name', 'contains', 'linen'], { any: [['status', 'any_of', 'draft'], ['stock', 'between', '100..']] }] }
const found = ['Linen curtains', 'Linen duvet cover', 'Linen lampshade']

async function open(page: Page, path = '/products', server = process.env.E2E_OPEN_URL) {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
}

async function build(page: Page) {
  await filtersButton(page).click()
  await page.getByRole('dialog', { name: 'Filters' }).getByRole('button', { name: 'Advanced filter' }).click()
  await expect(builder(page)).toBeVisible()
  await settled(page)
}

async function shows(page: Page, names: string[]) {
  await expect(rows(page)).toHaveCount(names.length)
  for (const name of names) {
    await expect(rows(page).filter({ hasText: name })).toHaveCount(1)
  }
}

test('nested groups narrow the list, and Back and reload keep them', async ({ page }) => {
  await open(page)
  await expect(count(page)).toContainText('1–25 of 128')
  await build(page)

  await field(page, 1).selectOption('Name')
  await value(page, 1).fill('linen')
  await group(page, 'Group 1').getByRole('button', { name: 'Add group' }).click()
  const inner = group(page, 'Group 2, inside group 1')
  await expect(inner.getByRole('combobox', { name: 'Match' })).toHaveValue('any')
  await expect(field(page, 2)).toBeFocused()
  await field(page, 2).selectOption('Status')
  await condition(page, 2).getByRole('checkbox', { name: 'Draft' }).check()
  await inner.getByRole('button', { name: 'Add condition' }).click()
  await field(page, 3).selectOption('Stock')
  await comparison(page, 3).selectOption('is at least')
  await value(page, 3).fill('100')
  await expectAccessible(page)
  await shot(page, 'builder', 'nested')
  await apply(page).click()

  await expect(builder(page)).toHaveCount(0)
  await shows(page, found)
  expect(JSON.parse(where(page)!)).toEqual(linen)
  await expect(chips(page)).toHaveText([/^Advanced: Name contains “linen” and \(Status is any of Draft/])
  await expect(chip(page)).toHaveAccessibleName('Advanced: Name contains “linen” and (Status is any of Draft or Stock is at least 100)')
  await expect(filtersButton(page)).toHaveAccessibleName('Filters 1 in use')
  await shot(page, 'builder', 'chip')

  await page.goBack()
  await expect(count(page)).toContainText('1–25 of 128')
  await expect(chips(page)).toHaveCount(0)
  await page.goForward()
  await shows(page, found)
  await page.reload()
  await shows(page, found)

  // The chip opens what the address holds, and its × clears it.
  await chip(page).click()
  await expect(value(page, 3)).toHaveValue('100')
  await expect(comparison(page, 3)).toHaveValue('from')
  await page.keyboard.press('Escape')
  await expect(builder(page)).toHaveCount(0)
  await expect(chip(page)).toBeFocused()
  await chips(page).getByRole('button', { name: 'Remove filter: Advanced filter' }).click()
  await expect(count(page)).toContainText('1–25 of 128')
  expect(where(page)).toBeNull()
})

test('counting related records', async ({ page }) => {
  await open(page, '/categories')
  await expect(rows(page)).toHaveCount(8)
  await build(page)

  await field(page, 1).selectOption('Products')
  await comparison(page, 1).selectOption('has at most')
  await condition(page, 1).getByRole('textbox', { name: 'How many' }).fill('15')
  await apply(page).click()

  // One product of the bathroom's sixteen is in no category.
  await shows(page, ['Bathroom'])
  await expect(chips(page)).toHaveText([/^Advanced: Products has at most 15/])

  await chip(page).click()
  await comparison(page, 1).selectOption('has none')
  await apply(page).click()
  await expect(page.getByRole('heading', { name: 'Nothing in Categories matches these filters' })).toBeVisible()
  await page.getByRole('main').getByRole('button', { name: 'Clear filters' }).last().click()
  await expect(rows(page)).toHaveCount(8)
})

test('a view brings an advanced filter back', async ({ page, ownServer }) => {
  await open(page, `/products${asking(linen)}`, ownServer)
  await shows(page, found)

  await page.locator('button[data-views]').click()
  await page.getByRole('menuitem', { name: 'Save this view…' }).click()
  const save = page.getByRole('dialog', { name: 'Save this view' })
  await save.getByRole('textbox', { name: 'Name' }).fill('Linen to sort out')
  await save.getByRole('button', { name: 'Save' }).click()
  await expect(save).toHaveCount(0)

  await page.goto(`${ownServer}/admin/products`)
  await expect(count(page)).toContainText('of 128')
  await page.locator('button[data-views]').click()
  await page.getByRole('menuitemradio', { name: 'Linen to sort out' }).click()
  await shows(page, found)
  await expect(page.locator('button[data-views]')).toHaveText('Linen to sort out')
  await expect(chip(page)).toBeVisible()
})

test('an unfinished condition is named and nothing is lost', async ({ page }) => {
  await open(page)
  await build(page)
  const add = group(page, 'Group 1').getByRole('button', { name: 'Add condition' })

  await field(page, 1).selectOption('Name')
  await add.click()
  await field(page, 2).selectOption('Stock')
  await comparison(page, 2).selectOption('is between')
  await value(page, 2, 'From').fill('5')
  await add.click()
  await field(page, 3).selectOption('Price')
  await comparison(page, 3).selectOption('is at least')
  await value(page, 3).fill('twelve')
  await apply(page).click()

  await expect(condition(page, 1)).toContainText('Enter a value.')
  await expect(condition(page, 2)).toContainText('Fill in both ends.')
  await expect(condition(page, 3)).toContainText('Write a number such as 17.50.')
  await expect(value(page, 1)).toBeFocused()
  await expect(value(page, 1)).toHaveAttribute('aria-invalid', 'true')
  expect(where(page)).toBeNull()
  // Two boxes for a range don't squeeze the button that removes it.
  const removes = builder(page).getByRole('button', { name: /^Remove condition/ })
  expect(new Set(await removes.evaluateAll((all) => all.map((one) => one.getBoundingClientRect().width))).size).toBe(1)
  await expectAccessible(page)
  await shot(page, 'builder', 'unfinished')

  // Closed without applying, it is all still there.
  await page.keyboard.press('Escape')
  await expect(builder(page)).toHaveCount(0)
  await expect(filtersButton(page)).toBeFocused()
  await build(page)
  await expect(value(page, 2, 'From')).toHaveValue('5')
  await expect(value(page, 3)).toHaveValue('twelve')

  await value(page, 1).fill('lamp')
  await expect(condition(page, 1)).not.toContainText('Enter a value.')
  await condition(page, 2).getByRole('button', { name: 'Remove condition 2' }).click()
  // The next condition takes the place of the one removed.
  await expect(field(page, 2)).toBeFocused()
  await value(page, 2).fill('1')
  await apply(page).click()
  await expect(builder(page)).toHaveCount(0)
  expect(JSON.parse(where(page)!)).toEqual({ all: [['name', 'contains', 'lamp'], ['price', 'between', '1..']] })
})

test('the focus comes back when what opened it has gone', async ({ page, problems }) => {
  problems.allowConsole(/422/)
  const emptied = async () => {
    await condition(page, 1).getByRole('button', { name: 'Remove condition 1' }).click()
    await apply(page).click()
    await expect(builder(page)).toHaveCount(0)
    await expect(count(page)).toContainText('of 128')
    await expect(filtersButton(page)).toBeFocused()
  }
  await open(page, `/products${asking({ all: [['name', 'contains', 'linen']] })}`)
  await chip(page).click()
  await emptied()

  await page.goto(`${process.env.E2E_OPEN_URL}/admin/products${asking({ all: [['colour', 'is', 'red']] })}`)
  await page.getByRole('button', { name: 'Change it' }).click()
  await emptied()
})

test('a picked record keeps its name until the list is left', async ({ page }) => {
  await open(page)
  await build(page)
  await field(page, 1).selectOption('Category')
  await condition(page, 1).getByRole('combobox', { name: 'Choose Category' }).click()
  await settled(page)
  await page.getByRole('option', { name: 'Kitchen' }).click()
  const kitchen = condition(page, 1).getByRole('checkbox', { name: 'Kitchen' })
  await expect(kitchen).toBeChecked()
  // The first closes the list of choices, if it still is open.
  await condition(page, 1).getByRole('checkbox').first().focus()
  await page.keyboard.press('Escape')
  await expect(builder(page)).toHaveCount(0)

  await build(page)
  await expect(kitchen).toBeChecked()
  await apply(page).click()
  await expect(count(page)).toContainText('1–16 of 16')
})

test('it stops at three levels and twenty conditions, and says why', async ({ page }) => {
  await open(page)
  await build(page)
  const addGroup = (name: string) => group(page, name).getByRole('button', { name: 'Add group' }).last()

  await addGroup('Group 1').click()
  await addGroup('Group 2, inside group 1').click()
  const third = group(page, 'Group 3, inside group 2')
  await expect(third.getByRole('button', { name: 'Add group' })).toBeDisabled()
  await expect(third.getByRole('button', { name: 'Add group' })).toHaveAccessibleDescription('Groups go 3 levels deep at most.')

  const add = third.getByRole('button', { name: 'Add condition' })
  for (let conditions = 3; conditions < 20; conditions++) {
    await add.click()
  }
  await expect(add).toBeDisabled()
  await expect(add).toHaveAccessibleDescription('You can have up to 20 conditions.')

  await third.getByRole('button', { name: 'Remove group 3' }).click()
  await expect(third).toHaveCount(0)
})

test('a view whose field is gone says so', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/422/)
  await open(page, '/products', ownServer)
  const saved = await page.request.post(`${ownServer}/admin/api/v1/resources/products/views`, {
    data: { name: 'Old', query: `where=${encodeURIComponent('{"all":[["colour","is","red"]]}')}` },
    headers: { 'Sec-Fetch-Site': 'same-origin' },
  })
  expect(saved.status()).toBe(201)
  await page.reload()

  await page.locator('button[data-views]').click()
  await page.getByRole('menuitemradio', { name: 'Old' }).click()

  const message = page.getByRole('alert').filter({ hasText: 'This advanced filter can\'t be applied. Change it or clear it.' })
  await expect(message).toBeVisible()
  await expect(page.getByRole('table')).toHaveCount(0)
  await expect(page.getByRole('searchbox', { name: 'Search' })).toBeEnabled()
  await expectAccessible(page)
  await shot(page, 'builder', 'refused')

  await message.getByRole('button', { name: 'Change it' }).click()
  await expect(condition(page, 1)).toContainText('Field no longer available')
  await expect(condition(page, 1).getByRole('combobox')).toHaveCount(0)
  await apply(page).click()
  await expect(builder(page)).toBeVisible()
  await page.keyboard.press('Escape')

  await message.getByRole('button', { name: 'Clear advanced filter' }).click()
  await expect(count(page)).toContainText('of 128')
  expect(where(page)).toBeNull()
})

test('all that match an advanced filter are deleted, and nothing else', async ({ page, ownServer }) => {
  const stocked = async (query: string) => {
    const response = await page.request.get(`${ownServer}/admin/api/v1/resources/products/matching${query}`)

    return ((await response.json()) as { count: number }).count
  }
  const low = asking({ all: [['stock', 'between', '..69']] })
  await open(page, `/products${low}`, ownServer)
  await expect(rows(page)).toHaveCount(25)
  const matching = await stocked(low)
  expect(matching).toBeGreaterThan(25)

  await page.getByRole('checkbox', { name: 'Select all on this page' }).check()
  const bar = page.getByRole('region', { name: 'Selection' })
  await bar.getByRole('button', { name: `Select all ${matching}` }).click()
  await bar.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Move to trash' }).click()

  await expect.poll(() => stocked(low)).toBe(0)
  expect(await stocked('')).toBe(128 - matching)
})

test('an export holds the same rows', async ({ page }) => {
  await open(page, `/products${asking(linen)}`)
  await shows(page, found)

  await page.getByRole('main').getByRole('button', { name: 'Export', exact: true }).first().click()
  const arrived = page.waitForEvent('download')
  await page.getByRole('menuitem', { name: 'CSV', exact: true }).click()
  const text = await readFile(await (await arrived).path(), 'utf8')
  const lines = text.trimEnd().split('\r\n').slice(1)

  expect(lines.map((line) => line.split(',')[0]).sort()).toEqual(found)
})

test('built with the keyboard alone', async ({ page }) => {
  await open(page)
  await expect(rows(page).first()).toBeVisible()
  await filtersButton(page).focus()
  await page.keyboard.press('Enter')
  const advanced = page.getByRole('dialog', { name: 'Filters' }).getByRole('button', { name: 'Advanced filter' })
  await expect(advanced).toBeVisible()
  await advanced.focus()
  await page.keyboard.press('Enter')

  await expect(field(page, 1)).toBeFocused()
  await page.keyboard.type('Name')
  await expect(field(page, 1)).toHaveValue('name')
  await page.keyboard.press('Tab')
  await expect(comparison(page, 1)).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(value(page, 1)).toBeFocused()
  await page.keyboard.type('linen')
  await page.keyboard.press('Enter')

  await expect(builder(page)).toHaveCount(0)
  await expect(rows(page)).toHaveCount(4)
  await expect(filtersButton(page)).toBeFocused()
})

test('it fits a narrow phone, in both themes', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 640 })
  await open(page, `/products${asking(linen)}`)
  await chip(page).click()
  await expect(builder(page)).toBeVisible()
  await settled(page)

  const overflow = await builder(page).evaluate((dialog) =>
    [dialog, ...dialog.querySelectorAll('*')].some((one) => one.getBoundingClientRect().right > window.innerWidth + 1),
  )
  expect(overflow).toBe(false)
  await expectAccessible(page)
  await shot(page, 'builder', 'narrow')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expectAccessible(page)
})
