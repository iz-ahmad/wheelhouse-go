import { Link } from 'wouter'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { buttonClass } from '../ui/Button'
import { State } from '../ui/State'

export function NotFound() {
  const heading = useHeading(m('notFound'))

  return (
    <State
      kind="missing"
      as="h1"
      headingRef={heading}
      title={m('notFound')}
      hint={m('notFoundHint')}
      action={
        <Link href="/" className={buttonClass()}>
          {m('goHome')}
        </Link>
      }
    />
  )
}
