# golego

Multi-module Go library (`aip/lite`, `aip/standard`, `scalar`, `component/gorm`, `component/kratos`) with a zero-dependency root module.

## Module Boundaries & Verification

- Keep each submodule's external dependencies isolated inside its own `go.mod`; root `go.mod` stays dependency-free.
- Run commands with `GOWORK=off` so `go.work` never masks broken module boundaries.
- Before finishing any change, format with `gofmt` and pass `make check` (`make test` + `make lint` against `.golangci.yaml` v2). For concurrency or shared-state changes, also pass `make test-race`.

## Design & Reference Pointers

- Modifying `aip/lite` (filter syntax, declarations, sorting, or GORM adapter): read `docs/aip/lite_design.md` and `aip/lite/README.md`.
- Modifying `aip/standard`: read `aip/standard/README.md`.
- Modifying `scalar` or `scalar/handler`: read `docs/scalar/design.md`.

## Coding Conventions

- **Defensive copying & concurrent reuse**: Clone caller-supplied slices and maps inside option constructors (`With*`, `Declare*`, `List*`) so constructed registries (`Declarations`, `Handler`, `FieldMap` scopes) are immutable and safe for concurrent use.
- **Fail-fast, non-redundant validation**: Validate configuration constraints once at construction time (`NewDeclarations`, `Register*`). Delegate shared runtime checks to the single canonical entry point instead of repeating identical nil/initialization guards in thin wrappers.
- **Functional options**: Do not add nil checks on functional option callbacks (`opts ...*Option`); callers are responsible for passing non-nil options.
- **Dialect decoupling**: Keep query parsing and allowlist validation in core packages (`aip/lite`, `aip/standard`); keep `dialect/gorm` focused on SQL translation. Treat `FieldMap` strictly as column mapping, never as a security allowlist.
- **Commits**: Use Conventional Commits in Chinese (e.g., `feat(aip/lite): ...`, `fix: ...`, `refactor: ...`).
