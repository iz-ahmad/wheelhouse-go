import { Dialog, Direction, DropdownMenu, Popover, Select, Toast, Tooltip } from 'radix-ui'
import { useState } from 'react'
import { button, item, nonce, panel, statuses } from './shared'

// Radix's scroll lock and Select read the nonce from here.
;(window as { __webpack_nonce__?: string }).__webpack_nonce__ = nonce

export default function Radix() {
  const [chosen, setChosen] = useState('')
  const [toast, setToast] = useState(false)
  return (
    <Direction.Provider dir={document.documentElement.dir === 'rtl' ? 'rtl' : 'ltr'}>
      <Toast.Provider>
        <Dialog.Root>
          <Dialog.Trigger className={button}>Open dialog</Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className="fixed inset-0 bg-black/40" />
            <Dialog.Content className={`${panel} fixed start-4 end-4 top-20 mx-auto max-w-sm`} aria-describedby={undefined}>
              <Dialog.Title>Edit record</Dialog.Title>
              <label>
                Name <input className="border" />
              </label>
              <Dialog.Close className={button}>Close</Dialog.Close>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>

        <label htmlFor="status">Status</label>
        <Select.Root onValueChange={setChosen}>
          <Select.Trigger id="status" className={button}>
            <Select.Value placeholder="Choose" />
          </Select.Trigger>
          <Select.Portal>
            <Select.Content className={panel}>
              <Select.Viewport nonce={nonce}>
                {statuses.map((s) => (
                  <Select.Item key={s} value={s} className={item}>
                    <Select.ItemText>{s}</Select.ItemText>
                  </Select.Item>
                ))}
              </Select.Viewport>
            </Select.Content>
          </Select.Portal>
        </Select.Root>

        <p>Radix has no combobox.</p>

        <Tooltip.Provider delayDuration={0}>
          <Tooltip.Root>
            <Tooltip.Trigger className={button}>Save</Tooltip.Trigger>
            <Tooltip.Portal>
              <Tooltip.Content className={panel}>Save the record</Tooltip.Content>
            </Tooltip.Portal>
          </Tooltip.Root>
        </Tooltip.Provider>

        <Popover.Root>
          <Popover.Trigger className={button}>Filters</Popover.Trigger>
          <Popover.Portal>
            <Popover.Content className={panel} aria-label="Filter records">
              <label>
                <input type="checkbox" /> Only drafts
              </label>
            </Popover.Content>
          </Popover.Portal>
        </Popover.Root>

        <DropdownMenu.Root>
          <DropdownMenu.Trigger className={button}>Actions</DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content className={panel}>
              {['Duplicate', 'Delete'].map((action) => (
                <DropdownMenu.Item key={action} className={item} onSelect={() => setChosen(action)}>
                  {action}
                </DropdownMenu.Item>
              ))}
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>

        <button type="button" className={button} onClick={() => setToast(true)}>
          Show toast
        </button>
        <Toast.Root open={toast} onOpenChange={setToast} className={panel}>
          <Toast.Title>Record saved</Toast.Title>
          <Toast.Close className={button}>Dismiss</Toast.Close>
        </Toast.Root>
        <Toast.Viewport className="fixed bottom-4 end-4" />
        <output>Chose: {chosen}</output>
      </Toast.Provider>
    </Direction.Provider>
  )
}
