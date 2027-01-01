import type { Locator, Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const button = (scope: Page | Locator, name: string) => scope.getByRole('button', { name, exact: true })
const picker = (scope: Page | Locator, name: string) => scope.getByRole('combobox', { name: new RegExp(`^${name}\\b`) })
const search = (page: Page, name: string) => page.getByRole('combobox', { name: `Search ${name}`, exact: true })
const dialog = (page: Page, name: string | RegExp) => page.getByRole('alertdialog', { name })
const options = (page: Page, name: string) => page.getByRole('dialog', { name, exact: true }).getByRole('option')
const chips = (page: Page) => page.getByRole('list', { name: 'Tags', exact: true }).getByRole('listitem')
const name = (scope: Page | Locator) => scope.getByRole('textbox', { name: 'Name (required)', exact: true })
const products = (page: Page) => page.getByRole('table', { name: 'Products', exact: true })

// Product 1 has the tags Bestseller and Handmade.
async function open(page: Page, server: string, path = '/admin/products/1/edit', who: 'admin' | 'support' = 'admin') {
  await signIn(page, who, server)
  await page.goto(server + path)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)

test('a category made from the product’s picker is picked, and the rest of the form stays', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await name(page).fill('Renamed skillet')

  await picker(page, 'Category').click()
  await button(page, 'New category').click()
  const made = dialog(page, 'New category')
  await expect(name(made)).toBeFocused()
  await expect(button(made, 'Create & create another')).toHaveCount(0)
  await name(made).fill('Cookware')
  await made.getByRole('textbox', { name: 'Slug (required)', exact: true }).fill('cookware')
  await expectAccessible(page)
  await shot(page, 'links', 'new_category')
  await button(made, 'Create').click()

  await expect(made).toHaveCount(0)
  await expect(picker(page, 'Category')).toContainText('Cookware')
  await expect(picker(page, 'Category')).toBeFocused()
  await expect(name(page)).toHaveValue('Renamed skillet')
  // The dialog's form saved itself, not the one under it.
  expect(new URL(page.url()).pathname).toBe('/admin/products/1/edit')
  await button(page, 'Save').click()
  await expect(page.getByText('Changes saved.')).toBeVisible()
  await page.reload()
  await expect(picker(page, 'Category')).toContainText('Cookware')
})

test('tags are picked and removed with the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await expect(chips(page)).toHaveText(['Bestseller', 'Handmade'])

  await picker(page, 'Tags').focus()
  await page.keyboard.press('Enter')
  await expect(search(page, 'Tags')).toBeFocused()
  await expect(page.getByRole('option', { name: 'Bestseller' })).toHaveAttribute('aria-selected', 'true')
  await search(page, 'Tags').fill('Sale')
  await expect(options(page, 'Tags')).toHaveCount(1)
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  // The list stays for the next one.
  await expect(search(page, 'Tags')).toBeVisible()
  await expectAccessible(page, '[role="dialog"][aria-label="Tags"]')
  await shot(page, 'links', 'tag_picker')
  await page.keyboard.press('Escape')
  await expect(chips(page)).toHaveText(['Bestseller', 'Handmade', 'Sale'])

  await button(page, 'Remove Bestseller').focus()
  await page.keyboard.press('Enter')
  await expect(chips(page)).toHaveText(['Handmade', 'Sale'])
  await expect(button(page, 'Remove Handmade')).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'links', 'tags')
  expect(await fits(page)).toBe(true)

  await button(page, 'Save').click()
  await expect(page.getByText('Changes saved.')).toBeVisible()
  await page.reload()
  await expect(chips(page)).toHaveText(['Handmade', 'Sale'])

  for (const tag of ['Handmade', 'Sale']) await button(page, `Remove ${tag}`).click()
  await expect(picker(page, 'Tags')).toBeFocused()
  await button(page, 'Save').click()
  await expect(page.getByText('Changes saved.')).toBeVisible()
  await page.reload()
  await expect(picker(page, 'Tags')).toBeVisible()
  await expect(chips(page)).toHaveCount(0)
})

