# 021. Relationships

Date: 2027-01-01

## Context

Records are related in many ways, and the panel has to show and change those links without showing or changing anything a policy hides. A related resource already says, in one place, which of its records a user sees.

## Options

Reading a parent's related records:

- **The framework's relationship loading.** It knows every kind, but it starts from the parent, so the related policy's scope, search, sorting and paging would have to be rebuilt on top of it.
- **The related resource's own list with one more condition.** The scope and trash rule apply as they do everywhere, and a table is paged and searched like any list. The condition has to follow the framework's key rules for each kind.

Who may change a link:

- **The related record's abilities.** Anyone who could edit a role could then give it to any member.
- **The parent's `Update`.** What a member holds is part of the member.

What a `morph_to` may point at:

- **Any model that implements its interface.** Nothing would say which records a user may pick.
- **Those of them with a resource**, whose policy decides.

## Decision

- A table is the related resource's list with a condition, `via`, applied inside the policy's scope. The condition mirrors the framework's key rules, and a contract test compares it with `model.Related`. A `via` that can't be applied is refused, never ignored.
- Writes to join rows go through the framework's functions on the parent, and the one record of an `of_many` relationship is picked by the framework.
- Changing a link needs the parent's `Update`, checked again on the locked parent. A record made under a parent gets its keys from the parent, never from the request.
- A many-to-many without columns of its own is a field of the form; one with them is a table. A save never detaches a record the user can't see.
- A `morph_to` offers the models that have a resource. Its value travels as the resource's slug and the key, so a request never names a Go type.
- Tables are derived, and `Relations` replaces them.

## Consequences

- A new kind of relationship in the framework needs its condition written here.
- A related model needs a resource, even if nobody opens it from the menu.
- Related records can't be filtered or selected in bulk inside a table.
- Nothing sorts or filters by a `morph_to`, since its records are in several tables.
