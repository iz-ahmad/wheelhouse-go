import type { ApiAction } from '../api/queries'
import { Icon } from '../ui/Icon'
import type { MenuEntry } from './ActionMenu'

export const entry = (action: ApiAction, pick: (from: HTMLElement | null) => void): MenuEntry => ({
  label: action.label,
  icon: action.icon === '' ? undefined : <Icon name={action.icon} className="size-4 shrink-0" />,
  danger: action.danger,
  pick,
})
