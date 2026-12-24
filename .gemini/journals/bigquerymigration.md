# BigQueryMigration Journal

### [2026-06-03] Resolving reaching transitive types through KRM Spec mapping
- **Context**: Implementing direct types, CRD, and IdentityV2 for `BigQueryMigrationMigrationWorkflow:MigrationWorkflow`.
- **Problem**: The GCP API `MigrationWorkflow` resource contains a `tasks` field which is a `map[string]MigrationTask`. Because KCC's `generate-types` uses strict reachability pruning (`--prune-unused-types=true`), it originally pruned and commented out `MigrationTask` and all of its referenced schemas as unreachable types inside `types.generated.go`.
- **Solution**: By manually defining the `DisplayName` and `Tasks map[string]MigrationTask` fields on the `BigQueryMigrationMigrationWorkflowSpec` struct inside `migrationworkflow_types.go` and using the proper `+kcc:proto:field` tag comments, the controllerbuilder tool successfully detects transitive reachability. On the subsequent run, it automatically uncomments all transitive Go structs in `types.generated.go`.
- **Impact**: When scaffolding new direct resources with complex map or list-of-message fields, always declare the top-level speculative fields first, then regenerate types so the nested structs are automatically unpacked.

### [2026-12-19] Greenfield Prepopulate for BigQueryMigrationMigrationWorkflow
- **Context**: Prepopulating direct KRM types, IdentityV2, reference, mapper, and judgement_queue.yaml for `BigQueryMigrationMigrationWorkflow:MigrationWorkflow` using GA proto `google.cloud.bigquery.migration.v2`.
- **Problem**:
  1. `service-prefixes.yaml` only registered `google.cloud.bigquery.migration.v2alpha` for `bigquerymigration`, triggering `TestKindNamesFollowServicePrefixes` failure when targeting GA `v2`.
  2. `mapper.generated.go` required `google.api.Distribution` and `google.protobuf.Any`, plus `Literal_LiteralBytes_ToProto` failed compilation because `*in` was attempted on a `[]byte` slice.
- **Solution**:
  1. Added `google.cloud.bigquery.migration.v2` to `protoPackages` under `bigquerymigration` in `dev/tools/controllerbuilder/serviceprefixes/service-prefixes.yaml`.
  2. Appended `,google.api,google.protobuf` to `--service` for `generate-mapper` in `apis/bigquerymigration/generate.sh`.
  3. Added handwritten `pkg/controller/direct/bigquerymigration/bigquerymigrationmigrationworkflow_mapper.go` defining `Literal_LiteralBytes_ToProto` to properly convert the byte slice to `*pb.Literal_LiteralBytes`.
- **Impact**: Ensures clean compilation and deterministic generation for BigQueryMigrationMigrationWorkflow during Greenfield Step 1.

### [2026-12-19] Greenfield Step 1b Judgement Queue Triage for BigQueryMigrationMigrationWorkflow
- **Context**: Triaging `judgement_queue.yaml` entries and finalizing direct KRM types, identity, and CRD for `BigQueryMigrationMigrationWorkflow`.
- **Findings & Actions**:
  1. **Hierarchy / Parent**: Modeled parent as inlined `*parent.ProjectAndLocationRef` in `BigQueryMigrationMigrationWorkflowSpec`, replacing separate `ProjectRef` and `Location` fields (`location-or-parent-ref`).
  2. **Timestamp Fields**: Moved `createTime` and `lastUpdateTime` from `Spec` to `ObservedState` (`possible-status-field-in-spec`).
  3. **Identity**: Confirmed `CreateMigrationWorkflowRequest` has no `workflow_id` parameter; the GCP API server-generates the workflow name `projects/{project}/locations/{location}/workflows/{workflow}` (`identity-server-generated-id`). `spec.resourceID` remains optional and acquire-only.
  4. **Documentation**: Added REST reference (`https://cloud.google.com/bigquery/docs/reference/migration/rest/v2/projects.locations.workflows`) and service docs (`https://cloud.google.com/bigquery/docs/reference/migration/rest`) links.
  5. **Tasks Map**: Confirmed `Tasks map[string]MigrationTask` is idiomatic KRM representation (`message-map-derived`).
  6. **Validation**: Re-ran `./apis/bigquerymigration/generate.sh`, updated `alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1`, and verified all apichecks, unit tests, and identity conformance tests pass.


