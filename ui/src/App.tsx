import { lazy, Suspense, useState } from 'react'
import { Boundary } from './Boundary'
import type { PanelConfig } from './config'
import { m } from './messages'

// Lazy, so the build has a split chunk.
const Status = lazy(() => import('./Status'))

export function App({ config }: { config: PanelConfig }) {
  // Changing the key remounts Status, which retries.
  const [attempt, setAttempt] = useState(0)

  return (
    <main className="mx-auto flex min-h-screen max-w-lg flex-col items-center justify-center gap-4 p-6 text-center">
      <Boundary>
        <Suspense fallback={<output>{m('loading')}</output>}>
          <Status
            key={attempt}
            config={config}
            retried={attempt > 0}
            onRetry={() => setAttempt((count) => count + 1)}
          />
        </Suspense>
      </Boundary>
    </main>
  )
}
