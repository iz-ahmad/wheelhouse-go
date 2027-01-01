import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

// Category 1 is Kitchen, with 16 products.
const kitchen = '/admin/categories/1'

const table = (page: Page) => page.getByRole('table', { name: 'Products', exact: true })
const region = (page: Page) => page.getByRole('region', { name: 'Products', exact: true })
const rows = (page: Page) => table(page).locator('tbody').getByRole('row')
const search = (page: Page) => page.getByRole('searchbox', { name: 'Search', exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const pages = (page: Page) => page.getByRole('navigation', { name: 'Pagination' })
const range = (page: Page, text: string, options?: { exact: boolean }) => pages(page).getByText(text, options)
const at = (page: Page) => {
  const url = new URL(page.url())

  return url.pathname + url.search
}

async function open(page: Page, server = '', path = kitchen) {
  await signIn(page, 'admin', server || undefined)
  await page.goto(server + path)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

test('a category lists only its products, without the category column', async ({ page }) => {
  await open(page)

  await expect(page.getByRole('heading', { level: 2, name: 'Products', exact: true })).toBeVisible()
  await expect(rows(page)).toHaveCount(10)
  await expect(range(page, '1–10 of 16', { exact: true })).toBeVisible()
  await expect(table(page).getByRole('columnheader', { name: 'Name', exact: true })).toBeVisible()
  await expect(table(page).getByRole('columnheader', { name: 'Category', exact: true })).toHaveCount(0)
  await expect(table(page).getByRole('checkbox')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'relations', 'table')
})

test('the place in a table stays in the address', async ({ page }) => {
  await open(page)

  await button(page, 'Next').click()
  await expect(rows(page)).toHaveCount(6)
  expect(at(page)).toBe(`${kitchen}?page=2`)
  await page.reload()
  await expect(rows(page)).toHaveCount(6)
  await page.goBack()
  await expect(rows(page)).toHaveCount(10)
  expect(at(page)).toBe(kitchen)

  await table(page).getByRole('button', { name: 'Name', exact: true }).click()
  await expect(table(page).getByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'ascending')
  await expect(rows(page).first()).toContainText('Bread tin')
  expect(at(page)).toBe(`${kitchen}?sort=name`)

  await search(page).fill('press')
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).first()).toContainText('French press')
  expect(at(page)).toBe(`${kitchen}?sort=name&q=press`)
  await page.reload()
  await expect(search(page)).toHaveValue('press')
  await expect(rows(page)).toHaveCount(1)

  // A product of another category.
  await search(page).fill('Jute rug')
  await expect(page.getByRole('heading', { name: 'Nothing in Products matches “Jute rug”' })).toBeVisible()
  await button(page, 'Clear search').last().click()
  await expect(rows(page)).toHaveCount(10)
})

test('what is typed into the record stays while its table is used', async ({ page }) => {
  await open(page)
  const name = page.getByRole('textbox', { name: 'Name (required)', exact: true })

  await name.fill('Kitchen and dining')
  await button(page, 'Next').click()
  await expect(rows(page)).toHaveCount(6)

  await expect(name).toHaveValue('Kitchen and dining')
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await search(page).fill('press')
  await expect(rows(page)).toHaveCount(1)
  await page.goBack()
  await expect(rows(page)).toHaveCount(10)
  await expect(name).toHaveValue('Kitchen and dining')
  await expect(page.getByRole('alertdialog')).toHaveCount(0)

  // Leaving the record still asks.
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Categories' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Stay' }).click()
  await expect(name).toHaveValue('Kitchen and dining')
  await name.fill('Kitchen')
})

test('a row opens its record', async ({ page }) => {
  await open(page, '', `${kitchen}?q=press`)

  await table(page).getByRole('link', { name: 'French press', exact: true }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'French press' })).toBeFocused()
  expect(at(page)).toMatch(/^\/admin\/products\/\d+$/)
  await expect(page.getByRole('table')).toHaveCount(0)
  await page.goBack()
  await expect(rows(page)).toHaveCount(1)
  expect(at(page)).toBe(`${kitchen}?q=press`)
})

test('a row is deleted from the table, which keeps the focus', async ({ page, ownServer }) => {
  await open(page, ownServer, `${kitchen}?sort=name`)

  await button(page, 'Actions for Bread tin').click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Move to trash' }).click()

  await expect(table(page).getByRole('link', { name: 'Bread tin' })).toHaveCount(0)
  await expect(range(page, '1–10 of 15', { exact: true })).toBeVisible()
  await expect(region(page)).toBeFocused()
})