test('only someone who may make a tag is offered a new one', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/products/1/edit', 'support')
  await picker(page, 'Tags').click()
  await expect(page.getByRole('option', { name: 'Sale' })).toBeVisible()
  // The category's picker offers one, so the button has had time to arrive.
  await page.keyboard.press('Escape')
  await picker(page, 'Category').click()
  await expect(button(page, 'New category')).toBeVisible()
  await page.keyboard.press('Escape')
  await picker(page, 'Tags').click()
  await expect(page.getByRole('option', { name: 'Sale' })).toBeVisible()
  await expect(button(page, 'New tag')).toHaveCount(0)

  await open(page, ownServer)
  await picker(page, 'Tags').click()
  await button(page, 'New tag').click()
  const made = dialog(page, 'New tag')
  await name(made).fill('Limited')
  await button(made, 'Create').click()
  await expect(chips(page)).toHaveText(['Bestseller', 'Handmade', 'Limited'])
  await expect(picker(page, 'Tags')).toBeFocused()
})

test('picked tags come back with a draft', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await picker(page, 'Tags').click()
  await page.getByRole('option', { name: 'Sale' }).click()
  await page.keyboard.press('Escape')
  await expect(page.getByText('Draft saved')).toBeVisible()

  await page.reload()
  await page.getByRole('region', { name: /^Unsaved changes from/ }).getByRole('button', { name: 'Restore' }).click()
  await expect(chips(page)).toHaveText(['Bestseller', 'Handmade', 'Sale'])
})

test('tags changed by someone else are shown by name before saving over them', async ({ page, ownServer, problems }) => {
  // The save of what someone else changed is refused.
  problems.allowConsole(/status of 409/)
  await open(page, ownServer)
  await button(page, 'Remove Handmade').click()
  const path = `${ownServer}/admin/api/v1/resources/products/records/1`
  const read = await (await page.request.get(path)).json()
  const values = Object.fromEntries(Object.entries<{ value: string | null }>(read.values).map(([input, held]) => [input, held.value]))
  const other = await page.request.put(path, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { ...values, _version: read.version, tags: ['2'] },
  })
  expect(other.status()).toBe(200)

  await button(page, 'Save').click()
  const asked = dialog(page, 'Someone else changed this record')
  await expect(asked).toContainText('Bestseller')
  await expect(asked).toContainText('Gift idea')
  await expectAccessible(page)
})

