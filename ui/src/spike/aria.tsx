import { useState } from 'react'
import {
  Autocomplete,
  Button,
  ComboBox,
  Dialog,
  DialogTrigger,
  Heading,
  I18nProvider,
  Input,
  Label,
  ListBox,
  ListBoxItem,
  Menu,
  MenuItem,
  MenuTrigger,
  Modal,
  ModalOverlay,
  Popover,
  SearchField,
  Select,
  SelectValue,
  Text,
  Tooltip,
  TooltipTrigger,
  UNSTABLE_Toast as Toast,
  UNSTABLE_ToastContent as ToastContent,
  UNSTABLE_ToastQueue as ToastQueue,
  UNSTABLE_ToastRegion as ToastRegion,
  useFilter,
} from 'react-aria-components'
import { authors, button, item, panel, statuses } from './shared'

const queue = new ToastQueue<{ title: string }>()

export default function Aria() {
  const [chosen, setChosen] = useState('')
  const { contains } = useFilter({ sensitivity: 'base' })
  return (
    <I18nProvider locale={document.documentElement.dir === 'rtl' ? 'ar' : 'en'}>
      <DialogTrigger>
        <Button className={button}>Open dialog</Button>
        <ModalOverlay className="fixed inset-0 bg-black/40">
          <Modal className={`${panel} fixed start-4 end-4 top-20 mx-auto max-w-sm`}>
            <Dialog>
              <Heading slot="title">Edit record</Heading>
              <label>
                Name <input className="border" />
              </label>
              <Button slot="close" className={button}>
                Close
              </Button>
            </Dialog>
          </Modal>
        </ModalOverlay>
      </DialogTrigger>

      <Select placeholder="Choose" onChange={(v) => setChosen(String(v))}>
        <Label>Status</Label>
        <Button className={button}>
          <SelectValue />
        </Button>
        <Popover className={panel}>
          <ListBox>
            {statuses.map((s) => (
              <ListBoxItem key={s} id={s} className={item}>
                {s}
              </ListBoxItem>
            ))}
          </ListBox>
        </Popover>
      </Select>

      <ComboBox onChange={(v) => v && setChosen(String(v))}>
        <Label>Author</Label>
        <Input className="border" />
        <Popover className={panel}>
          <ListBox>
            {authors.map((a) => (
              <ListBoxItem key={a} id={a} className={item}>
                {a}
              </ListBoxItem>
            ))}
          </ListBox>
        </Popover>
      </ComboBox>

      <Select aria-label="Editor" placeholder="Pick an editor" onChange={(v) => setChosen(String(v))}>
        <Button className={button}>
          <SelectValue />
        </Button>
        <Popover className={panel}>
          <Autocomplete filter={contains}>
            <SearchField aria-label="Search editors" autoFocus>
              <Input className="border" />
            </SearchField>
            <ListBox renderEmptyState={() => 'No match'}>
              {authors.map((a) => (
                <ListBoxItem key={a} id={a} className={item}>
                  {a}
                </ListBoxItem>
              ))}
            </ListBox>
          </Autocomplete>
        </Popover>
      </Select>

      <TooltipTrigger delay={0}>
        <Button className={button}>Save</Button>
        <Tooltip className={panel}>Save the record</Tooltip>
      </TooltipTrigger>

      <DialogTrigger>
        <Button className={button}>Filters</Button>
        <Popover className={panel}>
          <Dialog aria-label="Filter records">
            <label>
              <input type="checkbox" /> Only drafts
            </label>
          </Dialog>
        </Popover>
      </DialogTrigger>

      <MenuTrigger>
        <Button className={button}>Actions</Button>
        <Popover className={panel}>
          <Menu onAction={(key) => setChosen(String(key))}>
            {['Duplicate', 'Delete'].map((action) => (
              <MenuItem key={action} id={action} className={item}>
                {action}
              </MenuItem>
            ))}
          </Menu>
        </Popover>
      </MenuTrigger>

      <Button className={button} onPress={() => queue.add({ title: 'Record saved' })}>
        Show toast
      </Button>
      <ToastRegion queue={queue} className="fixed bottom-4 end-4">
        {({ toast }) => (
          <Toast toast={toast} className={panel}>
            <ToastContent>
              <Text slot="title">{toast.content.title}</Text>
            </ToastContent>
            <Button slot="close" aria-label="Dismiss" className={button}>
              Dismiss
            </Button>
          </Toast>
        )}
      </ToastRegion>
      <output>Chose: {chosen}</output>
    </I18nProvider>
  )
}