test('a table is used with the keyboard', async ({ page }) => {
  await open(page)
  await expect(rows(page)).toHaveCount(10)

  await table(page).getByRole('button', { name: 'Name', exact: true }).focus()
  await page.keyboard.press('Enter')
  await expect(rows(page).first()).toContainText('Bread tin')
  await button(page, 'Next').focus()
  await page.keyboard.press('Enter')
  await expect(rows(page)).toHaveCount(6)
  await expect(button(page, 'Next')).toBeFocused()
})

test('a table with nothing in it says so', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  const made = await page.request.post(`${ownServer}/admin/api/v1/resources/categories/records`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { name: 'Empty shelf', slug: 'empty-shelf' },
  })
  expect(made.status()).toBe(201)

  await page.goto(`${ownServer}/admin/categories/${((await made.json()) as { key: string }).key}`)

  await expect(page.getByRole('heading', { name: 'No products yet' })).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'relations', 'empty')
})

test('a table that couldn’t load says so and tries again', async ({ page, problems }) => {
  problems.allowConsole(/500/)
  await page.route('**/resources/products/records?**', (route) => route.fulfill({ status: 500, json: { message: 'Server Error' } }))
  await open(page)

  await expect(page.getByRole('alert')).toContainText('This list couldn’t load.')
  await page.unroute('**/resources/products/records?**')
  await button(page, 'Retry').click()
  await expect(rows(page)).toHaveCount(10)
})

// The sample has no record with two tables, so the answers are given a second.
async function secondTable(page: Page) {
  await page.route('**/resources/categories', async (route) => {
    const response = await route.fetch()
    const resource = (await response.json()) as { tables: { name: string; label: string }[] }
    resource.tables.push({ ...resource.tables[0]!, name: 'again', label: 'Again' })
    await route.fulfill({ response, json: resource })
  })
  await page.route('**/resources/products/records?**', (route) => route.continue({ url: route.request().url().replace('again', 'products') }))
}

test('more than one table shows as tabs', async ({ page }) => {
  await secondTable(page)
  await open(page, '', `${kitchen}?page=2`)
  const tabs = page.getByRole('navigation', { name: 'Related records' })

  await expect(tabs.getByRole('link', { name: 'Products' })).toHaveAttribute('aria-current', 'page')
  await expect(rows(page)).toHaveCount(6)
  await tabs.getByRole('link', { name: 'Again' }).click()

  expect(at(page)).toBe(`${kitchen}?table=again`)
  await expect(page.getByRole('table', { name: 'Again' }).locator('tbody').getByRole('row')).toHaveCount(10)
  await expectAccessible(page)
  await shot(page, 'relations', 'tabs')
})

// Product 41 is the French press.
const dialog = (page: Page) => page.getByRole('alertdialog', { name: /^(New product|Edit .*)$/ })
const field = (page: Page, name: string) => dialog(page).getByRole('textbox', { name, exact: true })
const newProduct = (page: Page) => button(page, 'New product')
const inDialog = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true })

test('a product is made from its category, which is filled in', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  await newProduct(page).click()

  await expect(dialog(page)).toBeVisible()
  await expect(field(page, 'Name (required)')).toBeFocused()
  await expect(dialog(page).getByText('Category', { exact: true })).toHaveCount(0)
  await field(page, 'Description').fill('Boils in a minute.')
  await inDialog(page, 'Create').click()

  await expect(field(page, 'Name (required)')).toBeFocused()
  await expect(field(page, 'Name (required)')).toHaveAttribute('aria-invalid', 'true')
  await expect(field(page, 'Description')).toHaveValue('Boils in a minute.')
  await expectAccessible(page)
  await shot(page, 'relations', 'new')

  await field(page, 'Name (required)').fill('Milk frother')
  await inDialog(page, 'Create').click()

  await expect(dialog(page)).toHaveCount(0)
  await expect(newProduct(page)).toBeFocused()
  await expect(range(page, '1–10 of 17', { exact: true })).toBeVisible()
  await search(page).fill('frother')
  await expect(table(page).getByRole('link', { name: 'Milk frother' })).toBeVisible()
})

