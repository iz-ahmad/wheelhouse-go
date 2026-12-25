import { CSPProvider } from '@base-ui/react/csp-provider'
import { QueryClientProvider } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Router } from 'wouter'
import { ApiError, createApi } from './api/client'
import { ApiContext, createQueryClient, type Meta, useMeta } from './api/queries'
import { Boundary } from './Boundary'
import { Centered } from './Centered'
import type { PanelConfig } from './config'
import { Failure } from './Failure'
import { m } from './messages'
import { SessionLost } from './shell/SessionLost'
import { Shell } from './shell/Shell'
import { guardNavigation, isUnsaved, release } from './shell/unsaved'
import { PageSkeleton } from './ui/Skeleton'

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
        {/* Reloading leads through the gate to the sign-in page, and back here. */}
        <Failure
          title={m('sessionEnded')}
          action={m(config.signIn === '' ? 'reload' : 'signIn')}
          onAction={() => location.reload()}
          actionRef={focus}
        />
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
                signIn={config.signIn}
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
  useSameUser(meta)

  if (meta.data !== undefined) {
    return <Shell config={config} meta={meta.data} retried={retried} />
  }

  if (!meta.isError) {
    return (
      <main className="mx-auto max-w-7xl px-4 pt-16 sm:px-6 lg:px-8">
        <PageSkeleton />
      </main>
    )
  }

  return (
    <Centered>
      <Failure
        reason={meta.error.message}
        action={m('retry')}
        actionRef={retried ? focus : undefined}
        onAction={() => {
          setRetried(true)
          void meta.refetch()
        }}
      />
    </Centered>
  )
}

// Another tab may sign in as someone else, whose session would then save what
// this one shows. Nothing fails, so the page asks when it is looked at again.
function useSameUser({ data, error, refetch }: ReturnType<typeof useMeta>) {
  const user = data?.user.id
  const refused = error instanceof ApiError && error.status === 403
  const first = useRef<string>(undefined)

  useEffect(() => {
    first.current ??= user
    if (first.current !== undefined && (refused || first.current !== user)) {
      release()
      window.location.reload()
    }
  }, [user, refused])

  useEffect(() => {
    const ask = () => {
      if (document.visibilityState === 'visible') void refetch()
    }
    window.addEventListener('focus', ask)
    document.addEventListener('visibilitychange', ask)

    return () => {
      window.removeEventListener('focus', ask)
      document.removeEventListener('visibilitychange', ask)
    }
  }, [refetch])
}