test('a supplier’s products are attached with a price, changed and detached', async ({ page, ownServer, problems }) => {
  // The attach without a price is refused.
  problems.allowConsole(/status of 422/)
  await signIn(page, 'admin', ownServer)
  const created = await page.request.post(`${ownServer}/admin/api/v1/resources/suppliers/records`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { name: 'Acme', contact_email: 'sales@acme.example', country: 'NL', active: 'true' },
  })
  expect(created.status()).toBe(201)
  await page.goto(`${ownServer}/admin/suppliers/1`)
  await expect(page.getByRole('heading', { name: 'No products yet', exact: true })).toBeVisible()
  await expect(button(page, 'New product')).toHaveCount(0)

  await button(page, 'Attach products').click()
  const attach = dialog(page, 'Attach products')
  await expect(picker(attach, 'Products')).toBeFocused()
  await button(attach, 'Attach').click()
  await expect(attach.getByText('Choose at least one record.').first()).toBeVisible()

  await picker(attach, 'Products').click()
  await search(page, 'Products').fill('skillet')
  await page.getByRole('option', { name: 'Cast iron skillet' }).click()
  await page.keyboard.press('Escape')
  await expect(attach.getByRole('list', { name: 'Products', exact: true }).getByRole('listitem')).toHaveText(['Cast iron skillet'])
  await button(attach, 'Attach').click()
  const price = attach.getByRole('textbox', { name: 'Supply price (required)', exact: true })
  await expect(price).toHaveAttribute('aria-invalid', 'true')
  await expectAccessible(page)
  await shot(page, 'links', 'attach_invalid')

  await price.fill('12.50')
  await attach.getByRole('textbox', { name: 'Note', exact: true }).fill('By the dozen')
  await shot(page, 'links', 'attach')
  await button(attach, 'Attach').click()
  await expect(attach).toHaveCount(0)
  await expect(page.getByText('Attached.')).toBeVisible()
  const row = products(page).locator('tbody').getByRole('row')
  await expect(row).toHaveCount(1)
  await expect(row).toContainText('By the dozen')
  await expect(row).toContainText('12.5')
  await expectAccessible(page)
  await shot(page, 'links', 'linked')
  expect(await fits(page)).toBe(true)

  await button(page, 'Actions for Cast iron skillet').click()
  await page.getByRole('menuitem', { name: 'Edit link' }).click()
  const edit = dialog(page, 'Edit the link to Cast iron skillet')
  const held = edit.getByRole('textbox', { name: 'Supply price (required)', exact: true })
  await expect(held).toHaveValue('12.5')
  await held.fill('15')
  await shot(page, 'links', 'edit_link')
  await button(edit, 'Save').click()
  await expect(edit).toHaveCount(0)
  await expect(row).toContainText('15')

  await button(page, 'Actions for Cast iron skillet').click()
  await page.getByRole('menuitem', { name: 'Detach' }).click()
  const asked = dialog(page, 'Detach Cast iron skillet?')
  await expect(button(asked, 'Cancel')).toBeFocused()
  await shot(page, 'links', 'detach')
  await button(asked, 'Detach').click()
  await expect(asked).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'No products yet', exact: true })).toBeVisible()
})

test('attaching doesn’t read the parent again under a form with changes', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  await page.request.post(`${ownServer}/admin/api/v1/resources/suppliers/records`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { name: 'Acme', contact_email: 'sales@acme.example', country: 'NL', active: 'true' },
  })
  await page.goto(`${ownServer}/admin/suppliers/1`)
  await name(page).fill('Acme Trading')
  const reads: string[] = []
  page.on('request', (request) => {
    if (request.method() === 'GET' && new URL(request.url()).pathname.endsWith('/suppliers/records/1')) reads.push(request.url())
  })

  await button(page, 'Attach products').click()
  const attach = dialog(page, 'Attach products')
  await picker(attach, 'Products').click()
  await page.getByRole('option').first().click()
  await page.keyboard.press('Escape')
  await attach.getByRole('textbox', { name: 'Supply price (required)', exact: true }).fill('3')
  await button(attach, 'Attach').click()
  await expect(products(page).locator('tbody').getByRole('row')).toHaveCount(1)

  expect(reads).toEqual([])
  await expect(name(page)).toHaveValue('Acme Trading')
})

test('closing a filled attach dialog asks first', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  await page.request.post(`${ownServer}/admin/api/v1/resources/suppliers/records`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { name: 'Acme', contact_email: 'sales@acme.example', country: 'NL', active: 'true' },
  })
  await page.goto(`${ownServer}/admin/suppliers/1`)
  await button(page, 'Attach products').click()
  const attach = dialog(page, 'Attach products')
  await attach.getByRole('textbox', { name: 'Note', exact: true }).fill('Later')
  await page.keyboard.press('Escape')
  await button(dialog(page, 'Close without saving?'), 'Keep editing').click()
  await expect(attach.getByRole('textbox', { name: 'Note', exact: true })).toHaveValue('Later')
  await button(attach, 'Cancel').click()
  await button(dialog(page, 'Close without saving?'), 'Close').click()
  await expect(attach).toHaveCount(0)
  await expect(button(page, 'Attach products')).toBeFocused()
})

