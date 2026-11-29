# Liberty Shared Contracts

Versioned JSON Schema files under `schemas/` are the source of truth for the
Native Go client and Python Runner. Historical JSON fixtures remain available
for compatibility tests. The retired client's TypeScript outputs and generator
have been removed.

After a schema change, run from the repository root:

```sh
pnpm native:contracts:generate
pnpm native:contracts:check
```

The generator embeds schemas under `apps/native/internal/contracts/`. Go domain
DTOs and adapters must also be checked against changed fields: schema generation
does not automatically update every consumer. Review local, remote, persisted
snapshot and export paths together. Do not hand-edit generated destinations.
See [native architecture](../../docs/architecture/native-desktop-architecture.md)
and the [development guide](../../docs/development.md) for verification boundaries.
