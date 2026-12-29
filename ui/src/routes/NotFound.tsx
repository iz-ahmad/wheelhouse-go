import { Link } from 'wouter'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { buttonClass } from '../ui/Button'
import { State } from '../ui/State'

/** trash is where to look for a deleted record, for who sees the trash. */
export function NotFound({ trash }: { trash?: string | undefined }) {
  const heading = useHeading(m('notFound'))

  return (
    <State
      kind="missing"
      as="h1"
      headingRef={heading}
      title={m('notFound')}
      hint={m('notFoundHint')}
      action={
        <div className="flex flex-wrap justify-center gap-2">
          {trash !== undefined && (
            <Link href={trash} className={buttonClass()}>
              {m('trashLink')}
            </Link>
          )}
          <Link href="/" className={buttonClass()}>
            {m('goHome')}
          </Link>
        </div>
      }
    />
  )
}
