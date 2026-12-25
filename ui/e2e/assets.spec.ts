import { dirname, join } from 'node:path'
import { expect, signIn, test } from './fixtures'
import { environment, freePort, migrate, serve } from './server'

test('a new build is loaded by its new name', async ({ page, problems }) => {
  // A server may stop while the shell is still fetching ahead. An answer with
  // a status still fails the test.
  problems.allowConsole(/Failed to load resource: (?!the server responded).*\/admin\/assets\//)
  const binary = process.env.E2E_BINARY ?? ''
  const directory = dirname(binary)
  const port = await freePort()
  const env = environment(join(directory, `cache-${port}.sqlite`), port)
  migrate(binary, env)

  const requested: string[] = []
  page.on('request', (request) => requested.push(new URL(request.url()).pathname))
  const entry = async () => (await page.locator('script[type="module"]').getAttribute('src')) ?? ''
  const open = async () => {
    await page.goto(`http://127.0.0.1:${port}/admin`)
    await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  }

  let server = await serve(binary, port, env, directory)
  try {
    await signIn(page, 'admin', server.url)
    await open()
    const old = await entry()
    await server.stop()

    server = await serve(process.env.E2E_NEXT_BINARY ?? '', port, env, directory)
    requested.length = 0
    await open()

    expect(await entry()).toBe('/admin/assets/main-e2enext.js')
    expect(requested).toContain('/admin/assets/main-e2enext.js')
    expect(requested).not.toContain(old)
  } finally {
    await server.stop()
  }
})
