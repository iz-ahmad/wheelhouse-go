import type { Ref } from 'react'
import { m } from './messages'
import { Button } from './ui/Button'

interface Props {
  title?: string
  reason?: string
  action: string
  onAction: () => void
  actionRef?: Ref<HTMLButtonElement>
}

export function Failure({ title = m('loadFailed'), reason, action, onAction, actionRef }: Props) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3">
      <p className="font-semibold">{title}</p>
      {reason && <p className="text-muted">{reason}</p>}
      <Button ref={actionRef} onClick={onAction}>
        {action}
      </Button>
    </div>
  )
}
