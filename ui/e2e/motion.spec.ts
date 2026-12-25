import type { Page } from '@playwright/test'
import { expect, signIn, test } from './fixtures'

const mobile = (page: Page) => (page.viewportSize()?.width ?? 1280) < 1024
const user = (page: Page) => page.getByRole('button', { name: /Ada Admin/ })
const menu = (page: Page) => page.getByRole('menu')

// What moves, by its role or tag. wh-wait only holds back a loading state.
async function watch(page: Page) {
  await page.addInitScript(() => {
    const moves: string[] = []
    Object.assign(window, { moves })
    for (const type of ['transitionrun', 'animationstart'] as const) {
      document.addEventListener(
        type,
        (event) => {
          const target = event.target as Element
          const what = 'animationName' in event ? event.animationName : event.propertyName
          if (what !== 'wh-wait') moves.push(`${target.closest('[role]')?.role ?? target.tagName} ${what}`)
        },
        true,
      )
    }
  })
}
const moves = (page: Page) => page.evaluate(() => (window as unknown as { moves: string[] }).moves)

test('popups move in and out', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  // The first opening may still be waiting for the menu's script.
  await user(page).click()
  await expect(menu(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(menu(page)).toHaveCount(0)
  const faded = async () => (await moves(page)).filter((move) => move === 'menu opacity').length
  const before = await faded()

  await user(page).click()

  await expect(menu(page)).toBeVisible()
  await expect.poll(faded).toBeGreaterThan(before)
})

test('nothing moves for someone who asked for less motion', async ({ page, ownServer }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await watch(page)
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products/1`)
  const name = page.getByRole('textbox', { name: /^Name/ })
  await expect(name).toBeVisible()

  await user(page).click()
  await expect(menu(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(menu(page)).toHaveCount(0)

  if (mobile(page)) {
    await page.getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('button', { name: 'Close menu' }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
  }

  await page.getByRole('combobox', { name: /^Category/ }).click()
  await expect(page.getByRole('option', { name: 'Kitchen' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('option', { name: 'Kitchen' })).toHaveCount(0)

  await page.getByRole('tab', { name: 'Stock' }).click()
  await expect(page.getByRole('textbox', { name: 'Stock', exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Details' }).click()
  await name.fill('Quiet skillet')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Changes saved.')).toBeVisible()

  await page.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('alertdialog')).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)

  expect(await moves(page)).toEqual([])
})

test('a menu closed while it opens goes away', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  await user(page).click()
  // The first open fetches the menu's script, and there is nothing to close before it lands.
  await expect(menu(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(menu(page)).toHaveCount(0)

  for (let turn = 0; turn < 5; turn++) {
    await user(page).press('Enter')
    await page.keyboard.press('Escape')
  }

  await expect(menu(page)).toHaveCount(0)
  await expect(user(page)).toBeFocused()
})

test('icons stay in place while the sidebar folds', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  const icon = page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: /Products/ }).locator('svg')
  await expect(icon).toBeVisible()

  const places = await icon.evaluate(async (svg) => {
    const seen = [svg.getBoundingClientRect().x]
    document.querySelector<HTMLElement>('header button:not([aria-haspopup])')?.click()
    for (const until = performance.now() + 400; performance.now() < until || seen.length < 5; ) {
      await new Promise(requestAnimationFrame)
      seen.push(svg.getBoundingClientRect().x)
    }

    return seen
  })

  expect(Math.max(...places) - Math.min(...places)).toBeLessThan(1)
  await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeVisible()
})

test('the tab line slides to the tab', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products/1')
  const line = page.locator('[data-tab-line]')
  const under = (name: string) =>
    expect
      .poll(async () => {
        const [a, b] = [await line.boundingBox(), await page.getByRole('tab', { name }).boundingBox()]
        return a && b && Math.max(Math.abs(a.x - b.x), Math.abs(a.width - b.width))
      })
      .toBeLessThan(2)
  await under('Details')
  const before = (await moves(page)).length

  await page.getByRole('tab', { name: 'Stock' }).click()

  await under('Stock')
  expect((await moves(page)).slice(before).filter((move) => /inset-inline-start|left/.test(move))).not.toEqual([])
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  await page.getByRole('tab', { name: 'Details' }).click()
  await under('Details')
  await page.getByRole('tab', { name: 'Stock' }).click()
  await under('Stock')
})

test('what slides starts from the reading side', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/suppliers/new')
  const toggle = page.getByRole('switch', { name: 'Active' })
  await expect(toggle).toBeVisible()
  const knob = () => toggle.evaluate((element) => getComputedStyle(element).backgroundPositionX)
  await toggle.setChecked(false)
  await expect.poll(knob).toBe('2px')
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  await expect.poll(knob).not.toBe('2px')
  await toggle.setChecked(true)
  await expect.poll(knob).toBe('2px')

  if (mobile(page)) {
    await page.goto('/admin/products')
    await page.evaluate(() => (document.documentElement.dir = 'rtl'))
    await page.getByRole('button', { name: 'Open menu' }).click()
    const drawer = page.getByRole('dialog')
    await expect(drawer).toBeInViewport({ ratio: 1 })
    const from = await drawer.evaluate((element) => {
      element.setAttribute('data-starting-style', '')
      return getComputedStyle(element).getPropertyValue('translate')
    })
    expect(from).not.toMatch(/^-/)
  }
})