test('creating another keeps the dialog open, and a clean one closes unasked', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await newProduct(page).click()
  await field(page, 'Name (required)').fill('Whisk')

  await inDialog(page, 'Create & create another').click()

  await expect(field(page, 'Name (required)')).toHaveValue('')
  await expect(field(page, 'Name (required)')).toBeFocused()
  await inDialog(page, 'Cancel').click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(range(page, '1–10 of 17', { exact: true })).toBeVisible()
})

test('closing a dialog with typed input asks first', async ({ page }) => {
  await open(page)
  await newProduct(page).click()
  await field(page, 'Name (required)').fill('Ladle')
  const question = page.getByRole('alertdialog', { name: 'Close without saving?' })

  await page.keyboard.press('Escape')
  await expectAccessible(page)
  await shot(page, 'relations', 'close')
  await question.getByRole('button', { name: 'Keep editing' }).click()
  await expect(field(page, 'Name (required)')).toHaveValue('Ladle')

  await inDialog(page, 'Cancel').click()
  await question.getByRole('button', { name: 'Close' }).click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(newProduct(page)).toBeFocused()
})

test('Back between a table’s pages keeps the dialog', async ({ page }) => {
  await open(page)
  await button(page, 'Next').click()
  await expect(rows(page)).toHaveCount(6)
  await newProduct(page).click()
  await field(page, 'Name (required)').fill('Ladle')

  await page.goBack()

  await expect(page.getByRole('alertdialog', { name: 'Leave without saving?' })).toHaveCount(0)
  await expect(field(page, 'Name (required)')).toHaveValue('Ladle')
})

test('a row is edited in a dialog', async ({ page, ownServer }) => {
  await open(page, ownServer, `${kitchen}?q=press`)
  await button(page, 'Actions for French press').click()
  await expect(page.getByRole('menuitem', { name: 'Edit' })).toBeVisible()
  await shot(page, 'relations', 'row_menu')
  await page.getByRole('menuitem', { name: 'Edit' }).click()

  await expect(page.getByRole('alertdialog', { name: 'Edit French press' })).toBeVisible()
  await expect(field(page, 'Name (required)')).toHaveValue('French press')
  await expectAccessible(page)
  await shot(page, 'relations', 'edit')
  await field(page, 'Name (required)').fill('French press, large press')
  await inDialog(page, 'Save').click()

  await expect(dialog(page)).toHaveCount(0)
  await expect(rows(page).first()).toContainText('French press, large press')
  await expect(button(page, 'Actions for French press, large press')).toBeFocused()
})

test('a save over someone else’s change shows both', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 409/)
  await open(page, ownServer, `${kitchen}?q=press`)
  await button(page, 'Actions for French press').click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  await field(page, 'Name (required)').fill('Mine')
  const record = `${ownServer}/admin/api/v1/resources/products/records/41`
  const read = (await (await page.request.get(record)).json()) as { values: Record<string, { value: string | null }>; version: string }
  const values = Object.fromEntries(Object.entries(read.values).map(([name, input]) => [name, input.value]))
  const theirs = await page.request.put(record, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { ...values, name: 'Theirs', _version: read.version },
  })
  expect(theirs.status()).toBe(200)
  await inDialog(page, 'Save').click()

  await expect(page.getByRole('alertdialog', { name: 'Someone else changed this record' })).toBeVisible()
})

test('an ended session keeps what is typed in the dialog', async ({ page, context, ownServer, problems }) => {
  problems.allowConsole(/status of 4(01|19)/)
  await open(page, ownServer)
  await newProduct(page).click()
  await field(page, 'Name (required)').fill('Ladle')
  await context.clearCookies()

  await inDialog(page, 'Create').click()

  const ended = page.getByRole('dialog', { name: 'Your session ended' })
  await expect(ended).toBeVisible()
  await signIn(page, 'admin', ownServer)
  await ended.getByRole('button', { name: 'Continue' }).click()

  await expect(ended).toHaveCount(0)
  await expect(field(page, 'Name (required)')).toHaveValue('Ladle')
  await inDialog(page, 'Create').click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(range(page, '1–10 of 17', { exact: true })).toBeVisible()
})

// The sample has no relationship that holds one record, so the answer says so.
test('a table that holds one record offers another only once it is empty', async ({ page }) => {
  await page.route('**/resources/categories', async (route) => {
    const response = await route.fetch()
    const resource = (await response.json()) as { tables: { one: boolean }[] }
    resource.tables[0]!.one = true
    await route.fulfill({ response, json: resource })
  })
  await open(page)
  await expect(rows(page)).toHaveCount(10)
  await expect(newProduct(page)).toHaveCount(0)

  await page.route('**/resources/products/records?**', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), data: [], total: 0, has_more: false } })
  })
  await page.reload()

  await expect(newProduct(page)).toBeVisible()
})

