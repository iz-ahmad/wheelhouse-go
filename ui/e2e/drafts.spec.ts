import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const name = (page: Page) => page.getByRole('textbox', { name: /^Name/ })
const button = (page: Page, label: string) => page.getByRole('button', { name: label, exact: true })
const kept = (page: Page) => page.getByText('Draft saved')
const offer = (page: Page) => page.getByRole('region', { name: /^Unsaved changes from/ })
const stored = (page: Page) => page.evaluate(() => Object.keys(localStorage).filter((key) => key.startsWith('wheelhouse:draft:')))

async function open(page: Page, server: string, path = '/products/1/edit') {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
  await expect(name(page)).toBeVisible()
}

// Leaving a changed form asks the browser to check; these tests go anyway.
const reload = async (page: Page) => {
  page.once('dialog', (dialog) => void dialog.accept())
  await page.reload()
  await expect(name(page)).toBeVisible()
}

async function type(page: Page, text: string) {
  await name(page).fill(text)
  await expect(kept(page)).toBeVisible()
}

test('typing is kept and offered after a reload', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await type(page, 'Half done')

  await reload(page)

  await expect(offer(page)).toBeVisible()
  await expect(name(page)).toHaveValue('Cast iron skillet')
  await expectAccessible(page)
  await shot(page, 'draft', 'offered')
  await offer(page).getByRole('button', { name: 'Restore' }).click()
  await expect(name(page)).toHaveValue('Half done')
  await expect(offer(page)).toHaveCount(0)
})

test('a new record’s typing is kept too, and creating forgets it', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  await type(page, 'Half a stool')

  await reload(page)
  await offer(page).getByRole('button', { name: 'Restore' }).click()
  await expect(name(page)).toHaveValue('Half a stool')
  await page.getByRole('combobox', { name: 'Status' }).selectOption('live')
  await button(page, 'Create').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Half a stool' })).toBeVisible()

  expect(await stored(page)).toEqual([])
})

test('discard removes it, and so does undoing the change', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await type(page, 'Half done')
  await reload(page)

  await offer(page).getByRole('button', { name: 'Discard' }).click()

  await expect(offer(page)).toHaveCount(0)
  await expect(name(page)).toHaveValue('Cast iron skillet')
  expect(await stored(page)).toEqual([])

  await type(page, 'Again')
  await name(page).fill('Cast iron skillet')
  await expect.poll(() => stored(page)).toEqual([])
})

test('saving removes it', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await type(page, 'Saved in the end')

  await button(page, 'Save').click()

  await expect(page.getByRole('status').filter({ hasText: 'Changes saved.' })).toBeVisible()
  expect(await stored(page)).toEqual([])
  await page.reload()
  await expect(name(page)).toHaveValue('Saved in the end')
  await expect(offer(page)).toHaveCount(0)
})

test('nothing is stored while the offer is open', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await type(page, 'First thought')
  await reload(page)
  const before = await page.evaluate(() => Object.values(localStorage).join())

  await name(page).fill('Second thought')
  await page.waitForTimeout(1500)

  expect(await page.evaluate(() => Object.values(localStorage).join())).toBe(before)
  await offer(page).getByRole('button', { name: 'Restore' }).click()
  // What was typed since the page opened stays.
  await expect(name(page)).toHaveValue('Second thought')
})

test('a draft doesn’t overwrite a newer change without asking', async ({ page, ownServer, browser }) => {
  await open(page, ownServer)
  await type(page, 'My draft')
  const context = await browser.newContext()
  const other = await context.newPage()
  await open(other, ownServer)
  await name(other).fill('Their save')
  await button(other, 'Save').click()
  await expect(other.getByRole('status').filter({ hasText: 'Changes saved.' })).toBeVisible()
  await context.close()

  await reload(page)
  await offer(page).getByRole('button', { name: 'Restore' }).click()

  const asked = page.getByRole('alertdialog')
  await expect(asked).toContainText('My draft')
  await expect(asked).toContainText('Their save')
  await asked.getByRole('button', { name: 'Use theirs' }).click()
  await expect(name(page)).toHaveValue('Their save')
  await expect(offer(page)).toHaveCount(0)
})

test('leaving before it was stored still keeps it, and says so', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await name(page).fill('Left in a hurry')

  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Products' }).click()

  await expect(page.getByRole('alertdialog')).toContainText('A draft stays on this device.')
  await page.getByRole('alertdialog').getByRole('button', { name: 'Leave' }).click()
  await page.getByRole('link', { name: 'Cast iron skillet' }).click()
  await expect(page.getByRole('main')).toContainText('You have an unsaved draft.')
  await page.getByRole('main').getByRole('link', { name: 'Open the form' }).click()
  await offer(page).getByRole('button', { name: 'Restore' }).click()
  await expect(name(page)).toHaveValue('Left in a hurry')
})

test('another user isn’t offered it', async ({ page, ownServer, context }) => {
  await open(page, ownServer)
  await type(page, 'Admin’s words')
  await context.clearCookies()
  await signIn(page, 'support', ownServer)

  await reload(page)

  await expect(offer(page)).toHaveCount(0)
  await expect(name(page)).toHaveValue('Cast iron skillet')
})

test('a resource without drafts stores nothing', async ({ page, ownServer }) => {
  await page.route('**/resources/products/form', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), drafts: false } })
  })
  await open(page, ownServer)

  await name(page).fill('Not to be kept')
  await page.waitForTimeout(1500)

  expect(await stored(page)).toEqual([])
  await expect(kept(page)).toHaveCount(0)
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Products' }).click()
  await expect(page.getByRole('alertdialog')).toContainText('Your changes will be lost.')
})

test('a browser that refuses storage still saves the form', async ({ page, ownServer }) => {
  await page.addInitScript(() => {
    Object.defineProperty(window, 'localStorage', {
      get: () => {
        throw new DOMException('refused', 'SecurityError')
      },
    })
  })
  await open(page, ownServer)

  await name(page).fill('Saved anyway')
  await page.waitForTimeout(1500)
  await expect(kept(page)).toHaveCount(0)
  await button(page, 'Save').click()

  await expect(page.getByRole('status').filter({ hasText: 'Changes saved.' })).toBeVisible()
})
