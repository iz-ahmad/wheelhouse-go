# 011. Look and motion

Date: 2026-12-26

## Context

The first screens were plain: system fonts, thin lines and nothing that moved. People judge an admin panel by its defaults, and every application gets these. The Content Security Policy allows no inline styles without the nonce, and the interface has a size budget.

## Options

- **A component kit with its own styles.** Quick to look finished, but large, hard to brand, and most write inline styles.
- **An animation library.** Handles leaving elements well, and adds 30 KB or more for a few fades.
- **Our own tokens and a few shared CSS classes, with the browser's transitions.** More to write, nothing to load.

## Decision

The third.

- Colors, shadows and durations are CSS variables. `card`, `btn`, `field` and `menu` are classes, so the pages the server writes look the same as the ones React draws, without a script.
- The default accent is indigo `#4f46e5`. A brand's own color is kept in the dark theme when white reads on it and it stands out from the page. Icons and lines get a lighter shade of it.
- Inter comes from the panel's own address, as one variable font per script, and a page loads only the scripts it uses. English loads 47 KB. All of them add 316 KB to the binary.
- Motion is CSS: 120 ms for what is pressed or opened, 200 ms for what slides. Both become zero for anyone who asks for less motion. A loading state waits 150 ms, so a quick answer never flashes one.
- One small tooltip replaces the library's. It took 32 KB off the list's script, from 138 KB to 106 KB.
- A notice floats under the top bar, so the page doesn't move for it. It closes by itself after 4 seconds, and waits while it is pointed at or has focus. The application sets the time or keeps notices open (`Config.Notices`). A notice that asks the reader to act never closes by itself.
- Every popup moves in and out, on its first opening too: one whose script has just arrived is mounted closed and opened a frame later, and one that closes stays until it has moved out.
- Selects stay native. Where the browser lets an open list be styled it matches our menus, and elsewhere it is the system's.

## Consequences

- An application that replaces the sign-in page can use the shared classes, so renaming one is a breaking change.
- Firefox shows its own open list for a select.
- A script outside the bundled ones falls back to the system's font.
- The visual snapshots change with every change of the tokens.
