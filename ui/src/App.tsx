import { CSPProvider } from '@base-ui/react/csp-provider'
import { QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import { Router } from 'wouter'
import { createApi } from './api/client'
import { ApiContext, createQueryClient, type Meta, useMeta } from './api/queries'
import { Boundary } from './Boundary'
import { Centered } from './Centered'
import type { PanelConfig } from './config'
import { Failure } from './Failure'
import { m } from './messages'
import { SessionLost } from './shell/SessionLost'
import { Shell } from './shell/Shell'
import { guardNavigation, isUnsaved } from './shell/unsaved'

const focus = (element: HTMLElement | null) => element?.focus()

export function App({ config }: { config: PanelConfig }) {
  // Covered keeps the form under the notice, so that nothing typed is lost.
  const [ended, setEnded] = useState<'gone' | 'covered'>()
  const [queries] = useState(() => createQueryClient(() => setEnded((now) => now ?? (isUnsaved() ? 'covered' : 'gone'))))
  const [api] = useState(() => createApi(config.apiBase))
  const [nonce] = useState(() => document.querySelector<HTMLElement>('meta[property="csp-nonce"]')?.nonce)

  if (ended === 'gone') {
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
            <Router base={config.path} aroundNav={guardNavigation}>
              <Panel config={config} />
            </Router>
            {ended === 'covered' && (
              <SessionLost
                user={queries.getQueryData<Meta>(['meta'])?.user.id ?? ''}
                whoami={async () => (await api.get('/meta')).user.id}
                page={config.path}
                onResume={() => {
                  setEnded(undefined)
                  void queries.invalidateQueries()
                }}
              />
            )}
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
