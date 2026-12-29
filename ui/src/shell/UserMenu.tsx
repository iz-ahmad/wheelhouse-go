import { Menu } from '@base-ui/react/menu'
import { CheckIcon, FileDownIcon, KeyboardIcon, LogOutIcon, MonitorIcon, MoonIcon, SunIcon } from 'lucide-react'
import { type Ref, useState } from 'react'
import { Link, useLocation } from 'wouter'
import type { Meta, Preferences } from '../api/queries'
import { m } from '../messages'
import { useArrived } from '../ui/motion'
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
  /** There is an Exports page to go to. */
  exports: boolean
  onShortcuts: () => void
}

export default function UserMenu({ defaultOpen, triggerRef, user, theme, onTheme, notSaved, signOutTo, exports, onShortcuts }: UserMenuProps) {
  const name = user.name || user.email
  const arrived = useArrived()
  const [open, setOpen] = useState(defaultOpen)
  const [location] = useLocation()
  // The new page's heading takes the focus, which the closing menu mustn't take back.
  const [toPage, setToPage] = useState(false)

  return (
    <Menu.Root
      open={arrived && open}
      onOpenChange={(next) => {
        if (next) setToPage(false)
        setOpen(next)
      }}
    >
      <Menu.Trigger ref={triggerRef} className={userButtonClass}>
        <UserFace user={user} />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="end" sideOffset={4} className="z-20">
          <Menu.Popup finalFocus={toPage ? false : undefined} className="menu pop min-w-56 p-1">
            <Menu.Group className="border-b border-line px-2 py-1.5">
              <Menu.GroupLabel className="font-semibold wrap-anywhere">{name}</Menu.GroupLabel>
              <p className="text-muted wrap-anywhere">{user.email}</p>
            </Menu.Group>
            <Menu.Group className="border-b border-line py-1">
              {exports && (
                <Menu.LinkItem
                  render={<Link href="/exports" />}
                  closeOnClick
                  onClick={() => setToPage(location !== '/exports')}
                  className="menu-item"
                >
                  <FileDownIcon aria-hidden="true" className="size-4" />
                  {m('exportList')}
                </Menu.LinkItem>
              )}
              <Menu.Item className="menu-item" onClick={onShortcuts}>
                <KeyboardIcon aria-hidden="true" className="size-4" />
                {m('keyboardShortcuts')}
              </Menu.Item>
            </Menu.Group>
            <Menu.RadioGroup value={theme} onValueChange={onTheme} className="pt-1">
              <Menu.GroupLabel className="px-2 py-1 text-xs font-semibold text-muted">{m('theme')}</Menu.GroupLabel>
              {themes.map(({ value, label, icon: Drawn }) => (
                <Menu.RadioItem
                  key={value}
                  value={value}
                  className="menu-item"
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
                  className="menu-item"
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
