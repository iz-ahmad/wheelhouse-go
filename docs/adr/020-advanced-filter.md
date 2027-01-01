# 020. Advanced filter

Date: 2026-12-30

## Context

A list's filters are combined with "and", one per column. People also need "or", opposites, and conditions on related records. What they ask narrows lists, totals, exports and bulk runs, deletes among them.

## Options

A condition that can't be read, such as one naming a removed column:

- **Leave it out, as a filter is.** An old link still opens. But the list, and a delete over all of it, then holds more than was asked for.
- **Refuse the whole expression.**

Writing it in the address:

- **A small query language.** Readable, but it needs a parser, escaping and its own error messages.
- **Nested parameters**, such as `where[any][0][field]`. No parser, but long, and the standard library doesn't read them.
- **JSON in one parameter.**

A condition on related records:

- **A join.** Records repeat, and the related policy's scope has to be rewritten into the list's query.
- **A correlated subquery.** One row per record, but the scope still has to be tied to the outer table.
- **A subquery of keys**, built from the related resource's own scoped query: the record's key is in it, or isn't.

## Decision

- Whatever can't be applied and would widen the list is refused: a part that can't be read, a key given twice, or a record that "none of" names and the user can't see.
- An expression is applied whole or refused whole, with a message. This holds in a list, an export, a run and a queued job, which ends with the message.
- It is `{"all": […]}` or `{"any": […]}` of `[field, comparison, value…]` and groups, in `where`. A saved view keeps it as part of its address.
- Related records are counted and matched through a subquery that starts from the related resource's query, so its policy and trash rules apply. A count takes distinct keys.
- The fields come from the list's filters, columns and relationships. Nothing is declared.

## Consequences

- A saved view that names something gone has to be rebuilt or cleared.
- The whole expression is one group beside the policy's scope, so no "or" in it reaches outside.
- "Contains" and "lacks" use one `like` expression of the panel's, so that they are exact opposites. A change in how the framework matches text isn't followed.
- A queued export or run keeps the expression and the records its pickers matched, and stops if it reads differently when the job runs, related policies included.
- Related conditions and counts read the related table, and text conditions read the list's.
