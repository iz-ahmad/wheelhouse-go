import { execFileSync, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { createServer } from 'node:net'
import { join } from 'node:path'

export interface Server {
  url: string
  stop(): Promise<void>
}

export async function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const probe = createServer()
    probe.once('error', reject)
    probe.listen(0, '127.0.0.1', () => {
      const address = probe.address()
      probe.close(() => (address && typeof address === 'object' ? resolve(address.port) : reject(new Error('no port'))))
    })
  })
}

/** The environment of a sample application with its own database. */
export function environment(database: string, port: number, extra: Record<string, string> = {}): NodeJS.ProcessEnv {
  return {
    ...process.env,
    APP_NAME: 'Wheelhouse sample',
    APP_ENV: 'local',
    APP_DEBUG: 'false',
    APP_KEY: (process.env.E2E_APP_KEY ??= `base64:${randomBytes(32).toString('base64')}`),
    APP_URL: `http://127.0.0.1:${port}`,
    DATABASE_URL: `sqlite:${database}`,
    ...extra,
  }
}

export function migrate(binary: string, env: NodeJS.ProcessEnv): void {
  execFileSync(binary, ['migrate:fresh', '--seed'], { env, stdio: 'pipe' })
}

/** Serves binary on port and waits until it answers. */
export async function serve(binary: string, port: number, env: NodeJS.ProcessEnv, directory: string): Promise<Server> {
  const child = spawn(binary, ['serve', '--host', '127.0.0.1', '--port', String(port)], {
    env,
    cwd: directory,
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  let errors = ''
  child.stderr.on('data', (data) => (errors += data))
  const exited = new Promise<void>((resolve) => child.once('exit', () => resolve()))

  const url = `http://127.0.0.1:${port}`
  const stop = async () => {
    child.kill('SIGTERM')
    await exited
  }

  for (let attempt = 0; attempt < 200 && child.exitCode === null; attempt++) {
    try {
      if ((await fetch(url + '/')).ok) {
        return { url, stop }
      }
    } catch {
      // Not listening yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 50))
  }

  await stop()
  throw new Error(`${join(directory, binary)} didn't answer on ${url}:\n${errors}`)
}
