### [2026-05-18] mockgcp discoveryengine migration to httptogrpc
- **Context**: Moving mockgcp discoveryengine away from grpc-gateway.
- **Problem**: The service implementation was already using the official `pb` library, but was still using `grpc-gateway` for HTTP multiplexing via `pbhttp`.
- **Solution**: Removed `discoveryengine` protos from `mockgcp/Makefile`. Deleted generated files in `mockgcp/generated/google/cloud/discoveryengine`. Updated `mockgcp/mockdiscoveryengine/service.go` to use `httptogrpc.NewGRPCMux` and `mux.AddOperationsPath`. Removed `mux.RewriteError` as it is not supported by `httptogrpc`.
- **Impact**: Removes legacy grpc-gateway dependencies for discoveryengine in mockgcp.

### [2026-05-27] IdentityMappingStore Missing from CAI
- **Context**: Implementing IdentityV2 for DiscoveryEngineIdentityMappingStore.
- **Problem**: The resource IdentityMappingStore URL template was missing from CAI and the GCP URLs registry, causing the TestRegisteredTemplatesMatchCAI test to fail.
- **Solution**: Added the exception to pkg/gcpurls/registry_test.go.
- **Impact**: Agents must remember to add unregistered URL templates to registry_test.go when the resource is not supported by CAIS to prevent test failures.

