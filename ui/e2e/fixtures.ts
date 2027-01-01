import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { AxeBuilder } from '@axe-core/playwright'
import { expect, test as base, type Page } from '@playwright/test'
import { environment, freePort, serve } from './server'

export interface Problems {
  /** Lets console errors that match pattern pass: the ones a test causes. */
  allowConsole(pattern: RegExp): void
  /** A test must take the violations it causes. */
  violations: string[]
}

export const test = base.extend<{ problems: Problems; ownServer: string }>({
  // A server over its own copy of the seeded database, for a test that writes.
  ownServer: async ({ page }, use) => {
    const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-own-'))
    const database = join(directory, 'database.sqlite')
    cpSync(process.env.E2E_TEMPLATE as string, database)
    const port = await freePort()
    const server = await serve(process.env.E2E_BINARY as string, port, environment(database, port), directory)

    await use(server.url)

    // A script still being fetched ahead would be logged as refused.
    await page.close()
    await server.stop()
    rmSync(directory, { recursive: true, force: true })
  },
  // Playwright requires the empty pattern.
  // oxlint-disable-next-line no-empty-pattern
  baseURL: async ({}, use) => use(process.env.E2E_OPEN_URL),
  problems: [
    async ({ page }, use) => {
      const errors: string[] = []
      const allowed: RegExp[] = []
      const violations: string[] = []

      page.on('console', (message) => {
        if (message.type() === 'error') {
          errors.push(`console: ${message.text()} (${message.location().url})`)
        }
      })
      page.on('pageerror', (error) => errors.push(`page: ${error.message}`))
      await page.exposeBinding('reportViolation', (_source, violation: string) => violations.push(violation))
      await page.addInitScript(() => {
        const report = (window as unknown as { reportViolation(text: string): void }).reportViolation
        document.addEventListener('securitypolicyviolation', (e) => report(`${e.violatedDirective} ${e.blockedURI}`))
        window.addEventListener('unhandledrejection', (e) => console.error(`unhandled rejection: ${e.reason}`))
      })

      await use({ allowConsole: (pattern) => allowed.push(pattern), violations })

      expect(errors.filter((error) => !allowed.some((pattern) => pattern.test(error)))).toEqual([])
      expect(violations).toEqual([])
    },
    { auto: true },
  ],
})

export { expect }

// Signs in without opening a page first, which WebKit can hang on.
export async function signIn(page: Page, who: 'admin' | 'support' | 'member', server = process.env.E2E_OPEN_URL): Promise<void> {
  const response = await page.request.post(`${server}/dev/login/${who}@example.com`, {
    // CSRF protection requires it.
    headers: { 'Sec-Fetch-Site': 'same-origin' },
  })
  expect(response.status()).toBe(204)
}

/** Waits for what is moving, which axe would measure half faded. */
export async function settled(page: Page): Promise<void> {
  await page.evaluate(async () => {
    const finite = document.getAnimations().filter((one) => one.effect?.getComputedTiming().endTime !== Infinity)
    await Promise.allSettled(finite.map((one) => one.finished))
  })
}

/** within measures one part, such as an open list that leaves slivers of the page's controls around it. */
export async function expectAccessible(page: Page, within?: string): Promise<void> {
  // Something may appear while axe measures, and would be measured half faded.
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await settled(page)
  const axe = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
  const results = await (within ? axe.include(within) : axe).analyze()

  await page.emulateMedia({ reducedMotion: null })
  expect(results.violations).toEqual([])
}

const shots: Record<string, string> = {
  chromium: 'desktop-light',
  'chromium-mobile': 'mobile-light',
  'chromium-dark': 'desktop-dark',
}

export async function shot(page: Page, flow: string, name: string): Promise<void> {
  const variant = shots[test.info().project.name]
  if (process.env.SHOTS === '1' && variant) {
    await settled(page)
    await page.screenshot({ path: `e2e/.shots/${flow}-${name}-${variant}.png` })
    if (flow !== 'panel_access' && variant === 'mobile-light') {
      await page.emulateMedia({ colorScheme: 'dark' })
      await settled(page)
      await page.screenshot({ path: `e2e/.shots/${flow}-${name}-mobile-dark.png` })
      await page.emulateMedia({ colorScheme: null })
    }
  }
}