test('someone who may not change the parent is offered no link changes', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  await page.request.post(`${ownServer}/admin/api/v1/resources/suppliers/records`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { name: 'Acme', contact_email: 'sales@acme.example', country: 'NL', active: 'true' },
  })
  // Suppliers are the admin's alone, so the parent's answer is changed here.
  await page.route('**/api/v1/resources/suppliers/records/1', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), can_update: false } })
  })
  await page.goto(`${ownServer}/admin/suppliers/1`)
  await expect(page.getByRole('heading', { name: 'No products yet', exact: true })).toBeVisible()
  await expect(button(page, 'Attach products')).toHaveCount(0)
})

test('a list too long to change here says so, and a save leaves it alone', async ({ page, ownServer }) => {
  // More than a hundred links can't be seeded in passing, so the record's answer says there are.
  await page.route('**/api/v1/resources/products/records/1', async (route) => {
    if (route.request().method() !== 'GET') return route.continue()
    const response = await route.fetch()
    const record = await response.json()
    record.values.tags = { ...record.values.tags, over: true }
    await route.fulfill({ response, json: record })
  })
  await open(page, ownServer)
  await expect(page.getByText('Too many to change here.')).toBeVisible()
  await expect(page.getByText('Bestseller, Handmade, …')).toBeVisible()
  await expect(picker(page, 'Tags')).toHaveCount(0)

  await name(page).fill('Renamed skillet')
  const sent = page.waitForRequest((request) => request.method() === 'PUT' && !request.headers()['precognition'])
  await button(page, 'Save').click()
  expect((await sent).postDataJSON()).not.toHaveProperty('tags')
  await expectAccessible(page)
})

// Acme with one linked product, and its dialog for that link open.
async function openLink(page: Page, server: string) {
  const api = `${server}/admin/api/v1/resources/suppliers/records`
  const headers = { 'Sec-Fetch-Site': 'same-origin' }
  await signIn(page, 'admin', server)
  await page.request.post(api, { headers, data: { name: 'Acme', contact_email: 'sales@acme.example', country: 'NL', active: 'true' } })
  await page.request.post(`${api}/1/relations/products/attach`, { headers, data: { keys: ['1'], values: { price: '12.5', note: 'First' } } })
  await page.goto(`${server}/admin/suppliers/1`)
  await button(page, 'Actions for Cast iron skillet').click()
  await page.getByRole('menuitem', { name: 'Edit link' }).click()
  const edit = dialog(page, 'Edit the link to Cast iron skillet')
  const write = (values: object) => page.request.patch(`${api}/1/relations/products/links/1`, { headers, data: { values } })

  return { edit, write }
}

test('saving a link keeps what someone else changed in the meantime', async ({ page, ownServer }) => {
  const { edit, write } = await openLink(page, ownServer)
  const price = edit.getByRole('textbox', { name: 'Supply price (required)', exact: true })
  await expect(price).toHaveValue('12.5')

  expect((await write({ note: 'Changed elsewhere' })).status()).toBe(204)
  await price.fill('15')
  await button(edit, 'Save').click()

  await expect(edit).toHaveCount(0)
  const row = products(page).locator('tbody').getByRole('row')
  await expect(row).toContainText('15')
  await expect(row).toContainText('Changed elsewhere')
})

// The sample's join row has no such fields, so the answer is given them.
test('a link’s field that can’t be edited shows what is stored', async ({ page, ownServer }) => {
  await page.route('**/resources/suppliers', async (route) => {
    const response = await route.fetch()
    const resource = (await response.json()) as { tables: { pivot_form: { fields: { name: string; read_only: boolean; only_on_create: boolean }[] } }[] }
    for (const field of resource.tables[0]!.pivot_form.fields) {
      if (field.name === 'price') field.only_on_create = true
      if (field.name === 'note') field.read_only = true
    }
    await route.fulfill({ response, json: resource })
  })
  const { edit } = await openLink(page, ownServer)

  await expect(edit.getByRole('definition')).toHaveText(['12.5', 'First'])
  await expect(edit.getByRole('textbox')).toHaveCount(0)
  await expectAccessible(page)
})
