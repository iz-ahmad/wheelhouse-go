import { useEffect, useState } from 'react'
import { ApiError, createApi } from './api/client'
import type { components } from './api/schema'
import type { PanelConfig } from './config'
import { m } from './messages'

type State =
  | { name: 'loading' }
  | { name: 'ready'; meta: components['schemas']['ApiMeta'] }
  | { name: 'failed'; reason: string }

interface Props {
  config: PanelConfig
  /** Set after a Retry: the button that had the focus is gone. */
  retried: boolean
  onRetry: () => void
}

// Moves the focus to the element when it appears.
const focus = (element: HTMLElement | null) => element?.focus()

export default function Status({ config, retried, onRetry }: Props) {
  const [state, setState] = useState<State>({ name: 'loading' })

  useEffect(() => {
    let current = true
    createApi(config.apiBase)
      .get('/meta')
      .then(
        (meta) => current && setState({ name: 'ready', meta }),
        (error: unknown) => current && setState({ name: 'failed', reason: explain(error) }),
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
          ref={retried ? focus : undefined}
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
      <h1
        ref={retried ? focus : undefined}
        tabIndex={-1}
        className="rounded-md text-2xl font-semibold wrap-anywhere focus-visible:outline-2 focus-visible:outline-offset-4"
      >
        {state.meta.brand}
      </h1>
      <h2>{m('ready')}</h2>
    </>
  )
}

function explain(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return String(error)
  }

  return error.status === 401 ? m('sessionEnded') : error.message
}
