import { CSPProvider } from '@base-ui/react/csp-provider'
import { QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import { Router } from 'wouter'
import { createApi } from './api/client'
import { ApiContext, createQueryClient, useMeta } from './api/queries'
import { Boundary } from './Boundary'
import { Centered } from './Centered'
import type { PanelConfig } from './config'
import { Failure } from './Failure'
import { m } from './messages'
import { Shell } from './shell/Shell'

const focus = (element: HTMLElement | null) => element?.focus()

export function App({ config }: { config: PanelConfig }) {
  const [ended, setEnded] = useState(false)
  const [queries] = useState(() => createQueryClient(() => setEnded(true)))
  const [api] = useState(() => createApi(config.apiBase))
  const [nonce] = useState(() => document.querySelector<HTMLElement>('meta[property="csp-nonce"]')?.nonce)

  if (ended) {
    return (
      <Centered>
        <Failure title={m('sessionEnded')} action={m('reload')} onAction={() => location.reload()} actionRef={focus} />
      </Centered>
    )
  }

  return (
    <Boundary>
      <CSPProvider nonce={nonce}>
        <QueryClientProvider client={queries}>
          <ApiContext value={api}>
            <Router base={config.path}>
              <Panel config={config} />
            </Router>
          </ApiContext>
        </QueryClientProvider>
      </CSPProvider>
    </Boundary>
  )
}

function Panel({ config }: { config: PanelConfig }) {
  const meta = useMeta()
  const [retried, setRetried] = useState(false)

  if (meta.data !== undefined) {
    return <Shell config={config} meta={meta.data} retried={retried} />
  }

  return (
    <Centered>
      {meta.isError ? (
        <Failure
          reason={meta.error.message}
          action={m('retry')}
          actionRef={retried ? focus : undefined}
          onAction={() => {
            setRetried(true)
            void meta.refetch()
          }}
        />
      ) : (
        <output>{m('loading')}</output>
      )}
    </Centered>
  )
}
