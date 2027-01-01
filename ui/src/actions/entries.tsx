import type { ApiAction } from '../api/queries'
import { Icon } from '../ui/Icon'
import type { MenuEntry } from './ActionMenu'

/** With a reason, the entry says why it can't be chosen. */
export const entry = (action: ApiAction, pick: (from: HTMLElement | null) => void, reason?: string): MenuEntry => ({
  label: action.label,
  icon: action.icon === '' ? undefined : <Icon name={action.icon} className="size-4 shrink-0" />,
  danger: action.danger,
  ...(reason === undefined ? { pick } : { reason }),
})
