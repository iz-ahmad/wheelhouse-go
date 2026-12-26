import { m } from '../messages'

const lines = ['w-2/3', 'w-full', 'w-5/6', 'w-full', 'w-3/4', 'w-1/2']

/** The shape of a page that is still loading. */
export function PageSkeleton() {
  return (
    <output className="wait flex flex-col gap-6">
      <span className="sr-only">{m('loading')}</span>
      <span aria-hidden="true" className="skeleton h-8 w-48 max-w-full" />
      <span aria-hidden="true" className="card flex flex-col gap-5 p-5">
        {lines.map((width, index) => (
          <span key={index} className={`skeleton h-4 ${width}`} />
        ))}
      </span>
    </output>
  )
}
