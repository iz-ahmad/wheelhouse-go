import { ChevronDownIcon } from 'lucide-react'
import type { ComponentProps } from 'react'

/** A native select drawn like the other fields. It is as wide as its box. */
export function SelectBox({ className = '', ...props }: ComponentProps<'select'>) {
  return (
    <span className="relative block">
      <select className={`field select-box ${className}`} {...props} />
      <ChevronDownIcon aria-hidden="true" className="pointer-events-none absolute inset-y-0 end-2.5 my-auto size-4 text-muted" />
    </span>
  )
}
