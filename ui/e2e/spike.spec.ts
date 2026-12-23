import { appendFileSync } from 'node:fs'
import { AxeBuilder } from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { expect, signIn, test } from './fixtures'

const out = process.env.SPIKE_OUT ?? '/dev/null'

// Recorded, not asserted, so an axe finding doesn't hide the keyboard result.
async function axe(page: Page): Promise<void> {
  const { violations } = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
    .disableRules(['region', 'page-has-heading-one'])
    .analyze()
  for (const v of violations) {
    appendFileSync(out, `axe\t${test.info().project.name}\t${test.info().titlePath.slice(1).join(' ')}\t${v.id}\t${v.impact}\n`)
  }
}

async function tabTo(page: Page, target: Locator): Promise<void> {
  for (let i = 0; i < 20; i++) {
    if (await target.evaluate((el) => el === document.activeElement)) return
    await page.keyboard.press('Tab')
  }
  await expect(target, 'reachable with Tab').toBeFocused()
}

for (const library of ['base', 'radix', 'aria']) {
  test.describe(library, () => {
    test.beforeEach(async ({ page }) => {
      await signIn(page, 'admin')
      await page.goto(`/admin/spike/${library}`)
      await expect(page.getByRole('button', { name: 'Actions' })).toBeVisible()
    })
    const chose = (page: Page) => page.getByText(/^Chose:/)

    test('dialog', async ({ page }) => {
      const trigger = page.getByRole('button', { name: 'Open dialog' })
      await tabTo(page, trigger)
      await page.keyboard.press('Enter')
      const dialog = page.getByRole('dialog', { name: 'Edit record' })
      await expect(dialog).toBeVisible()
      await axe(page)
      for (let i = 0; i < 5; i++) {
        await page.keyboard.press('Tab')
        expect(await dialog.evaluate((el) => el.contains(document.activeElement)), 'focus stays in').toBe(true)
      }
      await page.mouse.wheel(0, 600)
      await page.waitForTimeout(150)
      expect(await page.evaluate(() => window.scrollY), 'scroll is locked').toBe(0)
      await page.keyboard.press('Escape')
      await expect(dialog).toBeHidden()
      await expect(trigger).toBeFocused()
    })

    test('select', async ({ page }) => {
      const trigger = page
        .getByRole('combobox', { name: /Status/ })
        .or(page.getByRole('button', { name: /Status/ }))
      await tabTo(page, trigger)
      await page.keyboard.press('Enter')
      await expect(page.getByRole('option', { name: 'Draft' })).toBeVisible()
      await axe(page)
      await page.waitForTimeout(100)
      await page.keyboard.press('ArrowDown')
      await page.keyboard.press('Enter')
      await expect(chose(page)).toHaveText(/Draft|Published|Archived/)
      await expect(trigger).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('option', { name: 'Draft' })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('option', { name: 'Draft' })).toBeHidden()
      await expect(trigger).toBeFocused()
    })

    test('combobox', async ({ page }) => {
      test.skip(library === 'radix', 'Radix has no combobox')
      const input = page.getByRole('combobox', { name: /Author/ })
      await tabTo(page, input)
      await page.keyboard.type('Gr')
      await expect(page.getByRole('option', { name: 'Grace' })).toBeVisible()
      await axe(page)
      await page.keyboard.press('ArrowDown')
      await page.keyboard.press('Enter')
      await expect(chose(page)).toHaveText('Chose: Grace')
      await expect(input).toBeFocused()
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('option').first()).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('option')).toHaveCount(0)
      await expect(input).toBeFocused()
    })

    test('searchable select', async ({ page }) => {
      test.skip(library === 'radix', 'Radix has no combobox')
      const trigger = page.getByRole('combobox', { name: 'Editor' }).or(page.getByRole('button', { name: /Editor/ }))
      await tabTo(page, trigger)
      await page.keyboard.press('Enter')
      const search = page.getByLabel('Search editors').and(page.locator('input'))
      await expect(search).toBeFocused()
      await axe(page)
      await page.keyboard.type('Gr')
      await expect(page.getByRole('option')).toHaveCount(1)
      await page.waitForTimeout(100)
      await page.keyboard.press('ArrowDown')
      await page.keyboard.press('Enter')
      await expect(chose(page)).toHaveText('Chose: Grace')
      await expect(trigger).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(search).toBeFocused()
      await page.keyboard.press('Escape')
      await page.keyboard.press('Escape')
      await expect(search).toBeHidden()
      await expect(trigger).toBeFocused()
    })

    test('tooltip', async ({ page }) => {
      const trigger = page.getByRole('button', { name: 'Save' })
      await tabTo(page, trigger)
      const tip = page.getByText('Save the record')
      await expect(tip.first()).toBeVisible()
      await axe(page)
      await page.keyboard.press('Escape')
      await expect(tip).toHaveCount(0)
      await expect(trigger).toBeFocused()
    })

    test('popover', async ({ page }) => {
      const trigger = page.getByRole('button', { name: 'Filters' })
      await tabTo(page, trigger)
      await page.keyboard.press('Enter')
      const box = page.getByRole('checkbox', { name: 'Only drafts' })
      await expect(box).toBeVisible()
      await axe(page)
      await tabTo(page, box)
      await page.keyboard.press('Space')
      await expect(box).toBeChecked()
      await page.keyboard.press('Escape')
      await expect(box).toBeHidden()
      await expect(trigger).toBeFocused()
    })

    test('menu', async ({ page }) => {
      const trigger = page.getByRole('button', { name: 'Actions' })
      await tabTo(page, trigger)
      await page.keyboard.press('Enter')
      await expect(page.getByRole('menuitem', { name: 'Duplicate' })).toBeFocused()
      await axe(page)
      await page.keyboard.press('ArrowDown')
      await page.keyboard.press('Enter')
      await expect(chose(page)).toHaveText('Chose: Delete')
      await expect(trigger).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('menu')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
      await expect(trigger).toBeFocused()
    })

    test('toast', async ({ page }) => {
      const trigger = page.getByRole('button', { name: 'Show toast' })
      await tabTo(page, trigger)
      await page.keyboard.press('Enter')
      await expect(page.getByText('Record saved').first()).toBeVisible()
      await page.waitForTimeout(400)
      await axe(page)
      const dismiss = page.locator('button', { hasText: 'Dismiss' })
      await page.keyboard.press(library === 'radix' ? 'F8' : 'F6')
      await tabTo(page, dismiss)
      await page.keyboard.press('Enter')
      await expect(dismiss).toHaveCount(0)
    })

    test('tab out of an open popup', async ({ page }) => {
      const openers = [
        page.getByRole('combobox', { name: /Status/ }).or(page.getByRole('button', { name: /Status/ })),
        page.getByRole('button', { name: 'Actions' }),
        ...(library === 'radix'
          ? []
          : [
              page.getByRole('combobox', { name: /Author/ }),
              page.getByRole('combobox', { name: 'Editor' }).or(page.getByRole('button', { name: /Editor/ })),
            ]),
      ]
      for (const opener of openers) {
        await page.reload()
        await tabTo(page, opener)
        await page.keyboard.press((await opener.evaluate((el) => el.tagName)) === 'INPUT' ? 'ArrowDown' : 'Enter')
        await page.waitForTimeout(200)
        for (const key of ['Tab', 'Tab', 'Shift+Tab']) {
          await page.keyboard.press(key)
          await page.waitForTimeout(100)
          const hidden = await page.evaluate(() => {
            const el = document.activeElement
            return el && el !== document.body && !el.hasAttribute('data-base-ui-focus-guard') && !el.hasAttribute('data-radix-focus-guard')
              ? (el.closest('[aria-hidden="true"], [inert]')?.outerHTML.slice(0, 80) ?? null)
              : null
          })
          expect.soft(hidden, `${key} reaches a hidden element`).toBeNull()
        }
      }
    })

    test('right to left', async ({ page }) => {
      await page.goto(`/admin/spike/${library}?rtl`)
      await page.setViewportSize({ width: 390, height: 800 })
      for (const [name, popup] of [['Actions', 'menu'], ['Filters', 'dialog']] as const) {
        const trigger = page.getByRole('button', { name })
        const anchor = await trigger.boundingBox()
        await trigger.click()
        const shown = page.getByRole(popup)
        await expect(shown).toBeVisible()
        await page.waitForTimeout(200)
        const box = await shown.boundingBox()
        expect(box!.x).toBeGreaterThanOrEqual(0)
        expect(box!.x + box!.width).toBeLessThanOrEqual(390.5)
        expect(Math.abs(box!.y - (anchor!.y + anchor!.height)), 'opens by its trigger').toBeLessThan(40)
        await page.keyboard.press('Escape')
        await expect(shown).toBeHidden()
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
    })
  })
}
