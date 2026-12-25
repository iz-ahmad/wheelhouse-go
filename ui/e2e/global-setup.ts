import { execFileSync } from 'node:child_process'
import { cpSync, mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join, resolve } from 'node:path'
import { environment, freePort, migrate, serve, type Server } from './server'

const root = resolve(import.meta.dirname, '../..')

function build(moduleRoot: string, output: string): void {
  execFileSync('go', ['build', '-o', output, '.'], {
    cwd: join(moduleRoot, 'examples/basic'),
    env: { ...process.env, GOWORK: 'off' },
    stdio: 'inherit',
  })
}

// Every script is renamed because the chunks import each other.
function nextBuild(into: string): string {
  const copy = join(into, 'next')
  cpSync(root, copy, {
    recursive: true,
    filter: (path) => !['.git', '.superpowers', 'node_modules', 'ui'].includes(basename(path)),
  })

  const assets = join(copy, 'dist/assets')
  const renamed = readdirSync(assets)
    .filter((name) => name.endsWith('.js'))
    .map((name) => [name, name.replace(/^([A-Za-z]+)-.*\.js$/, '$1-e2enext.js')] as const)
  if (!renamed.some(([, next]) => next === 'main-e2enext.js')) {
    throw new Error('dist/ has no entry script: run npm run build')
  }
  for (const [name, next] of renamed) {
    renameSync(join(assets, name), join(assets, next))
  }

  for (const file of [join(copy, 'dist/manifest.json'), ...readdirSync(assets).map((name) => join(assets, name))]) {
    if (/\.(br|gz)$/.test(file)) {
      rmSync(file)
    } else if (/\.(js|json)$/.test(file)) {
      let text = readFileSync(file, 'utf8')
      for (const [name, next] of renamed) {
        text = text.replaceAll(name, next)
      }
      writeFileSync(file, text)
    }
  }

  return copy
}

export default async function setup(): Promise<() => Promise<void>> {
  const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-e2e-'))
  const binary = join(directory, 'app')
  const next = join(directory, 'app-next')
  build(root, binary)
  build(nextBuild(directory), next)

  const servers: Server[] = []
  for (const [name, extra] of [
    ['OPEN', {}],
    ['CLOSED', { BASIC_CLOSED: 'true' }],
  ] as const) {
    const port = await freePort()
    const env = environment(join(directory, `${name}.sqlite`), port, extra)
    migrate(binary, env)
    const server = await serve(binary, port, env, directory)
    servers.push(server)
    process.env[`E2E_${name}_URL`] = server.url
  }
  const away = await freePort()
  const env = environment(join(directory, 'AWAY.sqlite'), away, { BASIC_LOGIN_URL: `${process.env.E2E_CLOSED_URL}/` })
  migrate(binary, env)
  const beside = await serve(binary, away, env, directory)
  servers.push(beside)
  process.env.E2E_AWAY_URL = beside.url
  // Never served: a test that writes starts its own server on a copy.
  const template = join(directory, 'template.sqlite')
  migrate(binary, environment(template, 0))
  process.env.E2E_TEMPLATE = template
  process.env.E2E_BINARY = binary
  process.env.E2E_NEXT_BINARY = next

  return async () => {
    await Promise.all(servers.map((server) => server.stop()))
    rmSync(directory, { recursive: true, force: true })
  }
}
