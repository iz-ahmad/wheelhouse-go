# 019. Exports

Date: 2026-12-29

## Context

People take lists into a spreadsheet. A file can hold far more than a page, is read by programs that run formulas, and its download can fail half way.

## Options

Reading the records:

- **One query, read as a stream.** The least work for the database, but the connection is held as long as the download lasts, and relationships are read record by record.
- **Page by page in the list's order.** Simple, but a sort without an index sorts the table once a page, and a record added meanwhile moves the rest.
- **Keys first, then records by key.** One sorted read of the keys, then 500 records at a time.

Sending the file:

- **A link to it.** The browser saves it, but a refusal is a page of its own, the request is a GET that any site can start, and a file cut short can look whole.
- **A POST from the page**, which saves the answer.

Writing it:

- **Into the response as records are read.** Nothing on disk, but a failure or a stopping server ends the file early, and behind a proxy that speaks HTTP/1.0 to the application it looks whole.
- **To a temporary file, then sent with its length.**

Values:

- **Everything as text.** Nothing is misread, and nothing can be summed.
- **Typed where Excel can hold it.**

Formulas in text:

- **An apostrophe in front everywhere.** Safe, but it changes the value in Excel too.
- **An apostrophe in CSV, and Excel's text mark in a workbook.**

## Decision

- The keys of everything that matches are read first, in the list's order, then the records by key, 500 at a time, each batch written before the next. A record added meanwhile can't shift the rest, and one deleted or moved out of the scope meanwhile is left out.
- An export is a POST. It is under CSRF and a refusal shows on the page as a message.
- The file is written whole before any of it is sent, so a failure is a message and a transfer that stops short of the length is an error.
- In Excel, numbers, dates, dates with time and true or false are typed. A whole or decimal number over 15 digits, and a date before March 1900 or after 9999, is text. A floating point number is rounded to 15 digits.
- In CSV, text that starts like a formula gets an apostrophe, unless it is a plain number, and so does such a start after a semicolon, a tab or a line break. In Excel it is marked as text and left as it is, also after someone edits the cell.

## Consequences

- The keys of an export are held in memory: about 60 MB for a million.
- A search exports in the list's default order. Best match is known for 1,000 records only.
- The page holds the whole file before the browser saves it.
- An export needs room for the file in the temporary folder.
- The Excel file is written by the panel itself, with the standard library. It writes one plain sheet and reads none.
