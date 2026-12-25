import { Menu } from '@base-ui/react/menu'
import { CheckIcon, MonitorIcon, MoonIcon, SunIcon } from 'lucide-react'
import type { Meta, Preferences } from '../api/queries'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'

const themes = [
  { value: 'system', label: 'themeSystem', icon: MonitorIcon },
  { value: 'light', label: 'themeLight', icon: SunIcon },
  { value: 'dark', label: 'themeDark', icon: MoonIcon },
] as const

interface Props {
  user: Meta['user']
  theme: Preferences['theme']
  onTheme: (theme: Preferences['theme']) => void
  notSaved: boolean
}

export function UserMenu({ user, theme, onTheme, notSaved }: Props) {
  const name = user.name || user.email

  return (
    <Menu.Root>
      <Menu.Trigger className={buttonClass('quiet')}>
        <span aria-hidden="true" className="flex size-6 items-center justify-center rounded-full bg-sunken text-xs font-semibold">
          {initials(name)}
        </span>
        <span className="max-w-40 truncate max-sm:sr-only">{name}</span>
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="end" sideOffset={4} className="z-20">
          <Menu.Popup className="min-w-56 rounded-md border border-line bg-page p-1 shadow-lg">
            <Menu.Group className="border-b border-line px-2 py-1.5">
              <Menu.GroupLabel className="font-semibold wrap-anywhere">{name}</Menu.GroupLabel>
              <p className="text-muted wrap-anywhere">{user.email}</p>
            </Menu.Group>
            <Menu.RadioGroup value={theme} onValueChange={onTheme} className="pt-1">
              <Menu.GroupLabel className="px-2 py-1 text-xs font-semibold text-muted">{m('theme')}</Menu.GroupLabel>
              {themes.map(({ value, label, icon: Drawn }) => (
                <Menu.RadioItem
                  key={value}
                  value={value}
                  className="flex min-h-8 cursor-pointer items-center gap-2 rounded-md px-2 data-highlighted:bg-sunken"
                >
                  <Drawn aria-hidden="true" className="size-4" />
                  <span className="grow">{m(label)}</span>
                  <Menu.RadioItemIndicator>
                    <CheckIcon aria-hidden="true" className="size-4" />
                  </Menu.RadioItemIndicator>
                </Menu.RadioItem>
              ))}
            </Menu.RadioGroup>
            {notSaved && (
              <Menu.Group>
                <output className="block max-w-56 px-2 py-1.5 text-danger">{m('notSaved')}</output>
              </Menu.Group>
            )}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  )
}

function initials(name: string): string {
  return name
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => Array.from(word)[0]?.toUpperCase() ?? '')
    .join('')
}
