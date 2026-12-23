import { lazy, Suspense } from 'react'
import type { PanelConfig } from './config'
import { m } from './messages'

// Spike only: one page per library, chosen by the URL.
const pages = {
  base: lazy(() => import('./spike/base')),
  radix: lazy(() => import('./spike/radix')),
  aria: lazy(() => import('./spike/aria')),
  none: lazy(() => Promise.resolve({ default: () => <p>no library</p> })),
}

export function App({ config }: { config: PanelConfig }) {
  const name = location.pathname.slice(config.path.length).split('/')[2] as keyof typeof pages
  const Page = pages[name] ?? pages.none
  if (new URLSearchParams(location.search).has('rtl')) {
    document.documentElement.dir = 'rtl'
  }

  return (
    <main className="flex min-h-[200vh] max-w-lg flex-col items-start gap-3 p-6">
      <h1>Spike: {name}</h1>
      <Suspense fallback={<output>{m('loading')}</output>}>
        <Page />
      </Suspense>
    </main>
  )
}
