import { Combobox } from '@base-ui/react/combobox'
import { CSPProvider } from '@base-ui/react/csp-provider'
import { Dialog } from '@base-ui/react/dialog'
import { DirectionProvider } from '@base-ui/react/direction-provider'
import { Menu } from '@base-ui/react/menu'
import { Popover } from '@base-ui/react/popover'
import { Select } from '@base-ui/react/select'
import { Toast } from '@base-ui/react/toast'
import { Tooltip } from '@base-ui/react/tooltip'
import { useState } from 'react'
import { authors, button, item, nonce, panel, statuses } from './shared'

function Toasts() {
  const toasts = Toast.useToastManager()
  return (
    <>
      <button type="button" className={button} onClick={() => toasts.add({ title: 'Record saved' })}>
        Show toast
      </button>
      <Toast.Portal>
        <Toast.Viewport className="fixed bottom-4 end-4">
          {toasts.toasts.map((toast) => (
            <Toast.Root key={toast.id} toast={toast} className={panel}>
              <Toast.Title />
              <Toast.Close className={button}>Dismiss</Toast.Close>
            </Toast.Root>
          ))}
        </Toast.Viewport>
      </Toast.Portal>
    </>
  )
}

export default function Base() {
  const [chosen, setChosen] = useState('')
  return (
    <CSPProvider nonce={nonce}>
      <DirectionProvider direction={document.documentElement.dir === 'rtl' ? 'rtl' : 'ltr'}>
        <Toast.Provider>
          <Dialog.Root>
            <Dialog.Trigger className={button}>Open dialog</Dialog.Trigger>
            <Dialog.Portal>
              <Dialog.Backdrop className="fixed inset-0 bg-black/40" />
              <Dialog.Popup className={`${panel} fixed start-4 end-4 top-20 mx-auto max-w-sm`}>
                <Dialog.Title>Edit record</Dialog.Title>
                <label>
                  Name <input className="border" />
                </label>
                <Dialog.Close className={button}>Close</Dialog.Close>
              </Dialog.Popup>
            </Dialog.Portal>
          </Dialog.Root>

          <Select.Root items={statuses.map((s) => ({ value: s, label: s }))} onValueChange={(v) => setChosen(String(v))}>
            <Select.Label>Status</Select.Label>
            <Select.Trigger className={button}>
              <Select.Value placeholder="Choose" />
            </Select.Trigger>
            <Select.Portal>
              <Select.Positioner>
                <Select.Popup className={panel}>
                  <Select.List>
                    {statuses.map((s) => (
                      <Select.Item key={s} value={s} className={item}>
                        <Select.ItemText>{s}</Select.ItemText>
                      </Select.Item>
                    ))}
                  </Select.List>
                </Select.Popup>
              </Select.Positioner>
            </Select.Portal>
          </Select.Root>

          <Combobox.Root items={authors} onValueChange={(v) => setChosen(String(v))}>
            <label>
              Author <Combobox.Input className="border" />
            </label>
            <Combobox.Portal>
              <Combobox.Positioner>
                <Combobox.Popup className={panel}>
                  <Combobox.Empty>No match</Combobox.Empty>
                  <Combobox.List>
                    {(author: string) => (
                      <Combobox.Item key={author} value={author} className={item}>
                        {author}
                      </Combobox.Item>
                    )}
                  </Combobox.List>
                </Combobox.Popup>
              </Combobox.Positioner>
            </Combobox.Portal>
          </Combobox.Root>

          <Combobox.Root items={authors} onValueChange={(v) => setChosen(String(v))}>
            <Combobox.Trigger className={button} aria-label="Editor">
              <Combobox.Value placeholder="Pick an editor" />
            </Combobox.Trigger>
            <Combobox.Portal>
              <Combobox.Positioner>
                <Combobox.Popup className={panel} aria-label="Choose an editor">
                  <Combobox.Input className="border" aria-label="Search editors" />
                  <Combobox.Empty>No match</Combobox.Empty>
                  <Combobox.List>
                    {(author: string) => (
                      <Combobox.Item key={author} value={author} className={item}>
                        {author}
                      </Combobox.Item>
                    )}
                  </Combobox.List>
                </Combobox.Popup>
              </Combobox.Positioner>
            </Combobox.Portal>
          </Combobox.Root>

          <Tooltip.Provider delay={0}>
            <Tooltip.Root>
              <Tooltip.Trigger className={button}>Save</Tooltip.Trigger>
              <Tooltip.Portal>
                <Tooltip.Positioner>
                  <Tooltip.Popup className={panel}>Save the record</Tooltip.Popup>
                </Tooltip.Positioner>
              </Tooltip.Portal>
            </Tooltip.Root>
          </Tooltip.Provider>

          <Popover.Root>
            <Popover.Trigger className={button}>Filters</Popover.Trigger>
            <Popover.Portal>
              <Popover.Positioner>
                <Popover.Popup className={panel}>
                  <Popover.Title>Filter records</Popover.Title>
                  <label>
                    <input type="checkbox" /> Only drafts
                  </label>
                </Popover.Popup>
              </Popover.Positioner>
            </Popover.Portal>
          </Popover.Root>

          <Menu.Root>
            <Menu.Trigger className={button}>Actions</Menu.Trigger>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup className={panel}>
                  {['Duplicate', 'Delete'].map((action) => (
                    <Menu.Item key={action} className={item} onClick={() => setChosen(action)}>
                      {action}
                    </Menu.Item>
                  ))}
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>

          <Toasts />
          <output>Chose: {chosen}</output>
        </Toast.Provider>
      </DirectionProvider>
    </CSPProvider>
  )
}
