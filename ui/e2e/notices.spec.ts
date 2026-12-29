import type { Page } from '@playwright/test'
import { expect, shot, signIn, test } from './fixtures'

const name = (page: Page) => page.getByRole('textbox', { name: /^Name/ })
const notice = (page: Page, text: string) => page.getByRole('status').getByText(text)
const saved = (page: Page) => notice(page, 'Changes saved.')

async function open(page: Page, server: string) {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin/products/1/edit`)
  await expect(name(page)).toBeVisible()
}

async function save(page: Page, to: string) {
  await name(page).fill(to)
  await page.getByRole('button', { name: 'Save', exact: true }).click()
}

// The page carries the application's setting.
async function stays(page: Page, server: string, milliseconds: number) {
  await page.route(`${server}/admin/products/1/edit`, async (route) => {
    const response = await route.fetch()
    const body = (await response.text()).replace(/(noticeFor(?:&#34;|"):)\d+/, `$1${milliseconds}`)
    await route.fulfill({ response, body })
  })
}

test('a notice goes by itself after 4 seconds', async ({ page, ownServer }) => {
  await page.clock.install()
  await open(page, ownServer)
  await save(page, 'Skillet')
  await expect(saved(page)).toBeVisible()

  await page.clock.runFor(2500)
  await expect(saved(page)).toBeVisible()
  await page.clock.runFor(2000)

  await expect(saved(page)).toHaveCount(0)
})

test('a notice waits while it is pointed at or has focus', async ({ page, ownServer }) => {
  await page.clock.install()
  await open(page, ownServer)
  await save(page, 'Skillet')

  await saved(page).hover()
  await page.clock.runFor(10_000)
  await expect(saved(page)).toBeVisible()
  await page.mouse.move(2, 400)
  await page.clock.runFor(4500)
  await expect(saved(page)).toHaveCount(0)

  await save(page, 'Pan')
  const close = page.getByRole('status').getByRole('button', { name: 'Close' })
  await close.focus()
  await page.clock.runFor(10_000)
  await expect(saved(page)).toBeVisible()
  await close.blur()
  await page.clock.runFor(4500)
  await expect(saved(page)).toHaveCount(0)
})

test('an application can keep a notice longer', async ({ page, ownServer }) => {
  await page.clock.install()
  await stays(page, ownServer, 8000)
  await open(page, ownServer)
  await save(page, 'Skillet')
  await expect(saved(page)).toBeVisible()

  await page.clock.runFor(6000)
  await expect(saved(page)).toBeVisible()
  await page.clock.runFor(2500)

  await expect(saved(page)).toHaveCount(0)
})

test('an application can leave a notice until it is closed', async ({ page, ownServer }) => {
  await page.clock.install()
  await stays(page, ownServer, 0)
  await open(page, ownServer)
  await save(page, 'Skillet')
  await expect(saved(page)).toBeVisible()

  await page.clock.runFor(60_000)

  await expect(saved(page)).toBeVisible()
  await page.getByRole('status').getByRole('button', { name: 'Close' }).click()
  await expect(saved(page)).toHaveCount(0)
})

test('a message that asks for something stays', async ({ page, ownServer, browser, problems }) => {
  problems.allowConsole(/status of 409/)
  const other = await (await browser.newContext()).newPage()
  await page.clock.install()
  await open(page, ownServer)
  await open(other, ownServer)
  await save(other, 'From them')
  await expect(saved(other)).toBeVisible()
  await page.getByRole('tab', { name: 'Stock' }).click()
  await page.getByRole('textbox', { name: /^Stock/ }).fill('77')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  const asked = notice(page, 'Someone else changed Name. Check it and press Save again.')
  await expect(asked).toBeVisible()

  await page.clock.runFor(60_000)

  await expect(asked).toBeVisible()
  await other.context().close()
})

test('a notice floats over the page, and moves in and out', async ({ page, ownServer }) => {
  await page.addInitScript(() => {
    const ends: string[] = []
    Object.assign(window, { ends })
    document.addEventListener('transitionend', (event) => {
      if ((event.target as Element).matches('[data-notice]') && event.propertyName === 'opacity') ends.push('notice')
    })
  })
  const ends = () => page.evaluate(() => (window as unknown as { ends: string[] }).ends.length)
  await open(page, ownServer)
  await name(page).fill('Skillet')
  const top = () => name(page).evaluate((field) => field.getBoundingClientRect().top + window.scrollY)
  const before = await top()

  await page.getByRole('button', { name: 'Save', exact: true }).click()

  await expect(saved(page)).toBeVisible()
  await expect.poll(ends).toBe(1)
  expect(await top()).toBe(before)
  const card = page.locator('[data-notice]')
  await expect(card).toHaveCount(1)
  const [box, width] = [(await card.boundingBox())!, page.viewportSize()!.width]
  expect(box.x + box.width).toBeGreaterThan(width - 24)
  // Under the top bar, so the user's menu stays free.
  expect(box.y).toBeGreaterThanOrEqual(56)
  expect(box.y).toBeLessThan(100)
  await shot(page, 'record', 'notice')

  await page.getByRole('status').getByRole('button', { name: 'Close' }).click()
  await expect(card).toHaveCount(0)
  expect(await ends()).toBe(2)
})
