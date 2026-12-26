import { Menu } from '@base-ui/react/menu'
import { CheckIcon, LogOutIcon, MonitorIcon, MoonIcon, SunIcon } from 'lucide-react'
import type { Ref } from 'react'
import type { Meta, Preferences } from '../api/queries'
import { m } from '../messages'
import { signOut } from './signOut'
import { leaving } from './unsaved'
import { UserFace, userButtonClass } from './UserButton'

const themes = [
  { value: 'system', label: 'themeSystem', icon: MonitorIcon },
  { value: 'light', label: 'themeLight', icon: SunIcon },
  { value: 'dark', label: 'themeDark', icon: MoonIcon },
] as const

export interface UserMenuProps {
  defaultOpen: boolean
  triggerRef: Ref<HTMLButtonElement>
  user: Meta['user']
  theme: Preferences['theme']
  onTheme: (theme: Preferences['theme']) => void
  notSaved: boolean
  /** Where signing out posts to, or '' when the panel doesn't offer it. */
  signOutTo: string
}

export default function UserMenu({ defaultOpen, triggerRef, user, theme, onTheme, notSaved, signOutTo }: UserMenuProps) {
  const name = user.name || user.email

  return (
    <Menu.Root defaultOpen={defaultOpen}>
      <Menu.Trigger ref={triggerRef} className={userButtonClass}>
        <UserFace user={user} />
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
            {signOutTo !== '' && (
              <>
                <Menu.Separator className="my-1 h-px bg-line" />
                <Menu.Item
                  className="flex min-h-8 cursor-pointer items-center gap-2 rounded-md px-2 data-highlighted:bg-sunken"
                  onClick={() => leaving(() => signOut(signOutTo))}
                >
                  <LogOutIcon aria-hidden="true" className="size-4" />
                  {m('signOut')}
                </Menu.Item>
              </>
            )}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  )
}
