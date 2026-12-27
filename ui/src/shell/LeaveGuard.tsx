import { useEffect, useState } from 'react'
import { m } from '../messages'
import { useOnDemand } from './onDemand'
import { onLeaving, type Why } from './unsaved'

const load = () => import('../ui/Confirm')

export function LeaveGuard() {
  const [Confirm, fetch] = useOnDemand(load)
  const [pending, setPending] = useState<{ leave: () => void; kept: boolean; why: Why | undefined; open: boolean }>()

  useEffect(() => {
    onLeaving((leave, kept, why) => {
      void fetch().then((arrived) => {
        if (arrived) {
          setPending({ leave, kept, why, open: true })
        } else if (window.confirm(why?.title ?? m('leaveTitle'))) {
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
      title={pending.why?.title ?? m('leaveTitle')}
      hint={pending.why?.hint ?? m(pending.kept ? 'leaveKept' : 'leaveHint')}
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
