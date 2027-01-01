import { useEffect, useState } from 'react'
import { useOnDemand } from '../../shell/onDemand'
import type { Option } from './BelongsTo'

const load = () => import('../../relations/RecordDialog')

interface Props {
  /** The resource the record is made in. */
  slug: string
  locale: string
  returnTo: () => HTMLElement | null
  onMade: (option: Option) => void
  /** Called once the dialog has moved out. */
  onClosed: () => void
}

/** A new related record's form, over the form that picks it. */
export function NewRecord({ slug, locale, returnTo, onMade, onClosed }: Props) {
  const [open, setOpen] = useState(true)
  const [Dialog, , ask] = useOnDemand(load)
  useEffect(() => {
    void ask().then((arrived) => arrived || onClosed())
  }, [ask, onClosed])

  return (
    Dialog && (
      <Dialog
        slug={slug}
        locale={locale}
        open={open}
        returnTo={returnTo}
        onMade={onMade}
        onClose={() => setOpen(false)}
        onClosed={onClosed}
      />
    )
  )
}
