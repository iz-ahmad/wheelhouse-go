# Documentation

Start with the tutorial. The rest is in the order you're likely to need it.

1. [Your first resource](first-resource.md): from a new application to a tested panel.
2. [Installing](installation.md): what the installer changes, and doing it by hand.
3. [Resources](resources.md): lists, forms, policies and the panel's name and color.
4. [Search](search.md): searching lists with Meilisearch or Typesense.
5. [Signing in](sign-in.md): who gets in, and how.
6. [Commands](commands.md): `make-user`, `make-resource` and `doctor`.
7. [Testing your panel](testing.md): what each user sees and may change.

## Why it works this way

Decision records, one for each choice that was hard to make:

- [001. Validation](adr/001-validation.md)
- [002. Assets and the Content Security Policy](adr/002-assets-and-csp.md)
- [003. Model metadata](adr/003-model-metadata.md)
- [004. Policies](adr/004-policy-bridge.md)
- [005. Startup checks](adr/005-startup-checks.md)
- [006. The API contract](adr/006-api-contract.md)
- [007. Resources and policies](adr/007-resources-and-policies.md)
- [008. The list and the interface](adr/008-list-and-interface.md)
- [009. Writes](adr/009-writes.md)
- [010. Sign-in](adr/010-sign-in.md)
- [011. Look and motion](adr/011-look-and-motion.md)
- [012. Setting up an application](adr/012-setup.md)
- [013. Filters, tabs, saved views and columns](adr/013-filters-and-views.md)
- [014. Searching with a search engine](adr/014-search.md)
- [Template](adr/000-template.md) for a new one.

## What each milestone proved

- [M0: foundations](milestones/m0.md)
- [M1: the first whole resource](milestones/m1.md)
