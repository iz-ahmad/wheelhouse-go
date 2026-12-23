import type { Ref } from 'react'
import { m } from './messages'

interface Props {
  reason?: string
  action: string
  onAction: () => void
  actionRef?: Ref<HTMLButtonElement>
}

/** Says the panel couldn't load, and offers the way back. */
export function Failure({ reason, action, onAction, actionRef }: Props) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3">
      <p className="font-semibold">{m('loadFailed')}</p>
      {reason && <p>{reason}</p>}
      <button
        type="button"
        ref={actionRef}
        onClick={onAction}
        className="rounded-md border border-current px-4 py-2 focus-visible:outline-2 focus-visible:outline-offset-2"
      >
        {action}
      </button>
    </div>
  )
}
