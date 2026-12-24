# 006. The API contract

Date: 2026-12-23

## Context

The interface talks to the panel over JSON. Both sides have to agree on shapes, and a change on one side should fail loudly. Most of what the panel will serve (resource schemas, rows) is only known at run time.

## Options

- **Hand-written TypeScript types.** Cheap now, and they drift silently.
- **Types generated from an OpenAPI description of the Go types.** One source, and CI can see drift.
- **A GraphQL or RPC layer.** A second protocol to learn and secure, for one client we ship ourselves.

## Decision

An OpenAPI 3.1 description, generated from `internal/api` by `tools/openapi` and committed. CI regenerates it and fails on a difference.

- It describes the fixed endpoints and the envelope of the dynamic ones, not each application's resources.
- `/api/v1` only grows within a major version: fields and endpoints are added, never removed or retyped.
- Errors are the framework's own shape (`message`, and `errors` on 422).
- 0.1 has no clients but the interface it ships with, so this isn't a public API yet.

The generator is its own module, so its dependencies never reach the `go.sum` of an application that installs the panel.

## Consequences

- Every endpoint is listed in `api.Operations`, and a test keeps that list and the routes the same.
- Changing a shape means running the generator, which the drift check enforces.
