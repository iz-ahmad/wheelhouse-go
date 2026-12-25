import { CircleAlertIcon, InboxIcon, LockIcon, SearchXIcon } from 'lucide-react'
import type { ReactNode, Ref } from 'react'

const icons = { empty: InboxIcon, error: CircleAlertIcon, denied: LockIcon, missing: SearchXIcon }

interface Props {
  kind: keyof typeof icons
  title: string
  hint?: ReactNode
  action?: ReactNode
  /** h1 when the state is the whole page. */
  as?: 'h1' | 'h2'
  headingRef?: Ref<HTMLHeadingElement>
}

export function State({ kind, title, hint, action, as: Heading = 'h2', headingRef }: Props) {
  const Drawn = icons[kind]

  return (
    <div role={kind === 'error' ? 'alert' : undefined} className="appear flex flex-col items-center gap-2 px-6 py-16 text-center">
      <span aria-hidden="true" className="mb-2 flex size-12 items-center justify-center rounded-full bg-sunken text-muted">
        <Drawn className="size-6" />
      </span>
      <Heading ref={headingRef} tabIndex={-1} className="text-base font-semibold wrap-anywhere">
        {title}
      </Heading>
      {hint && <p className="max-w-sm text-muted wrap-anywhere">{hint}</p>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  )
}
