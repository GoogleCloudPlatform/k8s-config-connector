### [2026-12-19] DataLineageConfig Greenfield Direct Controller, Fuzzer, and E2E Fixtures (Step 2)
- **Context**: Implementing direct controller, round-trip fuzzer, and recording E2E fixtures for `DataLineageConfig`.
- **Controller Architecture**: Generated via `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`. Wired `common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)` in `AdapterForObject`. In `Update`, preserved optimistic concurrency by passing `resource.Etag = a.actual.Etag`.
- **Non-deletable Singleton**: `DataLineageConfig` only exposes `GetConfig` and `UpdateConfig` RPCs in the Lineage API (no `CreateConfig` or `DeleteConfig`). The controller handles deletion by logging and removing finalizers without deleting GCP resources. Added `DataLineageConfig` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
- **E2E Golden Fixtures**: Created `datalineageconfig-minimal` (minimal required spec: `projectRef` and `location: global`) and `datalineageconfig-maximal` (exercising full `ingestion.rules` with Dataproc and Looker Core integration selectors and in-place updates). Both fixtures verified and golden logs recorded against real GCP (`cnrm-barni-4`) with 7/7 HTTP lifecycle checks passing and verified audit probes.
- **Fuzzer Verification**: Round-trip fuzzing passed across 200 seeds without unmapped field discrepancies.

### [2026-12-19] DataLineageConfig Greenfield Judgement Queue Triage (Step 1b)
- **Context**: Triaging judgement queue and finalizing KRM types and identity for `DataLineageConfig`.
- **Parent & Location**: Modeled multi-parent hierarchy with optional `ProjectRef`, `FolderRef`, and `OrganizationRef` alongside `Location` in `DataLineageConfigSpec` with CEL validation enforcing exactly one parent reference. Removed inapplicable `ResourceID` since `DataLineageConfig` is a singleton resource ending in literal `/config`.
- **Identity**: Supported all 3 patterns (`projects/{project}/locations/{location}/config`, `folders/{folder}/locations/{location}/config`, and `organizations/{organization}/locations/{location}/config`) in generated identity.
- **Etag & ObservedState**: Moved `Etag` from `DataLineageConfigSpec` to `DataLineageConfigObservedState` and enabled `ObservedState` in `DataLineageConfigStatus`. Updated mapper generation accordingly.

### [2026-12-19] DataLineageConfig Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DataLineageConfig`.
- **Proto Source**: `google.cloud.datacatalog.lineage.configmanagement.v1.Config` from `google/cloud/datacatalog/lineage/configmanagement/v1/configmanagement.proto` in `googleapis` (commit `cdc919ff596e263f2cc55a9780d2f74633da1ced`).
- **Proto Overlay**: Added proto files under `mockgcp/apis/google/cloud/datacatalog/lineage/configmanagement/v1/` and registered the overlay in `generate-proto.sh`, `sourcelinks.go`, and `service-prefixes.yaml`.
- **Identity & Patterns**: The proto declares multi-resource patterns across `projects`, `folders`, and `organizations` (`projects/{project}/locations/{location}/config`, etc.). `generate-identity` automatically bound `projects/{project}/locations/{location}/config` with `ProjectRef`, `Location`, and `ResourceID` in spec. Open items captured in `apis/datalineage/judgement_queue.yaml` for Step 1b triage.

### [2026-05-26] DataLineageProcess Attributes Field
- **Context**: Implementing `DataLineageProcess` KRM types using the `generate-types` scripter.
- **Problem**: The proto contains a field `map<string, google.protobuf.Value> attributes`. The `generate-types` script fails to generate this, marking it as `// TODO: unsupported map type with key string and value message` and creating unreachable types for `ListValue` and `Value`.
- **Solution**: Manually declared the `Attributes` field in `DataLineageProcessSpec` as `map[string]apiextensionsv1.JSON \`json:"attributes,omitempty"\``. Added the other unreachable generated types like `Origin` and `DisplayName` directly to the `process_types.go` file.
- **Impact**: When scaffolding new `datalineage` resources containing `google.protobuf.Value` maps, these fields must be manually ported from the unreachable types in `types.generated.go` over to `_types.go` using `apiextensionsv1.JSON`.

*(Note: Updated journal during rebases and CI verification stages.)*
