---
name: update-client-library-version
description: Guides through updating a Google Cloud Go client library to the latest version across the Config Connector repository.
---

# Upgrading Google Cloud Client Libraries in Config Connector

This skill outlines the process for updating Google Cloud client libraries (e.g., `cloud.google.com/go/alloydb` or `cloud.google.com/go/spanner`) in Config Connector (KCC).

## Workflow

### 1. Identify the Latest Version

Find the latest version of the target Go client library. You can run:
```bash
go list -m -versions cloud.google.com/go/<service>
```

### 2. Update the Root Module

Update the dependency in the root `go.mod` directory to the target version and tidy up.
```bash
go get cloud.google.com/go/<service>@<version>
go mod tidy
```

### 3. Update the MockGCP Module

Update the dependency in the `mockgcp/go.mod` directory to align version configuration and tidy up.
```bash
cd mockgcp
go get cloud.google.com/go/<service>@<version>
go mod tidy
cd ..
```

### 3b. Verify Clean Dependency Diffs (Dependency Hygiene)

Running `go get` or `go mod tidy` in the root workspace or `mockgcp/` can cause Go to update indirect dependencies or introduce transitive bumps to unrelated libraries.
Inspect `git diff go.mod mockgcp/go.mod`:
- Ensure ONLY the target client library (and any strictly required transitive dependencies) is modified.
- Revert any collateral version bumps or additions to unrelated Google Cloud packages (e.g. `git checkout origin/master -- <file>` or manual reversion).
- Strictly avoid introducing `replace` directives in `go.mod` or `mockgcp/go.mod`.

### 4. Verify Fuzzing & Identify Missing Fields

Run KRM mapping fuzz tests to ensure the updated types do not introduce serialization or validation regressions.
```bash
go test -v ./pkg/fuzztesting/fuzztests/
```

If any new fields are introduced in the updated library, the roundtrip verification might fail. The failure messages will output helpful recommendations such as:
`Field ".new_field" of proto type <proto_type> was lost or modified on roundtrip for <krm_type>, and the fuzzer does not declare it for this direction. If the KRM type exposes it or a field below it, map it in _FromProto / _ToProto and declare it with f.SpecField(".new_field") or f.StatusField(".new_field"). Only if the KRM types do not expose it, add f.Unimplemented_NotYetTriaged(".new_field").`

### 5. Declare New Fields in the Fuzzer

Locate the corresponding fuzzer file for the service (typically under `pkg/controller/direct/<service>/<kind>_fuzzer.go`).
Then, for each new field:
- **The KRM Spec or Status type does not expose it** (the usual case after a library update): add `f.Unimplemented_NotYetTriaged(".new_field")` to the initialization of the fuzzer.
- **The KRM Spec or Status type exposes it, or a field below it**: map it in `_FromProto` / `_ToProto` and declare it with `f.SpecField(".new_field")` or `f.StatusField(".new_field")`. Do not mark it unimplemented: users can set the field, and the fuzz test fails with a `krm-exposed` violation.

### 6. Format and Validate

Run formatting and verify the entire package compiled without static analysis issues:
```bash
make fmt
go vet ./pkg/controller/direct/<service>/... ./pkg/fuzztesting/fuzztests/...
```

Run the fuzz tests again to ensure all tests pass:
```bash
go test -v ./pkg/fuzztesting/fuzztests/
```
