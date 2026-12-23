# 001. Validating forms built at run time

Date: 2026-12-23

## Context

A resource's form is described in Go values, and which fields it has can depend on the request. The framework validates into struct types, with rules that point at their fields. The panel must give the same messages, translations and live validation (Precognition) as the rest of the application.

## Options

- **Build a struct type with `reflect.StructOf` and hand it to `Request.ValidateInto`.** All of the framework's behavior, at the cost of some reflection.
- **Run `validation.Rule` values over a map ourselves.** A second validation engine: messages, translations, dot paths, implicit rules and Precognition would all have to be copied and kept in step.
- **Generate a form struct per resource.** A code generation step for every application.

## Decision

The first. The spike passed, so the second isn't needed. `internal/forms` builds one struct type per form and passes rules through `validation.FieldRules`.

Found on v0.5.0, each with a test:

- **One type per form, never per request.** Go never frees a type made at run time, so a type per set of visible fields would grow without bound. Hidden fields are left out of the rules, not out of the type.
- **A hidden field's input is still type-checked**, rules or not. `Form.Validate` replaces it with `Request.Transform` before binding, and the replacement is what the rest of the request reads.
- **Only single values can be replaced.** A hidden scalar becomes null. A hidden list or map keeps its shape, with each value in it replaced by the empty value of its type, because the framework refuses a null item ("The tags.0 field is required").
- **An object or list sent where one value belongs in a hidden field still answers 422.** Nothing is stored either way, so this stays.
- **Field names must not contain dots** (the framework panics), so names are limited to `^[a-z][a-z0-9_]*$`.

## Consequences

- Rules, custom rules, messages, translations, `rule.Unique` and live validation work as they do in the application's own forms.
- A form's values come back as a map keyed by field name, holding only visible fields: input the form doesn't declare can't reach a record.
