# 016. Editing in place

Date: 2026-12-29

## Context

Changing a status or a stock count meant opening the record, saving and going back. A list should change one value where it shows it, without a second set of rules, a way around the policy, or one person overwriting what another just did.

## What we checked

| Question | Result |
| --- | --- |
| Saving one field with a partial `PUT` | Won't do: an input that isn't sent counts as emptied |
| Checking a completed form with the framework's validation | Validation reads the input the router parsed, which every copy of a request shares. A new request over a copy of the HTTP request reads the completed body |
| Editing from what a row shows | Not enough: `Display` may have changed the text, so the editor reads the record |
| The list's script | 122,607 bytes gzipped, 2.4 kB more. The editor and the inputs load on demand |

## Options

- **Make a column editable by itself, or from the form's field.** A column of its own would need its label, options and rules a second time.
- **Save with a partial update, or with the whole form filled in by the server.** A partial update would be a second way into the rules.
- **Guard with the record's version, or with the value the person saw.** A version refuses an edit of the stock because someone renamed the product.
- **Ask what each row's record allows when listing, or when a cell is reached.** When listing runs the policy for every row.

## Decision

- `Editable()` needs a form field for the same column, and startup says so. Label, options and rules come from that field.
- A list edits toggles, selects, text, e-mail addresses, numbers and decimals.
- `PATCH` sends the new value and the value the person saw. If the field was changed since, the answer is 409 with the value now. Other fields don't matter. An edit that finds the record already holding what was sent answers as saved, so one whose answer was lost can be sent again.
- The server fills in the other inputs from the record and runs the form's update: same rules, lock, scope check and hooks.
- A cell reads the record when it is pointed at or focused. Refused, or hidden by `VisibleWhen`, it stays the same element, drawn as text and marked disabled, so that the focus isn't lost.
- A switch saves at once. Other cells open an editor: Enter saves, Escape cancels, leaving with a change saves. A refused value stays in the editor with the reason, and is said in a notice if the editor goes meanwhile.
- A toggle that can be left unset is a select of three, which the column says (`blank`).
- When a change needs something in another field, the message names it and links to the form.
- A row that no longer matches leaves the list, and a notice says so.

## Consequences

A resource may give a record a page to be read on, `Detail()`, a layout of columns. It is at the record's address, with the form at `/edit`; without one the form stays where it was and `/edit` leads to it, so no address changes. Its pencils save through the same `PATCH`, for every kind of field. There the editor saves only when asked, by Save, Enter or another pencil: it has room for buttons, and saving on leaving would close it when a relationship's picker takes the focus.

An edit reads the whole record and checks what it changes like a save, so it costs what a save costs. A change made from elsewhere is only noticed when saving. A column of a relationship, a date, a long text or an amount of money is changed on the record's own page, or its form.