test('Back to another table keeps an action’s dialog and what is typed in it', async ({ page }) => {
  await secondTable(page)
  await open(page)
  await page.getByRole('navigation', { name: 'Related records' }).getByRole('link', { name: 'Again' }).click()
  await page.getByRole('table', { name: 'Again' }).getByRole('button', { name: /^Actions for/ }).first().click()
  await page.getByRole('menuitem', { name: 'Restock' }).click()
  const arrived = page.getByRole('alertdialog').getByRole('textbox', { name: /^How many arrived/ })
  await arrived.fill('42')

  await page.goBack()

  await expect.poll(() => at(page)).toBe(kitchen)
  await expect(arrived).toHaveValue('42')
})

test('a dialog stays while its save is on the way', async ({ page }) => {
  let answer = () => {}
  const held = new Promise<void>((resolve) => {
    answer = resolve
  })
  await page.route('**/resources/products/records?**', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    await held
    await route.fulfill({ status: 201, json: { key: '999' } })
  })
  await open(page)
  await newProduct(page).click()
  await field(page, 'Name (required)').fill('Ladle')
  await inDialog(page, 'Create').click()

  await page.keyboard.press('Escape')
  await inDialog(page, 'Cancel').click()

  await expect(page.getByRole('alertdialog', { name: 'Close without saving?' })).toHaveCount(0)
  await expect(field(page, 'Name (required)')).toHaveValue('Ladle')
  answer()
  await expect(dialog(page)).toHaveCount(0)
})

// The sample has no field that depends on the parent, so the form is given one.
async function describesKitchenOnly(page: Page) {
  await page.route('**/resources/products/form', async (route) => {
    const response = await route.fetch()
    const form = (await response.json()) as { fields: { name: string }[] }
    form.fields = form.fields.map((one) =>
      one.name === 'description' ? { ...one, visible_when: { op: 'eq', field: 'category', values: ['1'] } } : one,
    )
    await route.fulfill({ response, json: form })
  })
}

test('a new record’s conditions read the parent it is made under', async ({ page, ownServer }) => {
  await describesKitchenOnly(page)
  await open(page, ownServer)
  await newProduct(page).click()

  await expect(field(page, 'Name (required)')).toBeVisible()
  await expect(field(page, 'Description')).toBeVisible()
  await field(page, 'Name (required)').fill('Ladle')
  await inDialog(page, 'Create & create another').click()
  await expect(field(page, 'Name (required)')).toHaveValue('')
  await expect(field(page, 'Description')).toBeVisible()
})

test('a draft from elsewhere doesn’t bring another parent into the dialog', async ({ page, ownServer }) => {
  await describesKitchenOnly(page)
  await open(page, ownServer, '/admin/products/new')
  await page.getByRole('combobox', { name: /^Category/ }).click()
  await page.getByRole('option', { name: 'Living room', exact: true }).click()
  await page.getByRole('textbox', { name: /^Name/ }).fill('Doormat')
  await expect(page.getByText('Draft saved')).toBeVisible()
  page.once('dialog', (asked) => void asked.accept())
  await page.goto(ownServer + kitchen)

  await newProduct(page).click()
  await dialog(page).getByRole('button', { name: 'Restore' }).click()

  await expect(field(page, 'Name (required)')).toHaveValue('Doormat')
  await expect(field(page, 'Description')).toBeVisible()
})

test('a column of related records names them, once asked for', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/customers')
  const customers = page.getByRole('table', { name: 'Customers', exact: true })
  await expect(customers.getByRole('columnheader', { name: 'Notes' })).toHaveCount(0)

  await page.getByRole('button', { name: 'Columns' }).click()
  await page.getByRole('dialog', { name: 'Columns' }).getByRole('checkbox', { name: 'Notes', exact: true }).check()
  await page.keyboard.press('Escape')

  await expect(customers.getByRole('row', { name: /Amélie Laurent/ })).toContainText('Wants gift wrap, Pays by invoice')
  await expectAccessible(page)
  // The accessibility check leaves the page scrolled.
  await page.evaluate(() => window.scrollTo(0, 0))
  await shot(page, 'relations', 'column')
})
