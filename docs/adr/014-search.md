# 014. Searching with a search engine

Date: 2026-12-27

## Context

A list searches its `Searchable` columns in the database. Some applications want typo-tolerant search from Meilisearch or Typesense, which Laravel Go's model search supports. An engine knows nothing of a policy's `Scope`, and its index can be behind the database.

## What we measured

3,000 records that all match, with one team owning the last 10:

| Question | Meilisearch 1.60.2 | Typesense 30.2 |
| --- | --- | --- |
| Keys returned when 2,000 are asked for | 1,000, its own limit | 2,000, in pages of 250 |
| The team's records among the first 1,000 keys | none | all 10, by luck of the order |
| The same with the database's text match added | 10 | 10 |
| Sending 1,000 visible keys as a filter | works | refused: the query is over 4,000 characters |
| An index that doesn't exist | no records and no error | no records and no error |

## Options

- **What the engine is asked for: records, or keys.** Records from an index can't be checked against `Scope`, and may be out of date.
- **Narrowing to what the user may see: a filter in the engine, or our own query.** A filter would copy the policy into the index, where a mistake shows other people's records. Typesense also refuses a long list of keys.
- **A full answer: show only what came back, ask again, or add the text match.** Showing only what came back can show a user nothing. Asking again has no end.
- **An engine that fails: an error, or the database's search.**

## Decision

- The engine returns keys and nothing else. The keys join the list's own query after `Scope`, the tab and the filters, so no total, text or highlight from an index reaches a response.
- A resource opts in with `Meta.EngineSearch`. The tags on a model alone change nothing.
- The engine is asked for at most 1,000 keys and nothing else of its records, in the `Searchable` columns, with every word required. Typesense is told to look at up to 10,000 words for a prefix; by default it looks at a few, and answered 10 of 16.
- With fewer than 1,000 keys, the best match can come first. With 1,000, the text match joins them and the list keeps its own order.
- With no keys, the text match answers. An engine limits how many words a prefix can mean, and an index can be behind.
- After 2 seconds or an error, the database searches, the reply says so and the error is reported.
- Relationship pickers keep the database search: they look at a title, which may not be in the index.

## Consequences

A record that matches only by a typo can be missed when more than 1,000 records match. The best match comes first only when there are fewer. An index that was never filled looks like "no matches", so `wheelhouse:doctor` checks for it.