### [2026-06-03] DiscoveryEngine mixed v1 and v1beta service types generation
- **Context**: Implementing direct types for DiscoveryEngineSampleQuerySet (Issue #8713).
- **Problem**: `SampleQuerySet` is defined under `google.cloud.discoveryengine.v1beta`, but all other discoveryengine resources in `apis/discoveryengine/v1alpha1` are under `google.cloud.discoveryengine.v1`. Sequential runs of `generate-types` overwrite `types.generated.go`, deleting the other service's types and breaking compilation.
- **Solution**: Updated `generate.sh` to rename `types.generated.go` to `v1_types.generated.go` and `v1beta_types.generated.go` during sequential generation runs. The `PruneTypes` linter and Go `deepcopy` generator correctly parse all `*.generated.go` files, allowing types from both services to coexist and compile flawlessly.
- **Impact**: Enables co-existence of types from multiple service API versions under the same KCC group version folder without generation conflicts.

### [2026-06-05] DiscoveryEngineConversation Type Generation and Mapper Limitation
- **Context**: Implementing initial KRM types and IdentityV2 for `DiscoveryEngineConversation`.
- **Problem**: When generating types, nested protobuf types under skipped messages (e.g. `SearchResponse.Summary` inside `SearchResponse` which has the suffix `Response` and is thus skipped in `generatemappercommand.go`) did not get their mapper functions generated. Additionally, when types are first generated, they are commented out in `types.generated.go` as unreachable until the manual spec/status structs reference them.
- **Solution**: We referenced the nested types like `ConversationMessage` and `Reply` directly inside `DiscoveryEngineConversationSpec` in `conversation_types.go` and reran type generation, which successfully made the generator detect their reachability and automatically uncomment them in `types.generated.go`. To avoid mapper-compilation failures on local tests without committing mapper files (as instructed), we discarded changes to `mapper.generated.go` since no controller is registered to use the mappers yet.
- **Impact**: When adding new resources, make sure to completely specify their spec and status structures with the target protobuf types in the handwritten types file *before* final type generation, so the `prune-types` tool correctly marks them as reachable.

### [2026-06-05] Handling Unreachable Nested Types in Greenfield Generation
- **Context**: Implementing direct types for `DiscoveryEngineControl` under Issue #9237.
- **Problem**: When a new resource is first added to `generate.sh`, its nested types (e.g., `Condition`, `Control_BoostAction`) are initially generated as "unreachable types" and commented out in `types.generated.go`.
- **Solution**: First define the Spec fields referencing these types in `<resource>_types.go` and run `./generate.sh` again. The generator automatically identifies them as reachable, uncomments them, and makes them available.
- **Impact**: This avoids the need to manually copy or define nested proto structs, keeping types.generated.go fully managed by the builder.

### [2026-08-09] DiscoveryEngine strict project number requirement in FQN
- **Context**: Implementing direct controller for `DiscoveryEngineConversation`.
- **Problem**: `DiscoveryEngine` API returns the project number instead of the project ID in the `name` field of the created resource. Subsequent `GET` or `DELETE` requests using the project ID in the FQN resulted in `500 Internal Server Error` or `404 Not Found`. Additionally, strict project ID comparison in `GetIdentity` caused re-reconciliation failures.
- **Solution**: Updated `GetIdentity` to relax the project identifier check and prefer the project identifier (ID or number) from `status.externalRef` if it matches the parent resource. Updated the controller to use the server-returned FQN in `status.externalRef` by calling `latest.GetName()` in `updateStatus`.
- **Impact**: Ensures stability and correctness for DiscoveryEngine resources where the API is picky about project identifiers in the resource name.

### [2026-08-11] DiscoveryEngineUserStore Direct Controller and Project Identifier Mismatches
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `DiscoveryEngineUserStore`.
- **Problem**: `DiscoveryEngineUserStore` has a `defaultLicenseConfig` field pointing to a `DiscoveryEngineLicenseConfig` resource. Since the DiscoveryEngine API returns project numbers instead of project IDs in FQN responses, the `compare` function detected a false diff between the desired state (using project ID) and actual state (using project number returned by GCP), which triggered unnecessary reconciliations (PATCH requests) during re-reconciliation, failing the E2E tests. Additionally, the test runner's service account lacked `discoveryengine.userStores.update` permission by default in `roles/editor`, causing a `403 Forbidden` error.
- **Solution**: Added the `roles/discoveryengine.admin` role to the test runner's service account. Implemented a path normalization helper in the controller's `compare` function to map project numbers to the canonical project ID for `defaultLicenseConfig` paths before running the top-level field diff comparison. Added custom E2E JSON log normalization for `defaultLicenseConfig` to prevent dynamic ID diff failures.
- **Impact**: Resolves project ID vs project number false diffs for license config references and ensures clean, repeatable E2E test runs with zero unexpected HTTP traffic.

### [2026-08-13] DiscoveryEngineEngine Direct Controller and Field Immutability
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `DiscoveryEngineEngine`.
- **Problem**:
  1. The GCP REST Client returns `unsupported result type <nil>: <nil>` on `DeleteEngine` LRO's `op.Wait(ctx)` because the REST API returns an empty response body on delete, and the client's generated wait method expects a non-nil result.
  2. The `disable_analytics` field is immutable according to the GCP API, and specifying it in `updateMask` during a `PATCH` request causes a `400 Bad Request` with `Field "updateMask" contains an immutable path "disable_analytics"`.
- **Solution**:
  1. Modified `Delete` in `discoveryengineengine_controller.go` to ignore the `unsupported result type <nil>: <nil>` error when waiting for deletion.
  2. Kept `disableAnalytics: false` unchanged between `create.yaml` and `update.yaml` so that it doesn't trigger a diff and isn't included in the update mask.
- **Impact**: Ensures that deletion is correctly reported as a success, and updates run successfully against real GCP without encountering immutable field update mask errors.

### [2026-09-30] DiscoveryEngineControl Direct Controller, Collection Link, and Engine Dependency
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `DiscoveryEngineControl`.
- **Problem**:
  1. `DiscoveryEngineControlIdentityFormat` was missing `collections/{collection}` in its template format. GCP API rejected resource names without `collections/default_collection` with `400 Bad Request`.
  2. GCP API requires that the parent `DiscoveryEngineDataStore` must be associated with an existing `DiscoveryEngineEngine` before any `Control` can be created under that dataStore.
  3. Action fields (e.g. `synonyms_action`, `boost_action`) on Control are immutable in GCP; modifying them triggers `Field "updateMask" contains an immutable path`.
  4. For synonyms controls, `conditions.queryTerms` cannot be specified; only `conditions.activeTimeRange` is permitted.
- **Solution**:
  1. Updated `DiscoveryEngineControlIdentityFormat` to include `collections/{collection}` and parse `Collection` from the parent DataStore link.
  2. Added `DiscoveryEngineEngine` to `dependencies.yaml` for both minimal and maximal test fixtures.
  3. Kept action fields unchanged in `update.yaml` and tested updates on mutable fields (`displayName` and `conditions.activeTimeRange`).
- **Impact**: Enables proper direct reconciliation and successful E2E golden file recording against real GCP for `DiscoveryEngineControl`.

### [2026-10-01] DiscoveryEngineControl MockGCP Alignment and Dynamic Engine Association
- **Context**: Aligning MockGCP behavior with Real GCP logs for `DiscoveryEngineControl` (Issue #13608).
- **Problem**: When a `Control` is created under a `dataStore` that is attached to an `Engine`, the real GCP DiscoveryEngine API returns the resource `name` in responses under the `engines/{engine}` hierarchy rather than `dataStores/{dataStore}`.
- **Solution**: Implemented `buildControlResponseName` in `mockdiscoveryengine/control.go` to inspect whether the target `dataStore` is attached to an `Engine` and return the matching engine control URI. Verified log alignment across minimal and maximal test fixtures with zero drift.
- **Impact**: Ensures accurate MockGCP simulation for DiscoveryEngine controls under both standalone and engine-associated datastores.

### [2026-09-30] DiscoveryEngineSitemap Direct Controller Implementation
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `DiscoveryEngineSitemap` (Issue #13528).
- **Problem**:
  1. `CreateSitemap` requires Advanced Site Search to be enabled on the parent `DataStore` / `SiteSearchEngine`, otherwise returning `400 Bad Request: Only Advanced Site Search data stores are permitted to use the Sitemap API`.
  2. The DiscoveryEngine API returns the project number instead of the project ID in resource names on create/fetch and strictly requires the canonical project number in the resource name for `DeleteSitemap`.
  3. `DiscoveryEngineSitemap` has server-generated IDs and has no Update RPC in GCP API (it is immutable).
- **Solution**:
  1. In `Create`, if `CreateSitemap` reports that Advanced Site Search is required, call `EnableAdvancedSiteSearch` on the parent `siteSearchEngine` LRO and retry `CreateSitemap`.
  2. During `Create`, only set `a.id.Sitemap` to preserve the user's project ID in `a.id.String()` for KRM status consistency, while in `Delete`, call `Find` first and use `a.actual.GetName()` (which carries the server-assigned project number) for `DeleteSitemap`.
  3. Handled immutability in `Update` by performing spec diff comparison and no-oping if diffs are detected to avoid reconciliation loops.
- **Impact**: Enables smooth creation, re-reconciliation, and deletion of `DiscoveryEngineSitemap` resources with automatic advanced site search provisioning.

### [2026-10-07] DiscoveryEngineSchema Direct Controller Implementation
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `DiscoveryEngineSchema` (Issue #13771).
- **Problem**:
  1. DiscoveryEngine automatically creates a system-managed `default_schema` for each DataStore upon creation. Attempting to call `CreateSchema` with a custom schema ID on a DataStore that already has an active schema returns `409 Conflict: Active schema already exists for data store`.
  2. GCP returns the `jsonSchema` string compacted without whitespace, whereas KRM manifests typically format JSON schema with indentation, causing false string diffs in top-level diff comparison during re-reconciliation.
  3. The GAPIC REST Client returns `unsupported result type <nil>: <nil>` on `DeleteSchema` LRO's `op.Wait(ctx)` because the delete operation finishes with an empty response.
- **Solution**:
  1. Tested and documented managing the schema with `resourceID: default_schema` on the parent `DiscoveryEngineDataStore`.
  2. Added semantic JSON comparison in `compare()` to unmarshal and check `DeepEqual` between desired and actual `jsonSchema` before diff reporting, preventing spurious updates.
  3. Handled the `unsupported result type <nil>: <nil>` error gracefully in `Delete()` during `op.Wait(ctx)`.
- **Impact**: Enables reliable creation, modification, re-reconciliation, and deletion of `DiscoveryEngineSchema` resources against real GCP.

### [2026-11-06] DiscoveryEngineWidgetConfig Prepopulation and Proto SHA Isolation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DiscoveryEngineWidgetConfig` (Issue #15181).
- **Problem**:
  1. `WidgetConfig` was introduced in googleapis commit `6a1db32dc52fd9421c1743dc8f5faa7a15e518d1`, which is newer than the stable pinned `PROTO_SHA` (`665784f816da130b27edb566694b2441d0cfddf2`).
  2. Upgrading the global `PROTO_SHA` for all discoveryengine resources introduced breaking proto changes on existing resources (e.g. `dasher_customer_id` became output-only in `WorkspaceConfig` affecting `DataStore` CRD backward compatibility, and new `AssistAnswer` fields caused mapper compilation failures against the client library).
- **Solution**:
  1. Pinned a separate `WIDGET_PROTO_SHA` in `apis/discoveryengine/generate.sh` specifically for `DiscoveryEngineWidgetConfig` code generation.
  2. Preserved the stable `PROTO_SHA` for the existing `v1` and `v1beta` resources and mapper generation.
- **Impact**: Allows clean mechanical prepopulation and CRD generation for `DiscoveryEngineWidgetConfig` without destabilizing existing DiscoveryEngine CRDs or controller mappers.

### [2026-11-06] DiscoveryEngineACLConfig Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DiscoveryEngineACLConfig` (Issue #15185).
- **Details**:
  1. `google.cloud.discoveryengine.v1.AclConfig` was introduced in proto commit `4d40dcbbad29b0ad0927d748796c6bb207a277de` and Go client SDK `v1.37.0`.
  2. In `apis/discoveryengine/generate.sh`, previous resources were pinned to `665784f816da130b27edb566694b2441d0cfddf2`. To avoid type conflicts (such as duplicated `Date` struct between `v1` and `v1beta`), proto SHA `6a1db32dc52fd9421c1743dc8f5faa7a15e518d1` (`NEW_PROTO_SHA`) is used to scaffold both `DiscoveryEngineWidgetConfig` and `DiscoveryEngineACLConfig` with consolidated `generate-types` and `generate-identity` commands.
  3. Kept `cloud.google.com/go/discoveryengine` at `v1.32.0` in `go.mod` and ran `generate-mapper` against `${PROTO_OUT}` so Step 1a scaffolding does not introduce premature SDK upgrades.

### [2026-11-20] DiscoveryEngineWidgetConfig Judgement Queue Triage and Identity Finalization
- **Context**: Triaging judgement queue and finalizing direct KRM types/identity for `DiscoveryEngineWidgetConfig` (Issue #16247).
- **Problem**:
  1. `WidgetConfig` proto resource has 3 name patterns (`projects/{project}/locations/{location}/dataStores/{data_store}/widgetConfigs/{widget_config}`, plus collections and engines variants).
  2. Generator produced `identity-multi-pattern` and `identity-root-unknown` because the parent hierarchy was not modeled as a single `spec.parentRef`.
  3. `dataStoreUiConfigs[].name` had a resource-name template in description, requiring conversion to `DataStoreRef` to satisfy `TestMissingRefs`.
  4. `DiscoveryEngineDataStoreRef` lacked `refs.Ref` and `refs.ExternalRef` interface implementations, which prevented `controllerbuilder generate-identity` from compiling generated parentRef resolution code.
- **Solution**:
  1. Passed `--pattern DiscoveryEngineWidgetConfig="projects/{project}/locations/{location}/collections/{collection}/dataStores/{dataStore}/widgetConfigs/{widgetConfig}"` to `generate-identity` in `apis/discoveryengine/generate.sh` to align with `DiscoveryEngineDataStore` externalRef format.
  2. Modeled parent hierarchy as a single required immutable `spec.parentRef` (`*DiscoveryEngineDataStoreRef`) per `go/kcc-oneparent` and Case B of `PARENT_AND_IDENTITY.md`, removing `projectRef` and `location`.
  3. Replaced `spec.uiSettings.dataStoreUiConfigs[].name` with `spec.uiSettings.dataStoreUiConfigs[].dataStoreRef` (`*DiscoveryEngineDataStoreRef`).
  4. Implemented `refs.Ref` and `refs.ExternalRef` on `DiscoveryEngineDataStoreRef` in `discoveryenginedatastore_reference.go`, supported both 8-token and 6-token formats in `ParseDiscoveryEngineDataStoreExternal` (defaulting collection to `default_collection`), canonicalized `r.External = id.String()` in `Normalize` so 6-token references canonicalize to the 8-token format, allowing `controllerbuilder generate-identity` to generate `getIdentityFromDiscoveryEngineWidgetConfigSpec` with parentRef resolution and conformance testing out of the box.
  5. Triaged all 11 judgement queue entries in `apis/discoveryengine/judgement_queue.yaml`.
- **Impact**: Fully resolves Greenfield Step 1b for `DiscoveryEngineWidgetConfig` conforming to the single-parent standard, ready for Step 2 controller implementation.

### [2026-11-06] DiscoveryEngineAssistant Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, IdentityV2, and judgement queue for DiscoveryEngineAssistant (Issue #15182).
- **Problem**: DiscoveryEngineAssistant resource pattern is `projects/{project}/locations/{location}/collections/{collection}/engines/{engine}/assistants/{assistant}`. In CAI metadata, it is formatted as `//discoveryengine.googleapis.com/projects/{{PROJECT_NUMBER}}/locations/{{LOCATION}}/collections/{{COLLECTION}}/engines/{{ENGINE}}/assistants/{{ASSISTANT}}`.
- **Solution**: Added `DiscoveryEngineAssistant:Assistant` to `generate-types` with `--prepopulate-resource` and `generate-identity` under `NEW_PROTO_OUT` (`6a1db32dc52fd9421c1743dc8f5faa7a15e518d1`) alongside `WidgetConfig` and `ACLConfig` in `apis/discoveryengine/generate.sh`. Scaffolds identity, reference, conformance tests, and open entries in `judgement_queue.yaml` for Step 1b triage. Added `DiscoveryEngineAssistant` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Impact**: Sets up clean initial mechanical types and identity conforming to Greenfield Step 1a standards for DiscoveryEngineAssistant using the updated proto SHA without causing multiversion `Date` collisions on legacy resources.

### [2026-11-23] DiscoveryEngineACLConfig Types Judgement Triage and Finalization
- **Context**: Triaging judgement queue and finalizing KRM types and identity for `DiscoveryEngineACLConfig` (Issue #16334).
- **Details**:
  1. `DiscoveryEngineACLConfig` represents the singleton resource `projects/{project}/locations/{location}/aclConfig`.
  2. Inlined `*parent.ProjectAndLocationRef` on `DiscoveryEngineACLConfigSpec` to model the parent project and location uniformly.
  3. Retained `ResourceID *string` on `DiscoveryEngineACLConfigSpec` per review feedback.
  4. Verified that `ObservedState` is commented out as `AclConfig` has no output-only fields in proto definition.
  5. Updated `+kcc:source:resource-docs` to `https://cloud.google.com/generative-ai-app-builder/docs/reference/rest/v1/projects.locations/getAclConfig` and removed the guess marker.
  6. Triaged and marked all `DiscoveryEngineACLConfig` entries in `apis/discoveryengine/judgement_queue.yaml` as resolved.

### [2026-11-24] DiscoveryEngineWidgetConfig Step 2 Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineWidgetConfig` (Issue #16342).
- **Details & Learnings**:
  1. **SDK Upgrade**: Upgraded `cloud.google.com/go/discoveryengine` from `v1.32.0` to `v1.38.0` across `go.mod` and `mockgcp/go.mod` to bring in `WidgetConfigClient` (`NewWidgetConfigRESTClient`).
  2. **Mapper Generation**: Switched `generate-mapper` in `apis/discoveryengine/generate.sh` to use `${NEW_PROTO_OUT}` (`googleapis-6a1db32dc52fd9421c1743dc8f5faa7a15e518d1.pb`), adding the generated mappers for `WidgetConfig` without regressing any existing mappers.
  3. **Metadata Heuristic Workaround**: `DataConnector.ConnectorMetadata` ends with `Metadata`, which causes `controllerbuilder generate-mapper` to skip generating mappers for it. Added handwritten mappers `DataConnector_ConnectorMetadata_v1alpha1_FromProto` and `ToProto` in `pkg/controller/direct/discoveryengine/mapper.go`.
  4. **Singleton & Lifecycle Pattern**: `WidgetConfigService` in GCP only provides `GetWidgetConfig` and `UpdateWidgetConfig` RPCs (no `CreateWidgetConfig` or `DeleteWidgetConfig`). In `Create()`, the controller performs an update on the singleton GCP resource. In `Delete()`, it logs deletion not supported and removes the finalizer without deleting the GCP resource. Added `DiscoveryEngineWidgetConfig` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
  5. **Immutable Field Handling in Spec Comparison**: `solutionType` is immutable and is not returned by the server on `GetWidgetConfig`. If `solution_type` is included in `updateMask`, GCP rejects the request with `INVALID_ARGUMENT`. Added a `normalize` hook in `CompareGreenfieldSpec` to zero out `p.SolutionType` so it is never included in `updateMask`.
  6. **Fixture Dependencies**: When `DiscoveryEngineEngine` is linked to `DiscoveryEngineDataStore`, GCP automatically provisions `default_search_widget_config` under that DataStore. Both minimal and maximal fixtures configure `resourceID: default_search_widget_config` with `dependencies.yaml` creating the DataStore and Engine.
  7. **Validation**: Both minimal and maximal fixtures recorded cleanly against real GCP with 7/7 checks passed in `_http_report.md`. Round-trip fuzzer passed 200/200 seeds.

### [2026-11-24] DiscoveryEngineCMEKConfig Judgement Queue Triage and Identity Finalization
- **Context**: Triaging judgement queue and finalizing direct KRM types/identity for `DiscoveryEngineCMEKConfig` (Issue #16359).
- **Details**:
  1. `CmekConfig` in proto declares two resource name patterns: `projects/{project}/locations/{location}/cmekConfig` and `projects/{project}/locations/{location}/cmekConfigs/{cmek_config}`. Locked in the pattern `projects/{project}/locations/{location}/cmekConfigs/{cmek_config}` via `--pattern DiscoveryEngineCMEKConfig="projects/{project}/locations/{location}/cmekConfigs/{cmek_config}"` in `apis/discoveryengine/generate.sh`.
  2. Modeled parent hierarchy as inlined `*parent.ProjectAndLocationRef` in `DiscoveryEngineCMEKConfigSpec`, removing `projectRef` and `location`. Retained `resourceID` on `DiscoveryEngineCMEKConfigSpec`.
  3. Replaced `kmsKey` string fields with `*kmsv1beta1.KMSCryptoKeyRef`: `kmsKeyRef` on `DiscoveryEngineCMEKConfigSpec`, and defined `SingleRegionKeyWithRefs` with `kmsKeyRef *kmsv1beta1.KMSCryptoKeyRef` while keeping `SingleRegionKey` and `SingleRegionKeyWithRequired` with `kmsKey string` to preserve backward compatibility for `DiscoveryEngineIdentityMappingStore`.
  4. Updated resource documentation link to valid reference docs page `https://cloud.google.com/generative-ai-app-builder/docs/reference/rest/v1/projects.locations.cmekConfigs`.
  5. Triaged all 6 judgement queue entries for `DiscoveryEngineCMEKConfig` in `apis/discoveryengine/judgement_queue.yaml`.
- **Impact**: Fully resolves Greenfield Step 1b for `DiscoveryEngineCMEKConfig`, passing all API compatibility and schema checks.

### [2026-11-24] DiscoveryEngineAssistant Judgement Queue Triage and Identity Finalization
- **Context**: Triaging judgement queue and finalizing direct KRM types/identity for `DiscoveryEngineAssistant` (Issue #16379).
- **Problem**:
  1. `DiscoveryEngineAssistant` pattern is `projects/{project}/locations/{location}/collections/{collection}/engines/{engine}/assistants/{assistant}`.
  2. The parent resource is `DiscoveryEngineEngine` (`projects/{project}/locations/{location}/collections/{collection}/engines/{engine}`).
  3. `DiscoveryEngineEngineRef` lacked `refs.Ref` and `refs.ExternalRef` interface implementations, and its parse function was not exported, preventing `refs.Normalize` and `controllerbuilder generate-identity` from compiling parentRef resolution code.
  4. Generator produced open judgement queue entries for parent hierarchy (`location-or-parent-ref`, `parent-ref-guessed`, `identity-root-unknown`).
  5. Nested customerPolicy references point to `modelarmor.googleapis.com/Template` and `dlp.googleapis.com/ContentPolicy`, which have corresponding KCC types `ModelArmorTemplateRef` and `DLPContentPolicyRef`.
  6. Proto defines `enabled_tools` map with a note `not implemented yet. Use enabled_actions instead` and references an unreleased `DataConnector` resource.
- **Solution**:
  1. Modeled `spec.parentRef` (`*DiscoveryEngineEngineRef`) as required and immutable with `+kubebuilder:validation:XValidation:rule="self == oldSelf"`, removing `projectRef` and `location` per Greenfield Case B.
  2. Implemented `refs.Ref` and `refs.ExternalRef` on `DiscoveryEngineEngineRef`, registered it in `refsv1beta1.Register`, and exported `ParseDiscoveryEngineEngineExternal` (supporting both canonical 8-token and legacy 6-token engine formats).
  3. Modeled `userPromptTemplateRef` and `responseTemplateRef` in `Assistant_CustomerPolicy_ModelArmorConfig` as `*modelarmorv1alpha1.ModelArmorTemplateRef`, and `policyRef` in `DataProtectionPolicy_SensitiveDataProtectionPolicy` as `*dlpv1alpha1.DLPContentPolicyRef`.
  4. Omitted unimplementable `enabledTools` from `DiscoveryEngineAssistantSpec` per proto documentation note.
  5. Regenerated identity via `controllerbuilder generate-identity`, producing deterministic parentRef parsing and canonical identity generation.
  6. Added unit tests in `discoveryengineassistant_reference_test.go` verifying identity resolution with both 6-token and 8-token parent references.
  7. Triaged all 12 entries for `DiscoveryEngineAssistant` in `apis/discoveryengine/judgement_queue.yaml` to `resolved`, with 0 exceptions added to `refs_deferred.txt`.
- **Impact**: Fully resolves Greenfield Step 1b for `DiscoveryEngineAssistant` conforming to the single-parent and reference standards, ready for Step 2 controller implementation.

### [2026-11-24] DiscoveryEngineACLConfig Step 2 Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineACLConfig` (Issue #16405).
- **Details & Learnings**:
  1. **Singleton & Lifecycle Pattern**: `AclConfigService` in GCP only provides `GetAclConfig` and `UpdateAclConfig` RPCs (no `CreateAclConfig` or `DeleteAclConfig`). In `Create()`, the controller updates the singleton GCP resource. In `Delete()`, it logs deletion not supported and removes the finalizer without deleting the GCP resource. Added `DiscoveryEngineACLConfig` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` and `loader_test.go`.
  2. **Default / Zero-State Normalization**: When `idpConfig` is not configured or reset, GCP returns `{name: "...", idpConfig: {}}`. In `CompareGreenfieldSpec`, added a `normalize` hook to set `p.IdpConfig = nil` when `p.IdpConfig.IdpType == IDP_TYPE_UNSPECIFIED && p.IdpConfig.ExternalIdpConfig == nil` so that minimal `create.yaml` without `idpConfig` reconciles cleanly without false diffs against the default GCP state.
  3. **Third-Party IDP Workforce Pools**: For `idpType: THIRD_PARTY`, GCP validates that referenced workforce pool resources (`locations/global/workforcePools/<name>`) exist in the organization. Pre-existing pools (`dummy-pool` and `test-pool`) in the test organization were used in maximal fixtures to verify initial creation and updating across workforce pools.
  4. **Validation**: Both minimal and maximal fixtures recorded cleanly against real GCP with 7/7 checks passed in `_http_report.md`. Audit probe logs verified real GCP interactions (`X-Audit-Probe: true`). Round-trip fuzzer passed cleanly. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` to reflect the newly covered fields.

### [2026-11-25] DiscoveryEngineCMEKConfig Step 2 Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineCMEKConfig` (Issue #16425).
- **Details & Learnings**:
  1. **Provisioning via Update RPC**: The GCP `CmekConfigService` defines `GetCmekConfig`, `ListCmekConfigs`, `UpdateCmekConfig`, and `DeleteCmekConfig` RPCs (no `CreateCmekConfig`). `UpdateCmekConfig` provisions and updates the CMEK config. In `Create()`, the controller invokes `UpdateCmekConfig`.
  2. **Regional Endpoints**: CMEK configs are supported in `us` and `eu` (multi-regions), but not `global` (returns `400: CMEK is not supported in location 'global'`). Regional endpoints (`us-discoveryengine.googleapis.com:443`, `eu-discoveryengine.googleapis.com:443`) are configured in `m.client()` based on `id.Location`.
  3. **Strict Quota Limits**: GCP enforces a consumer quota of `1` CMEK configuration per project, and `5` write requests per day (`discoveryengine.googleapis.com/cmek_config_write_requests`).
  4. **Field Immutability**: Once created, `kmsKey` cannot be updated on an existing `CmekConfig` resource (`FAILED_PRECONDITION: The following KMS key: ... is already connected to this CmekConfig resource. Please create a new CmekConfig resource if a new KMS key is needed.`). Since `DiscoveryEngineCMEKConfig` has no mutable fields, `update.yaml` is omitted from test fixtures per Greenfield guidelines.
  5. **Location & Key Constraints**:
     - For `location: us`, the primary KMS key must reside in `us` (multi-region).
     - When `singleRegionKeys` is specified for `us`, GCP requires keys in 3 specific regions: `us-central1`, `us-east1`, and `us-west1`.
     - The Discovery Engine service agent (`service-${projectNumber}@gcp-sa-discoveryengine.iam.gserviceaccount.com`) must be granted `roles/cloudkms.cryptoKeyEncrypterDecrypter` on all referenced KMS keys.
  6. **Validation**: Round-trip fuzzer passed `TestFocusedMappers/DiscoveryEngineCMEKConfig` (200/200 seeds). CAI template matching and label validation passed.

### [2026-12-02] DiscoveryEngineAssistant Direct Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineAssistant` (Issue #16947).
- **Details & Learnings**:
  1. **Autogeneration**: Controller (`discoveryengineassistant_controller.go`) and round-trip fuzzer (`discoveryengineassistant_fuzzer.generated.go`) were autogenerated via `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource --resource DiscoveryEngineAssistant:Assistant` using proto SHA `6a1db32dc52fd9421c1743dc8f5faa7a15e518d1`.
  2. **Static Config**: Updated static config via `python3 dev/tasks/generate_static_config.py` to register the new direct controller.
  3. **Resource ID Requirement**: GCP DiscoveryEngine API requires the assistant ID under an engine to be `"default_assistant"`. Fixture manifests specify `resourceID: default_assistant`.
  4. **Enum Values for Banned Phrases**: The `BannedPhrase.matchType` enum accepts `SIMPLE_STRING_MATCH` and `WORD_BOUNDARY_STRING_MATCH` (rather than `EXACT_MATCH`).
  5. **Validation**: Both minimal and maximal fixtures recorded cleanly against real GCP (`cnrm-barni-4`) with 7/7 automated validation checks passed in `_http_report.md`. Round-trip fuzzer passed 200/200 seeds without errors.

### [2026-12-01] DiscoveryEngineCollection Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, IdentityV2, and `judgement_queue.yaml` for DiscoveryEngineCollection (Issue #16937).
- **Details**:
  1. `Collection` in proto is backed by `google.cloud.discoveryengine.v1.Collection` with resource pattern `projects/{project}/locations/{location}/collections/{collection}`.
  2. In proto service definitions, `Collection` does not have Create/Update RPCs (only Delete/Get/GetIamPolicy/SetIamPolicy). Added `--allow-non-declarative` to `generate-types` in `apis/discoveryengine/generate.sh` so scaffolding succeeds.
  3. Added `DiscoveryEngineCollection:Collection` to `generate-types` and `generate-identity` under `${NEW_PROTO_OUT}` in `apis/discoveryengine/generate.sh`.
  4. Ran `./apis/discoveryengine/generate.sh` to generate `discoveryenginecollection_types.go`, `discoveryenginecollection_identity.generated.go`, `discoveryenginecollection_identity_generated_test.go`, `discoveryenginecollection_reference.generated.go`, CRD YAML, and open entries in `judgement_queue.yaml`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
- **Impact**: Prepopulates initial direct KRM types, identity, reference, CRD, and open judgement queue items for DiscoveryEngineCollection, ready for Step 1b triage.

### [2026-12-04] DiscoveryEngineDataConnector Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, IdentityV2, and `judgement_queue.yaml` for DiscoveryEngineDataConnector (Issue #17187).
- **Details**:
  1. `DataConnector` in proto is backed by `google.cloud.discoveryengine.v1.DataConnector` with resource pattern `projects/{project}/locations/{location}/collections/{collection}/dataConnector`.
  2. In proto service definitions (`DataConnectorService`), `DataConnector` has `SetUpDataConnector`, `GetDataConnector`, and `UpdateDataConnector` RPCs (singleton resource under a Collection).
  3. Added `DiscoveryEngineDataConnector:DataConnector` to `generate-types` and `generate-identity` under `${NEW_PROTO_OUT}` in `apis/discoveryengine/generate.sh`. Added `,google.type` to `generate-mapper` to support `google.type.DateTime`.
  4. Created minimal mapper overrides in `pkg/controller/direct/discoveryengine/discoveryenginedataconnector_mapper.go` for oneof struct mappings and helper functions (`HealthcareFhirConfig`, `DateTime`, `Status`) to resolve `mapper.generated.go` compilation errors.
  5. Kept unreachable `HealthcareFhirConfig` commented out in `v1_types.generated.go` via a post-process step in `generate.sh` to avoid duplicate type declarations with the updated version in `types.generated.go`.
  6. Added `DiscoveryEngineDataConnector` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  7. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
- **Impact**: Prepopulates initial direct KRM types, identity, reference, CRD, and open judgement queue items for DiscoveryEngineDataConnector, ready for Step 1b triage.

### [2026-12-05] DiscoveryEngineDataConnector Greenfield Types Finalization and Judgement Queue Triage
- **Context**: Greenfield Step 1b implementation (triage judgement queue and finalize direct KRM types, identity, and references) for `DiscoveryEngineDataConnector` (Issue #17201).
- **Details & Learnings**:
  1. **Singleton & Hierarchy**: `DataConnector` is a singleton sub-resource of `Collection` with pattern `projects/{project}/locations/{location}/collections/{collection}/dataConnector`. Modeled parent as required, immutable `spec.parentRef` (`*DiscoveryEngineCollectionRef`) per Case B. Removed `projectRef`, `location`, and `resourceID` from `DiscoveryEngineDataConnectorSpec` as `dataConnector` is a literal suffix with no client-chosen or server-generated ID variable.
  2. **References Finalized**:
     - `spec.kmsKeyName`: converted to `kmsKeyRef` (`*kmsv1beta1.KMSCryptoKeyRef`).
     - `spec.actionConfig.serviceName`: converted to `serviceRef` (`*servicedirectoryv1beta1.ServiceDirectoryServiceRef`).
     - `spec.alertPolicyConfigs[].alertPolicyName`: converted to `alertPolicyRef` (`*monitoringv1beta1.MonitoringAlertPolicyRef`).
     - `spec.realtimeSyncConfig.realtimeSyncSecret`: converted to `realtimeSyncSecretRef` (`*refsv1beta1.SecretManagerSecretRef`).
     - `spec.entities[].startingSchema.name`: converted to `schemaRef` (`*DiscoveryEngineSchemaRef`).
     - `spec.dataProtectionPolicy.sensitiveDataProtectionPolicy.policy`: reused existing `DataProtectionPolicy_SensitiveDataProtectionPolicy` which has `policyRef` (`*dlpv1alpha1.DLPContentPolicyRef`).
  3. **Non-Resource Fields**:
     - `spec.connectorSourceID`: marked `not-applicable` (third-party catalog connector source identifier string).
     - `spec.alertPolicyConfigs[].alertEnrollments[].alertID`: marked `not-applicable` (alert identifier within the alert policy).
     - `spec.entities[].healthcareFhirConfig.initialFilterGroups`: marked `not-applicable` (data-plane FHIR group resource, not a KCC resource).
  4. **Enforced Required Fields**:
     - Added `// +required` to `AlertPolicyConfig_AlertEnrollment.EnrollState`.
  5. **Mappers & Unshared Structs**:
     - Moved unshared nested structs (`ActionConfig`, `AlertPolicyConfig`, `DataConnector_RealtimeSyncConfig`, `Schema`) to `discoveryenginedataconnector_types.go` and implemented bidirectional mapper functions in `discoveryenginedataconnector_mapper.go`.
  6. **Validation**:
     - Generated CRDs and updated identity via `./apis/discoveryengine/generate.sh`.
     - Verified with `go test -v ./tests/apichecks/... -run "TestMissingRefs|TestJudgementQueueResolved|TestJudgementQueueIsWellFormed"` and `go test -v ./apis/discoveryengine/... ./pkg/controller/direct/discoveryengine/...`.
- **Impact**: Fully triages `judgement_queue.yaml` (all entries resolved) and finalizes direct KRM types and identity for `DiscoveryEngineDataConnector`.

### [2026-12-07] DiscoveryEngineDataConnector Direct Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineDataConnector` (Issue #17270).
- **Details & Learnings**:
  1. **Autogeneration & Mapper Alignment**:
     - Controller (`discoveryenginedataconnector_controller.go`) and round-trip fuzzer (`discoveryenginedataconnector_fuzzer.generated.go`) were generated via `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource --resource DiscoveryEngineDataConnector:DataConnector`.
     - In `discoveryenginedataconnector_mapper.go`, aligned `DiscoveryEngineDataConnectorSpec_v1alpha1_ToProto`/`FromProto` and `DiscoveryEngineDataConnectorObservedState_v1alpha1_ToProto`/`FromProto` to map to/from `*pb.DataConnector` (the resource proto), while adding `DiscoveryEngineDataConnectorSetUpRequest_v1alpha1_ToProto` helper for the setup RPC request.
     - Added missing assignments in `DataConnector_v1alpha1_ToProto`/`FromProto` for `IdentityScheduleConfig`, `BapConfig`, `AclEnabled`, and `CreateEuaSaas`.
  2. **Lifecycle & Controller Logic**:
     - **Create**: `DataConnector` is created via `SetUpDataConnector` on `DataConnectorClient`, which initializes the Collection and its singleton DataConnector via LRO.
     - **Initialization Polling (`waitForDataConnectorReady`)**: `SetUpDataConnector` returns a completed LRO before background initialization finishes; during this time, `state` remains `CREATING` / `INITIALIZING` and subsequent updates fail with `FAILED_PRECONDITION`. Added polling in `Create` (and pre-check in `Update`) to wait until `state` and `action_state` leave `CREATING`.
     - **Write-Only Field Normalization**: GCP strips sensitive credentials (`client_id`, `client_secret`) from `params` on GET. Configured a `normalize` hook in `CompareGreenfieldSpec` to prune omitted keys from desired params during comparison, preventing false update diffs.
     - **Delete**: Since `DataConnectorService` has no delete RPC, deletion deletes the parent collection via `CollectionClient.DeleteCollection`, cleanly handling the REST client's `unsupported result type <nil>: <nil>` LRO response.
  3. **Validation**:
     - Round-trip fuzzer passed 200/200 seeds without errors across Spec and Status (`FOCUS=DiscoveryEngineDataConnector go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
     - Real GCP E2E fixtures (`discoveryenginedataconnector-minimal` and `discoveryenginedataconnector-maximal`) recorded against project `cnrm-barni-4` with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both produced `_audit_probe.log` and passed 7/7 automated validation checks in `_http_report.md`.
     - Static config updated via `dev/tasks/generate_static_config.py`.

### [2026-12-07] DiscoveryEngineCMEKConfig MockGCP and Alignment
- **Context**: Phase 3 (MockGCP and Alignment) implementation for `DiscoveryEngineCMEKConfig` (Issue #17267).
- **Details & Learnings**:
  1. **Mock Service**: Implemented `cmekConfigService` in `mockgcp/mockdiscoveryengine/cmekconfig.go` providing `UpdateCmekConfig`, `GetCmekConfig`, `ListCmekConfigs`, and `DeleteCmekConfig` methods with long-running operations. `UpdateCmekConfig` populates runtime status fields (`kmsKeyVersion`, `notebooklmState`, `state`) so `status.ObservedState` matches the recorded authentic real-GCP golden object.
  2. **Regional Endpoints**: Aligned `DiscoveryEngineCMEKConfig` controller to use the shared `restClientOptions(m.config, projectID, location)` helper, routing regional traffic to `https://discoveryengine.us.rep.googleapis.com` per official DiscoveryEngine API specifications. In `mockgcp/mockdiscoveryengine/service.go`, `ExpectedHosts` retains the canonical endpoints `discoveryengine.googleapis.com` and `discoveryengine.us.rep.googleapis.com`.
  3. **LRO Normalization**: In real GCP, the HTTP wire payload for the completed `UpdateCmekConfig` operation response does not include `kmsKeyVersion`, `notebooklmState`, and `state`. In `mockgcp/mockdiscoveryengine/normalize.go`, deleted those three fields from the LRO response payload in the HTTP log to align with the real GCP wire response. Also preserved the empty response body (`{"@type": "type.googleapis.com/google.protobuf.Empty"}`) for `DeleteCmekConfigMetadata` operations, which matches real GCP behavior where `DeleteCmekConfig` retains the empty response object in completed operations.
  4. **Validation & Alignment**: Registered `DiscoveryEngineCMEKConfig` in `config/tests/samples/create/harness.go`. Generated and aligned `_http_mock.log` files for both `discoveryenginecmekconfig-minimal` and `discoveryenginecmekconfig-maximal` fixtures. All tests passed with zero discrepancies against authentic real GCP baseline logs (`TestGoldenLogAlignment` and `./dev/ci/presubmits/tests-e2e-fixtures-suite discoveryengine`).

### [2026-12-13] DiscoveryEngineDataStoreTargetSite Direct Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineDataStoreTargetSite` (Issue #18178).
- **Details & Learnings**:
  1. **Server-Generated Identity & Project Number Matching**:
     - `TargetSite` uses a server-generated ID under `projects/{project}/locations/{location}/collections/{collection}/dataStores/{dataStore}/siteSearchEngine/targetSites/{targetSite}`.
     - GCP always returns the numeric project number in the resource FQN. In `GetIdentity()`, used `IsProjectIDMatch(statusIdentity.Project, specIdentity.Project)` to allow matching the project number from `status.externalRef` with the alphanumeric project ID from `spec.dataStoreRef`, and adopted `statusIdentity.Project` onto `specIdentity` to avoid false identity mismatch errors during re-reconciliation.
  2. **Field Immutability & Fixture Lifecycle**:
     - `providedURIPattern` defines the server ID (GCP incorporates base64 of the URI pattern into the target site ID); changing it destroys the existing resource and creates a new one under a new ID.
     - `exactMatch` is explicitly marked `IMMUTABLE` in protobuf annotations.
     - In real GCP testing, `UpdateTargetSite` returns 200 OK but ignores mutations to `type` (retaining `INCLUDE`).
     - Consequently, `DiscoveryEngineDataStoreTargetSite` has no mutable fields in-place; omitted `update.yaml` from minimal and maximal fixtures in accordance with Greenfield standards.
  3. **Delete LRO Empty Result Handling**:
     - On deletion, GAPIC REST client returns `unsupported result type <nil>: <nil>` from `op.Wait(ctx)` due to the empty JSON response payload. Handled this cleanly in `TargetSiteAdapter.Delete` as a successful deletion.
  4. **Validation**:
     - Round-trip mappers fuzzer passed (`FOCUS=DiscoveryEngineDataStoreTargetSite go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
     - Real GCP E2E fixtures (`discoveryenginedatastoretargetsite-minimal` and `discoveryenginedatastoretargetsite-maximal`) recorded against `cnrm-barni-4` with `hack/record-gcp`. Both passed all 7/7 automated validation checks in `_http_report.md` with authentic Cloud Audit Logs.
     - Mock test gracefully skipped unregistered mock endpoints (`E2E_GCP_TARGET=mock`).

### [2026-12-17] DiscoveryEngineIdentityMappingStore Greenfield Prepopulation
- **Context**: Greenfield Step 1a prepopulation for `DiscoveryEngineIdentityMappingStore` (Issue #18847).
- **Details & Learnings**:
  1. **Scaffolding & Generator Alignment**:
     - Migrated `DiscoveryEngineIdentityMappingStore:IdentityMappingStore` in `apis/discoveryengine/generate.sh` from the legacy types block to the modern `--allow-non-declarative --prepopulate-resource` block and `generate-identity`.
     - Replaced legacy handwritten identity and reference implementations (`discoveryengineidentitymappingstore_identity.go` and `discoveryengineidentitymappingstore_reference.go`) with deterministic `.generated.go` artifacts and standard `identity.AssertConformance` unit tests.
     - Generated `CmekConfigObservedState` in `types.generated.go` and mapped it in `mapper.generated.go`.
     - Emitted open judgement queue items in `apis/discoveryengine/judgement_queue.yaml` (`untriaged-bulk-generation`, `possible-reference-by-name` for `kmsKeyName`, and `location-or-parent-ref` for `location`).
  2. **Validation**:
     - Re-running `./apis/discoveryengine/generate.sh` was completely idempotent with 0 uncommitted diffs.
     - Unit tests in `apis/discoveryengine/v1alpha1` and `pkg/controller/direct/discoveryengine` passed, including all conformance test cases.
     - `go test ./tests/apichecks/...` passed with no violations.

### [2026-12-18] DiscoveryEngineIdentityMappingStore Judgement Queue Triage and Types Finalization
- **Context**: Greenfield Step 1b triage and finalization for `DiscoveryEngineIdentityMappingStore` (Issue #18877).
- **Details & Learnings**:
  1. **Judgement Queue Resolution**:
     - `location-or-parent-ref`: Inlined `*parent.ProjectAndLocationRef` in `DiscoveryEngineIdentityMappingStoreSpec`, removing separate `ProjectRef` and `Location` fields per the "one parent" design.
     - `possible-reference-by-name`: Converted `KMSKeyName *string` to `KMSKeyRef *kmsv1beta1.KMSCryptoKeyRef` with `json:"kmsKeyRef,omitempty"` and mapped to proto field `google.cloud.discoveryengine.v1.IdentityMappingStore.kms_key_name`.
     - `untriaged-bulk-generation`: Marked resolved after verifying that `IdentityMappingStore` has no additional fields in proto (only `name`, `kms_key_name`, and output-only `cmek_config` which is already in `ObservedState`).
  2. **Regeneration & Validation**:
     - Ran `./apis/discoveryengine/generate.sh` to regenerate identity, deepcopy, mapper, and CRD files.
     - Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for `spec.kmsKeyRef`.
     - Confirmed all conformance, apichecks, gcpurls, and discoveryengine tests pass without errors.
- **Impact**: Resolves all judgement queue entries for `DiscoveryEngineIdentityMappingStore`, finalizing its KRM types, identity, and CRDs.

### [2026-12-18] DiscoveryEngineIdentityMappingStore Direct Controller Implementation
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures) for `DiscoveryEngineIdentityMappingStore` (Issue #18904).
- **Details & Learnings**:
  1. **Empty Proto Body in Create**:
     - For minimal resources where only identity fields are specified (and spec fields are omitted), GAPIC REST client serializes the proto struct to JSON `{}` if `resource.Name` is empty, causing GCP API to return `400 Bad Request: Field "identityMappingStore" is a required field, but no value is found`.
     - Setting `resource.Name = a.id.String()` before `CreateIdentityMappingStore` ensures the resource name is present in the request body, resolving the error.
  2. **Delete LRO Empty Result Handling**:
     - `DeleteIdentityMappingStore` returns an LRO with a nil result, causing `op.Wait(ctx)` in GAPIC REST client to return `unsupported result type <nil>: <nil>`. Handled this cleanly in `IdentityMappingStoreAdapter.Delete` alongside `missing "value" field` and `NotFound`.
  3. **CMEK and Global Location**:
     - `IdentityMappingStore` exists exclusively at `locations/global`.
     - DiscoveryEngine CMEK is only supported in multi-regions (`us`, `eu`) and not in `global`. Providing a KMS key at create time (whether located in `global` or `us`) causes GCP to return `404 Not Found: KMS key ... not found for location: global and project number: ...`.
     - Consequently, `DiscoveryEngineIdentityMappingStore` can only be created without CMEK in real GCP. Recorded authentic E2E minimal fixture (`discoveryengineidentitymappingstore-minimal`), while `.spec.kmsKeyRef` remains documented in `alpha-missingfields.txt`.
  4. **Immutable Resource Lifecycle**:
     - `IdentityMappingStore` has no Update RPC in GCP DiscoveryEngine API. `Update` performs spec diff comparison and rejects mutations with a descriptive error while cleanly updating status during re-reconciliation. Omitted `update.yaml` per Greenfield standards for immutable resources.
  5. **Validation**:
     - Round-trip fuzzer passed 200 seeds without errors (`FOCUS=DiscoveryEngineIdentityMappingStore go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
     - Real-GCP fixture recorded against `cnrm-barni-4` with `hack/record-gcp`, passing all 7/7 validation checks in `_http_report.md`.






