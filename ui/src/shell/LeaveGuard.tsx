import { useEffect, useState } from 'react'
import { m } from '../messages'
import { useOnDemand } from './onDemand'
import { onLeaving } from './unsaved'

const load = () => import('../ui/Confirm')

export function LeaveGuard() {
  const [Confirm, fetch] = useOnDemand(load)
  const [pending, setPending] = useState<{ leave: () => void; kept: boolean; open: boolean }>()

  useEffect(() => {
    onLeaving((leave, kept) => {
      void fetch().then((arrived) => {
        if (arrived) {
          setPending({ leave, kept, open: true })
        } else if (window.confirm(m('leaveTitle'))) {
          leave()
        }
      })
    })

    return () => onLeaving(undefined)
  }, [fetch])

  if (!Confirm || !pending) {
    return null
  }
  const close = () => setPending({ ...pending, open: false })

  return (
    <Confirm
      open={pending.open}
      title={m('leaveTitle')}
      hint={m(pending.kept ? 'leaveKept' : 'leaveHint')}
      cancel={m('stay')}
      confirm={m('leave')}
      onCancel={close}
      onConfirm={() => {
        close()
        pending.leave()
      }}
    />
  )
}
