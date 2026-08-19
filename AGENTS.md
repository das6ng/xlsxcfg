# AGENTS.md

## Scope

- This file applies only inside `xlsxcfg/`, the Go module. Also read the workspace root `../AGENTS.md`; it owns the current sibling layout with `openspec/`, `.opencode/`, and `xlsxcfg-gd/` one level above this module.
- Run Go commands from this directory unless you are intentionally testing workspace-level behavior.

## Go CLI

- Module: `github.com/das6ng/xlsxcfg`, Go 1.26. CLI entrypoint is `bin/xlsxcfg/`; core pipeline is `config/proto/xlsx parsing -> app/ -> writer/`.
- Build: `make xlscfg` (target name is misspelled intentionally) or `go build -o build/xlsxcfg ./bin/xlsxcfg`.
- Focused checks:
  - `go test .` for root package parser/config tests.
  - `go test ./tests/` for CLI integration tests.
  - `go test ./tests/<feature>/` for one fixture package.
  - `go test ./...` for the full module.
- `constant/constant.pb.go` and `tests/*.pb.go` are generated. Regenerate with `make constant` or `make test_pb`; both require `protoc` plus the Go plugin.
- Test xlsx fixtures and generated output artifacts are gitignored. Do not assume every fixture is present in a fresh clone.
- Proto field names intentionally use PascalCase and are matched exactly by the parser; do not normalize them to protobuf-style snake_case.
- User schemas are parsed at runtime via `protocompile`; there is no user-facing `protoc` generation step.
