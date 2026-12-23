import { useEffect, useState } from 'react'
import { ApiError, createApi } from './api/client'
import type { components } from './api/schema'
import type { PanelConfig } from './config'
import { m } from './messages'

type State =
  | { name: 'loading' }
  | { name: 'ready'; meta: components['schemas']['ApiMeta'] }
  | { name: 'failed'; reason: string }

export default function Status({ config, onRetry }: { config: PanelConfig; onRetry: () => void }) {
  const [state, setState] = useState<State>({ name: 'loading' })

  useEffect(() => {
    let current = true
    createApi(config.apiBase)
      .get('/meta')
      .then(
        (meta) => current && setState({ name: 'ready', meta }),
        (error: unknown) =>
          current && setState({ name: 'failed', reason: error instanceof ApiError ? error.message : String(error) }),
      )

    return () => {
      current = false
    }
  }, [config.apiBase])

  if (state.name === 'loading') {
    return <output>{m('loading')}</output>
  }

  if (state.name === 'failed') {
    return (
      <div role="alert" className="flex flex-col items-center gap-3">
        <p className="font-semibold">{m('loadFailed')}</p>
        <p>{state.reason}</p>
        <button
          type="button"
          onClick={onRetry}
          className="rounded-md border border-current px-4 py-2 focus-visible:outline-2 focus-visible:outline-offset-2"
        >
          {m('retry')}
        </button>
      </div>
    )
  }

  return (
    <>
      <h1 className="text-2xl font-semibold wrap-anywhere">{state.meta.brand}</h1>
      <p>{m('ready')}</p>
    </>
  )
}
