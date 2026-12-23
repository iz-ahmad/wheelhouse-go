import { lazy, Suspense, useState } from 'react'
import { Boundary } from './Boundary'
import type { PanelConfig } from './config'
import { m } from './messages'

// Loaded on its own, so the build has a split chunk to serve from the start.
const Status = lazy(() => import('./Status'))

export function App({ config }: { config: PanelConfig }) {
  // A new key starts Status over, which is how Retry asks again.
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
