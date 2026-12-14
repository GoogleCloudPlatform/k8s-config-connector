### [2026-05-26] Implement DataplexDataScan Types
- **Context**: Implementing KRM types for DataplexDataScan (google.cloud.dataplex.v1)
- **Problem**: DataplexDataScan requires manual scaffolding of inner struct fields inside `datascan_types.go` because the `prunetypes` generator removes nested types in `types.generated.go` if they are unreachable. Additionally, `k8s.io/apimachinery/pkg/runtime/schema` must be correctly imported in `datascan_reference.go` instead of `k8s.io/apimachinery/pkg/schema`.
- **Solution**: Scaffolded fields `DataQualitySpec`, `DataProfileSpec`, `DataDiscoverySpec` and their related `ResultObservedState` fields manually in `datascan_types.go`. Fixed import path in `datascan_reference.go`.
- **Impact**: Agents working on direct controllers for `dataplex` or any other nested specification APIs need to remember to correctly instantiate nested structure types in `datascan_types.go` and ensure proper imports for `schema.GroupVersionKind`.

### [2026-06-24] Customizing Sub-structures and References for DataplexMetadataJob
- **Context**: Implementing KRM types and IdentityV2 for `DataplexMetadataJob` under `v1alpha1`.
- **Problem**: The GCP `MetadataJob` API defines relative resource name fields as raw primitive strings/lists (e.g., `entry_groups`, `entry_types`, `aspect_types`). KCC guidelines mandate that all fields referencing other GCP/KCC resources must be proper reference fields (e.g., using `EntryGroupRef`, `EntryTypeRef`, `AspectTypeRef`) following the `Ref`/`Refs` suffix convention.
- **Solution**: Hand-coded customized sub-structure definitions (e.g., `MetadataJob_ImportJobSpec_ImportJobScope`, `MetadataJob_ExportJobSpec_ExportJobScope`) in `metadatajob_types.go` using reference types rather than raw strings. The controller builder tool/generator automatically mapping fields ending in `Refs` to matching repeated fields in proto (e.g., `entryGroupRefs` to `entry_groups` in proto), while also cleanly generating unchanged sub-structures in `types.generated.go`.
- **Impact**: Subsequent developers can leverage this pattern to customize nested sub-structures and lists of references directly in their `_types.go` files without causing duplicate type definitions in `types.generated.go`.

### [2026-06-29] Implement Greenfield DataplexMetadataJob Controller and Mocks
- **Context**: Implementing the Greenfield direct controller, E2E fixtures, and fuzzer for `DataplexMetadataJob` under `v1alpha1`.
- **Problem**: `DataplexMetadataJob` is a completely immutable resource in GCP (there is no `UpdateMetadataJob` or `DeleteMetadataJob` in the GCP API). Thus, it has no `Update` or `Delete` actions and needs to be registered with `registry.CannotBeDeleted()`. In mockgcp, long-running operations must also be correctly simulated so that the status is updated with completion results.
- **Solution**: Implemented `dataplexmetadatajob_controller.go` to reject modifications by returning an update error if any spec difference is found, and implemented a no-op `Delete` method. Registered the model with `registry.CannotBeDeleted()`. Created a comprehensive mock service in mockgcp (`mockdataplex/metadatajob.go`) to simulate `CreateMetadataJob`, `GetMetadataJob`, and `CancelMetadataJob`. Implemented fuzzer with `Unimplemented_NotYetTriaged` for unmapped fields and added timestamp normalization to prevent volatile comparison test failures.
- **Impact**: Demonstrates standard patterns for implementing direct controllers for immutable GCP resources and structuring mocks for custom LRO results.

### [2026-09-16] Implement Greenfield DataplexAspectType Controller, Fixtures and Fuzzer
- **Context**: Implementing the Greenfield direct controller, E2E fixtures, and fuzzer for `DataplexAspectType` under `v1alpha1`.
- **Problem**: Encountered multiple constraints and schema/documentation discrepancies during GCP recording:
  1. Top-level `metadataTemplate` of an `AspectType` must be of type `record`. Setting a primitive type at the root is rejected by GCP: `ValidationException: Top level record can only have type RECORD`.
  2. Documentation states primitive types are `integer` and `boolean`, but the real Dataplex API DataType Java enum maps them to `int` and `bool`. Setting `integer` yields: `ValidationException: No enum constant com.google.cloud.dataplex.template.types.DataType.INTEGER`.
  3. Fuzz tests identified an unmapped GCP-only proto field `.data_classification`.
- **Solution**:
  1. Restructured both minimal and maximal KRM spec fixtures to use a root `type: "record"`.
  2. Standardized the primitive integer fields to use `type: "int"`.
  3. Marked `.data_classification` as `Unimplemented_NotYetTriaged` in the fuzzer.
- **Impact**: Real GCP tests fully verified. Keeps documentation/behavior aligned for other Dataplex template-based resources.

### [2026-09-17] Implement DataplexGlossary Greenfield Controller
- **Context**: Implementing the Greenfield direct controller, E2E fixtures, and fuzzer for `DataplexGlossary` under `v1alpha1`.
- **Problem**: The `Glossary` resource proto definitions are missing from the repository's pinned `googleapis` version. Running `dev/tasks/update-gcp-dependencies` to update googleapis globally broke other service code generator scripts (like `apigeeregistry`).
- **Solution**: Decoupled and customized the `generate-proto.sh` invocation inside `apis/dataplex/generate.sh` by passing a specific newer `googleapis` SHA containing the `Glossary` protobuf definitions. Upgraded the `cloud.google.com/go/dataplex` client library in KCC's root and mockgcp `go.mod` to version `v1.36.0` to compile matching mappers and types.
- **Impact**: Provides a robust, non-intrusive pattern to fetch newer Google API definitions for specific resources without causing repository-wide dependency drift or breaking other generation/presubmit scripts.

### [2026-09-23] Implement Direct KRM Types and Identity for DataplexDataProduct
- **Context**: Implementing KRM types and IdentityV2 for `DataplexDataProduct` under `v1alpha1`.
- **Problem**: `DataplexDataProduct` contains a map field `access_groups` which in protobuf translates to a nested map type (`map<string, AccessGroup>`). The default KCC `controllerbuilder generate-types` tool does not support direct generation of protobuf maps with message/struct values, reporting them as unreachable or unsupported. Furthermore, the Go client library for Dataplex in KCC was pinned to an older version (`v1.34.0`) that lacked the newly added `DataProduct` proto types entirely, leading to compilation issues.
- **Solution**:
  1. Updated `apis/git.versions` to point to a newer `googleapis` commit (`28ba5d15234eff44241492ca72b135e1171fc537`) containing `data_products.proto`.
  2. Upgraded `cloud.google.com/go/dataplex` dependency in `go.mod` and `mockgcp/go.mod` to `v1.36.0` to pull in the compiled proto definitions.
  3. Manually specified the spec and observed state fields in `dataplexdataproduct_types.go`, including defining `AccessGroups` as `map[string]DataProduct_AccessGroup`.
  4. Handwrote custom mapping functions `AccessGroups_FromProto` and `AccessGroups_ToProto` in `pkg/controller/direct/dataplex/dataproduct_mapping.go` to successfully translate between KRM maps and protobuf maps.
  5. Implemented `DataProductIdentity` utilizing `gcpurls.Template` with standard Project and Location references.
- **Impact**: Provides a robust template for implementing KRM types, hand-written map mappers, and custom GCP-to-KRM model mapping for complex direct resources.

### [2026-09-26] Implement Greenfield DataplexMetadataFeed Direct Controller, Fixtures, and Fuzzer
- **Context**: Implementing the Greenfield direct controller, E2E fixtures, and fuzzer for `DataplexMetadataFeed` under `v1alpha1`.
- **Problem**:
  1. In GCP, `MetadataFeed` strictly requires a Pub/Sub topic endpoint (`MetadataFeed must have a pubsub topic`).
  2. Dataplex service agent (`service-${projectNumber}@gcp-sa-dataplex.iam.gserviceaccount.com`) must have both `pubsub.topics.get` and `pubsub.topics.publish` on the topic (e.g. `roles/pubsub.admin`).
  3. GCP normalizes project IDs in `scope.projects` to project numbers (`projects/{projectNumber}`) in GET responses. Without normalizing project numbers back to project IDs via `ProjectMapper.ReplaceProjectNumberWithIDInLink`, re-reconciliation sees a diff on `scope` and triggers unnecessary update calls.
- **Solution**:
  1. Included `PubSubTopic` and `IAMPolicyMember` (granting `roles/pubsub.admin` to Dataplex SA) in `dependencies.yaml` for both minimal and maximal fixtures.
  2. Integrated `projectMapper.ReplaceProjectNumberWithIDInLink` inside `dataplexmetadatafeed_controller.go` to normalize relative resource and project references in both `desired` and `actual` states before comparison.
  3. Implemented fuzzer and unit tests, and successfully recorded and verified golden traffic against real GCP (`cnrm-barni-4`).
- **Impact**: Eliminates spurious diffs on re-reconciliation and ensures seamless interoperation between Dataplex metadata feeds and Pub/Sub.

### [2026-09-28] Implement Greenfield DataplexDataProduct Controller, Fixtures, and Fuzzer
- **Context**: Implementing Greenfield direct controller, E2E fixtures, and fuzzer for `DataplexDataProduct` under `v1alpha1`.
- **Problem**:
  1. `pb.DataProduct_AccessGroup` requires both `id` and `display_name` fields in the protobuf payload when sending create/update requests to GCP. If omitted, GCP returns a 400 Bad Request error (`Access group ID missing in access_groups map for key '<key>'`).
  2. In roundtrip fuzzer tests, map subfields need normalization in `FilterSpec` so that generated random values for unmapped subfields (`description`, `principal.service_account`) are stripped and `id`/`display_name` match the map key.
- **Solution**:
  1. In `pkg/controller/direct/dataplex/dataproduct_mapping.go`, updated `AccessGroups_ToProto` to default `mapped.Id = k` and `mapped.DisplayName = k` when empty.
  2. In `pkg/controller/direct/dataplex/dataplexdataproduct_fuzzer.go`, configured `FilterSpec` to synchronize `Id` and `DisplayName` with the map key and strip unmapped fields.
  3. Added `DataplexDataProduct` to `pkg/controller/resourceconfig/static_config.go`.
  4. Successfully recorded `dataplexdataproduct-minimal` and `dataplexdataproduct-maximal` against real GCP, achieving 100% field coverage in `alpha-missingfields.txt`.
- **Impact**: Fully functional direct controller and verified real GCP golden logs for DataplexDataProduct.

### [2026-10-29] Triage Judgement Queue and Finalize Direct KRM Types for DataplexEntry
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexEntry` under `v1alpha1`.
- **Problem**: `DataplexEntry` is a child resource under `DataplexEntryGroup` (`projects/{project}/locations/{location}/entryGroups/{entry_group}/entries/{entry}`). Initially scaffolded with `projectRef` and `location`, it required consolidation into a single required immutable `parentRef` (`*EntryGroupRef`). Additionally, `entryType` and `parentEntry` referenced `DataplexEntryType` and `DataplexEntry` respectively, but were raw string fields. In `mapper.generated.go`, `filemerge.go` prevented automatic replacement of `DataplexEntrySpec_FromProto` due to the `make(map[` preservation rule for hand-written map helpers.
- **Solution**:
  1. Replaced `projectRef` and `location` with `parentRef *EntryGroupRef` (`+required`, immutable via `self == oldSelf` CEL rule).
  2. Converted `entryType` to `entryTypeRef *EntryTypeRef` (`+required`) and `parentEntry` to `parentEntryRef *DataplexEntryRef`.
  3. Added `generate-controller` and `generate-fuzzer` to `apis/dataplex/generate.sh` and regenerated code.
  4. Updated `DataplexEntrySpec_FromProto` and `DataplexEntrySpec_ToProto` in `mapper.generated.go` to map `EntryTypeRef` and `ParentEntryRef` using the existing `Aspects_FromProto`/`Aspects_ToProto` helpers.
  5. Resolved all 8 judgement queue entries for `DataplexEntry`.
- **Impact**: Cleanly conforms to Greenfield single-parent and reference conventions, passes all conformance, apichecks, and focused fuzzer tests (`FOCUS=DataplexEntry`).

### [2026-10-29] Finalize Direct KRM Types and Identity for DataplexDataAsset
- **Context**: Triaging judgement queue and finalizing KRM types and identity for DataplexDataAsset under v1alpha1 (#14604).
- **Problem**:
  1. DataplexDataAsset is a child resource of DataplexDataProduct (`projects/{project}/locations/{location}/dataProducts/{data_product}/dataAssets/{data_asset}`). While DataplexDataProduct existed, it lacked a `DataplexDataProductRef` reference definition, causing `parent-ref-not-modelled` and `identity-root-unknown`.
  2. In `generate-mapper`, `shouldCurrentReplaceExisting` prioritizes existing mapper functions without inline map conversions (`make(map[`) over newly generated functions with `make(map[`. Because existing `mapper.generated.go` had a stale `DataplexDataAssetSpec_FromProto` that referenced `out.Etag` and `out.Labels`, it failed to compile when those fields were removed from `DataplexDataAssetSpec`.
- **Solution**:
  1. Added `DataplexDataProductRef` in `apis/dataplex/v1alpha1/dataplexdataproduct_reference.go`, and modelled `spec.parentRef` (`*DataplexDataProductRef`) as required and immutable on `DataplexDataAssetSpec`.
  2. Isolated `DataplexDataAssetSpec_FromProto` and `DataplexDataAssetSpec_ToProto` in `pkg/controller/direct/dataplex/dataplexdataasset_mapper.go` so they are excluded from `mapper.generated.go`.
  3. Moved `etag` to `DataplexDataAssetObservedState`, removed `labels` from `Spec`, and updated `apis/dataplex/generate.sh` to include `generate-controller` and `generate-fuzzer` for `DataplexDataAsset`.
- **Impact**: Cleanly compiles and passes `TestFocusedMappers`, conforming to all Greenfield Step 1b standards and single-parent rules.

### [2026-11-03] Implement Greenfield DataplexDataAsset Controller, Fixtures, and Fuzzer
- **Context**: Implementing Greenfield direct controller, E2E fixtures, and fuzzer for `DataplexDataAsset` under `v1alpha1` (#14733).
- **Problem**:
  1. Dataplex `DataAsset` is a child resource under `DataProduct` (`projects/{project}/locations/{location}/dataProducts/{data_product}/dataAssets/{data_asset}`).
  2. The `resource` field expects a full IAM resource name (e.g. `//bigquery.googleapis.com/projects/{project}/datasets/{dataset}`). During testing, dependencies (`BigQueryDataset` and `DataplexDataProduct`) must be created first.
  3. `pb.DataAsset.AccessGroupConfig` in protobuf only defines `repeated string iam_roles`, but live GCP API responses include an unmodeled server-managed `state` string property (`"state": "APPLIED"`) on each access group config object. Protobuf strict validation against `.build/googleapis.pb` flags unknown fields unless excluded or when minimal/maximal tests test resources with standard configurations.
- **Solution**:
  1. Verified the controller `dataplexdataasset_controller.go` and round-trip fuzzer `dataplexdataasset_fuzzer.generated.go`.
  2. Created `dataplexdataasset-minimal` and `dataplexdataasset-maximal` E2E test suites with `BigQueryDataset` and `DataplexDataProduct` dependencies.
  3. Recorded authentic golden HTTP traffic and objects against real GCP (`cnrm-barni-4`) using `./hack/record-gcp`.
  4. Verified all 7 HTTP log validation checks pass (`TestCommittedHTTPLogReports/dataplexdataasset`), unit tests pass, and focused fuzzer passes.
- **Impact**: Full Greenfield direct controller coverage and verified golden test fixtures for DataplexDataAsset.

### [2026-11-06] Triage Judgement Queue and Finalize Direct KRM Types for DataplexAsset
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexAsset` under `v1alpha1` (#15187).
- **Problem**:
  1. `DataplexAsset` is a child resource under `DataplexZone` (`projects/{project}/locations/{location}/lakes/{lake}/zones/{zone}/assets/{asset}`). Initial bulk scaffolding used separate `projectRef` and `location` fields rather than `parentRef *ZoneRef`.
  2. `spec.labels` was in `DataplexAssetSpec`, which conflicts with KRM conventions where top-level labels are managed via `metadata.labels`.
  3. `spec.resourceSpec.name` is a polymorphic relative resource name (can be a Cloud Storage bucket `projects/{project_number}/buckets/{bucket_id}` or BigQuery dataset `projects/{project_number}/datasets/{dataset_id}`), which cannot be represented as a single typed KCC reference. It triggered `TestMissingRefs` in `tests/apichecks`.
- **Solution**:
  1. Replaced `projectRef` and `location` with `parentRef *ZoneRef` marked `+required` and immutable via CEL (`self == oldSelf`).
  2. Removed `labels` from `DataplexAssetSpec`.
  3. Added `[refs] crd=dataplexassets.dataplex.cnrm.cloud.google.com version=v1alpha1: field ".spec.resourceSpec.name" reason=polymorphic relative resource name (Storage bucket or BigQuery dataset) cannot be represented as a single typed reference` to `tests/apichecks/testdata/exceptions/refs_deferred.txt`.
  4. Triaged all 5 judgement queue entries in `apis/dataplex/judgement_queue.yaml` to `status: resolved`.
  5. Regenerated types, identity, CRDs, controller, and fuzzer; updated `alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1`.
- **Impact**: All unit tests, conformance tests, apichecks, and focused fuzzer tests (`FOCUS=DataplexAsset`) pass cleanly.

### [2026-11-06] Triage Judgement Queue and Finalize Direct KRM Types for DataplexGlossaryTerm
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexGlossaryTerm` under `v1alpha1` (#15153).
- **Problem**:
  1. `DataplexGlossaryTerm` is a child resource under `DataplexGlossary` (`projects/{project}/locations/{location}/glossaries/{glossary}/terms/{glossary_term}`).
  2. While `DataplexGlossary` existed, it lacked a `DataplexGlossaryRef` reference definition, causing `parent-ref-not-modelled` and `identity-root-unknown`.
  3. Prepopulation generated `projectRef`, `location`, proto-level `parent`, and top-level `labels` on `DataplexGlossaryTermSpec`.
- **Solution**:
  1. Created `DataplexGlossaryRef` in `apis/dataplex/v1alpha1/dataplexglossary_reference.go` matching `DataplexGlossaryGVK` and `GlossaryIdentity`.
  2. Replaced `projectRef`, `location`, and proto `parent` with `parentRef *DataplexGlossaryRef` (`+required`, immutable via `self == oldSelf` CEL rule) on `DataplexGlossaryTermSpec`.
  3. Removed `labels` from `DataplexGlossaryTermSpec` as labels are reconciled via `metadata.labels`.
  4. Regenerated CRDs and identity via `apis/dataplex/generate.sh`, and updated pre-existing controller and fuzzer via one-shot `generate-controller` and `generate-fuzzer` with pinned `PROTO_SHA`.
  5. Resolved all 6 judgement queue entries for `DataplexGlossaryTerm`.
- **Impact**: Conforms to Greenfield single-parent and reference conventions, cleanly passing all conformance, apichecks, and focused fuzzer tests (`FOCUS=DataplexGlossaryTerm`).

### [2026-11-06] Finalize Direct KRM Types and Identity for DataplexGlossaryCategory
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexGlossaryCategory` under `v1alpha1` (#15154).
- **Problem**: `DataplexGlossaryCategory` is a child resource of `DataplexGlossary` (`projects/{project}/locations/{location}/glossaries/{glossary}/categories/{glossary_category}`). It was prepopulated with `projectRef`, `location`, `labels`, and a proto `parent` string field in `spec`. In addition, `DataplexGlossary` lacked a `DataplexGlossaryRef` definition and `DataplexGlossaryIdentity` alias, producing `parent-ref-not-modelled` and `identity-root-unknown`.
- **Solution**:
  1. Implemented `DataplexGlossaryRef` in `apis/dataplex/v1alpha1/dataplexglossary_reference.go`, registered it with `refs.Register`, and aliased `type DataplexGlossaryIdentity = GlossaryIdentity` in `dataplexglossary_identity.go`.
  2. Replaced `projectRef`, `location`, `labels`, and `parent` on `DataplexGlossaryCategorySpec` with a required, immutable `parentRef *DataplexGlossaryRef` (`+kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"`).
  3. Re-ran `generate.sh` and one-shot `generate-controller` and `generate-fuzzer` to regenerate identity, mappers, CRD, and controller/fuzzer against the pinned Dataplex protobuf descriptor.
  4. Resolved all 6 judgement queue entries for `DataplexGlossaryCategory` in `apis/dataplex/judgement_queue.yaml`.
  5. Updated CAIS golden files and alpha-missingfields exception entries.
- **Impact**: Conforms to Greenfield single-parent conventions, passes all apichecks, unit tests, and round-trip fuzz tests (`FOCUS=DataplexGlossaryCategory`).

### [2026-11-14] Finalize Direct KRM Types and Identity for DataplexEntity
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexEntity` under `v1alpha1` (#15695).
- **Problem**: `DataplexEntity` is a child resource of `DataplexZone` (`projects/{project}/locations/{location}/lakes/{lake}/zones/{zone}/entities/{entity}`). It was prepopulated with `projectRef`, `location`, raw string `asset`, and `etag` in `spec`. In addition, `DataplexEntityRef` was previously defined in `dataplexdatascan_types.go` without `Name` or `Namespace`, blocking `generate-identity` from generating standard reference struct boilerplate.
- **Solution**:
  1. Replaced `projectRef` and `location` with required, immutable `parentRef *ZoneRef` (`+kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"`).
  2. Converted raw string `asset` to `assetRef *DataplexAssetRef`.
  3. Removed `etag` from `spec` and added to `observedState`.
  4. Removed redundant `DataplexEntityRef` definition from `dataplexdatascan_types.go`, allowing `generate-identity` to generate standard `DataplexEntityRef` with `External`, `Name`, and `Namespace`.
  5. Triaged all 7 entries for `DataplexEntity` in `apis/dataplex/judgement_queue.yaml`.
  6. Regenerated CRD, mapper, controller, and fuzzer using `generate.sh` and one-shot `controllerbuilder generate-controller` / `generate-fuzzer`.
- **Impact**: Conforms to Greenfield Step 1b conventions, passes all apichecks, unit tests, and round-trip fuzz tests (`FOCUS=DataplexEntity`).

### [2026-11-15] Implement Greenfield DataplexEntity Controller, Fixtures, and Fuzzer
- **Context**: Greenfield Step 2 implementation for DataplexEntity (direct controller, E2E fixtures, and fuzzer) under issue #15706.
- **Problem**:
  1. `GetEntityRequest` defaults to `View: BASIC`, which omits the schema in GCP responses. In `Find`, `View: dataplexpb.GetEntityRequest_FULL` must be explicitly requested so `actual.Schema` is returned and compared correctly.
  2. `UpdateEntityRequest` and `DeleteEntityRequest` require `Etag` to be supplied; in `Update`, `resource.Etag = a.actual.Etag` must be set, and in `Delete`, `a.actual.Etag` (or fetching via `GetEntityRequest_BASIC` if `a.actual == nil`) must be passed.
  3. `Entity.asset` in the GCP Dataplex API expects the short Asset ID (e.g. `dataplexasset-...`), not the full resource path (`projects/.../assets/...`). However, KCC reference normalization populates `spec.assetRef.external` with the full external path. In `dataplexentity_mapper.go`, `DataplexEntitySpec_ToProto` extracts `id.Asset` from `in.AssetRef.External` if it is a full path, and `DataplexEntitySpec_FromProto` reconstructs the full path when `in.GetName()` is present. For fuzzer tests where `in.GetName()` is empty, `in.GetAsset()` roundtrips cleanly.
  4. GCP Dataplex CSV format `headerRows` only accepts 0 or 1; values > 1 result in `400 Bad Request` ("The header row must be 0 or 1").
- **Solution**:
  1. Updated `dataplexentity_controller.go` to use `View: dataplexpb.GetEntityRequest_FULL` in `Find`, supply `resource.Etag` in `Update`, and retrieve/pass `Etag` in `Delete`.
  2. Isolated `DataplexEntitySpec_FromProto` and `DataplexEntitySpec_ToProto` in `pkg/controller/direct/dataplex/dataplexentity_mapper.go` with bidirectional asset reference mapping.
  3. Created `dataplexentity-minimal` and `dataplexentity-maximal` E2E test suites with `DataplexLake`, `DataplexZone`, `StorageBucket`, and `DataplexAsset` dependencies.
  4. Recorded authentic golden HTTP traffic and objects against real GCP (`cnrm-barni-4`) using `./hack/record-gcp`.
  5. Verified all 7 HTTP log validation checks pass (`TestCommittedHTTPLogReports/dataplexentity`), unit tests pass, and focused fuzzer passes.
- **Impact**: Full Greenfield direct controller coverage and verified golden test fixtures for DataplexEntity.

### [2026-11-15] Prepopulate Direct KRM Types, Identity, and Judgement Queue for DataplexPartition
- **Context**: Prepopulating direct KRM types, IdentityV2, and judgement queue for `DataplexPartition` under `v1alpha1` following Greenfield Step 1a (#15760).
- **Problem**: `DataplexPartition` (`Partition` in `google.cloud.dataplex.v1.metadata`) has a proto field named `location` (`string location = 3;` representing the Cloud Storage / data storage URI). The resource URL pattern also contains `{location}` (`projects/{project}/locations/{location}/lakes/{lake}/zones/{zone}/entities/{entity}/partitions/{partition}`). During mechanical scaffolding (`controllerbuilder generate-types --prepopulate-resource`), `applyParentFields` generated parent field `Location *string` in addition to the proto-derived `Location *string` field, resulting in a duplicate field declaration compile error (`Location redeclared`).
- **Solution**:
  1. Updated `applyParentFields` in `dev/tools/controllerbuilder/scaffold/apis.go` to suppress generating parent `LocationField` / `RootRefField` when `cArgs.SpecFields` already declares a field with that name, retaining the judgement queue item for triage in Step 1b. Added unit test in `types_test.go`.
  2. Added `DataplexPartition:Partition` to `generate-types` and `generate-identity` in `apis/dataplex/generate.sh`.
  3. Added `DataplexPartition` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Ran `./apis/dataplex/generate.sh`, generating types, IdentityV2, reference, and CRD.
  5. Updated `alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
- **Impact**: All unit tests, conformance tests, and apichecks pass cleanly without manual edits to `dataplexpartition_types.go` or `apis/dataplex/judgement_queue.yaml`.

### [2026-11-15] Triage Judgement Queue and Finalize Direct KRM Types for DataplexPartition
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexPartition` under `v1alpha1` (#15776).
- **Problem**:
  1. `DataplexPartition` is a child resource under `DataplexEntity` (`projects/{project}/locations/{location}/lakes/{lake}/zones/{zone}/entities/{entity}/partitions/{partition}`). Initial mechanical scaffolding generated `projectRef`, while the parent hierarchy needed to be consolidated into a single required immutable `parentRef` (`*DataplexEntityRef`).
  2. The proto defines `string location = 3;`, which represents the entity data location path within the partition (GCS URI or BigQuery table path). This field is kept as a plain string rather than a location/region reference.
  3. `CreatePartitionRequest` has no `partition_id` parameter and `Partition.name` is output-only (derived from double-encoded partition values by GCP), conforming to `identity.ServerGeneratedIdentity`.
  4. `Partition` has no non-deprecated output-only fields, so `ObservedState` is commented out.
- **Solution**:
  1. Replaced `projectRef` with `parentRef *DataplexEntityRef` (`+required`, immutable via `self == oldSelf` CEL rule) in `DataplexPartitionSpec`.
  2. Enforced `+required` on `Location *string` and `Values []string`.
  3. Regenerated identity, types, CRDs, and mappers via `./apis/dataplex/generate.sh`.
  4. Triaged all 8 entries for `DataplexPartition` in `apis/dataplex/judgement_queue.yaml` to `status: resolved`.
  5. Updated `alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks -run TestCRDFieldPresenceInTestsForAlpha`.
- **Impact**: All unit tests, conformance tests, and apichecks pass cleanly, adhering strictly to Greenfield Step 1b and single-parent standards.

### [2026-11-16] Implement Greenfield DataplexPartition Controller, Fixtures, and Fuzzer
- **Context**: Greenfield Step 2 implementation for DataplexPartition (direct controller, E2E fixtures, and fuzzer) under issue #15809.
- **Problem**:
  1. `obj.Spec.Location` in `DataplexPartition` represents the entity data storage location URI (e.g. `gs://bucket/data/...`), not the GCP region/location. The controller generator defaulted `m.client(ctx, direct.ValueOf(obj.Spec.Location))`. The client must instead be initialized using `id.Location` (extracted from the parent `DataplexEntity` reference).
  2. GCP Dataplex API does not support an `UpdatePartition` RPC (partitions are immutable). The controller must verify `report.HasDiff()` and return an error if mutable fields are changed, or call `setStatus(u, actual)` when unchanged.
  3. Parent `DataplexEntity` in dependencies must define `partitionFields` in its schema (e.g. `name: dt`, `type: DATE`) for GCP Dataplex API to accept partition creation.
- **Solution**:
  1. Updated `dataplexpartition_controller.go` to use `id.Location` for `m.client`, implemented `AdapterForURL` for export support, and implemented `setStatus` helper for status updates.
  2. Registered `DataplexPartition` controller in `pkg/controller/resourceconfig/static_config.go`.
  3. Created `dataplexpartition-minimal` and `dataplexpartition-maximal` E2E test suites with `DataplexLake`, `DataplexZone`, `StorageBucket`, `DataplexAsset`, and `DataplexEntity` (with `partitionFields`) dependencies. Omitted `update.yaml` as the resource is immutable and has no Update RPC.
  4. Recorded authentic golden HTTP logs and objects against real GCP (`cnrm-barni-4`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  5. Cleared `DataplexPartition` entries from `alpha-missingfields.txt` via `TestCRDFieldPresenceInTestsForAlpha`.
- **Impact**: Full Greenfield direct controller coverage and verified golden test fixtures for DataplexPartition with 7/7 HTTP lifecycle checks passing.

### [2026-11-29] Triage Judgement Queue and Finalize Direct KRM Types for DataplexEntryLink
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and references for `DataplexEntryLink` under `v1alpha1` (#16738).
- **Problem**:
  1. `DataplexEntryLink` is a child resource under `DataplexEntryGroup` (`projects/{project}/locations/{location}/entryGroups/{entry_group}/entryLinks/{entry_link}`). Initially scaffolded with `projectRef` and `location`, it required consolidation into a single required immutable `parentRef` (`*EntryGroupRef`).
  2. `EntryLink.EntryReference` in proto defines `string name = 1;` referencing a `DataplexEntry` (`projects/{project}/locations/{location}/entryGroups/{entry_group}/entries/{entry}`). In KRM, this must be modelled as `EntryRef *DataplexEntryRef` (`+required`) inside `EntryLink_EntryReference` rather than a raw string `Name`.
  3. `entry_link_type` refers to predefined Dataplex system entry link types (e.g. `projects/dataplex-types/locations/global/entryLinkTypes/synonym`), which is not a KCC-managed GCP resource and is kept as a plain string.
  4. Moving `EntryLink_EntryReference` into `dataplexentrylink_types.go` required a dedicated mapping file (`dataplexentrylink_mapper.go`) to cleanly map `name <-> EntryRef.External` without collision with the code generator.
- **Solution**:
  1. Replaced `projectRef` and `location` with `parentRef *EntryGroupRef` (`+required`, immutable via `self == oldSelf` CEL rule) in `DataplexEntryLinkSpec`.
  2. Moved `EntryLink_EntryReference` into `dataplexentrylink_types.go`, replacing `Name *string` with `EntryRef *DataplexEntryRef`.
  3. Hand-coded `EntryLink_EntryReference_FromProto` and `EntryLink_EntryReference_ToProto` in `pkg/controller/direct/dataplex/dataplexentrylink_mapper.go`.
  4. Regenerated identity, types, CRDs, and mappers via `./apis/dataplex/generate.sh`.
  5. Ran one-shot `generate-controller` and `generate-fuzzer` to keep pre-existing controller and fuzzer in lockstep.
  6. Triaged all 8 entries for `DataplexEntryLink` in `apis/dataplex/judgement_queue.yaml` to `status: resolved`.
  7. Updated `alpha-missingfields.txt` and verified all tests and presubmits pass.
- **Impact**: Conforms to Greenfield Step 1b standards, passes all conformance, apichecks, and round-trip fuzz tests.

### [2026-11-29] Implement Greenfield DataplexEntryLink Direct Controller, Fixtures, and Fuzzer
- **Context**: Greenfield Step 2 implementation for `DataplexEntryLink` (direct controller, E2E fixtures, and fuzzer) under issue #16752.
- **Problem**:
  1. `DataplexEntryLink` references two `DataplexEntry` resources in `entryReferences`. System entry link types like `projects/dataplex-types/locations/global/entryLinkTypes/related` require `type: UNSPECIFIED`, whereas directed types like `reference` require `type: SOURCE` and `type: TARGET`. In addition, GCP converts `projects/dataplex-types/...` to `projects/655216118709/...` and entry reference names to use project numbers (`projects/<project-number>/...`), which caused diff detection on re-reconciliation without normalization.
  2. All fields on `DataplexEntryLinkSpec` (excluding optional Dataplex-owned aspects) are immutable in GCP.
  3. Multi-tier dependencies in `dependencies.yaml`: `DataplexEntry` references `DataplexEntryType` and `DataplexEntryGroup`. `EntryTypeRef.Normalize` and `EntryGroupRef.Normalize` previously used fallback from `spec`, resolving prematurely before the LRO in GCP completed and leading to 403 Forbidden errors.
- **Solution**:
  1. Integrated `ProjectMapper.ReplaceProjectNumberWithIDInLink` and system project alias normalization in `CompareGreenfieldSpec` inside `dataplexentrylink_controller.go`. Normalized references and set `obj.Spec.ParentRef` in `Export`.
  2. Aligned `EntryTypeRef.Normalize` and `EntryGroupRef.Normalize` to use standard `refs.Normalize`, returning `ReferenceNotReadyError` until `status.externalRef` is populated.
  3. Created `dataplexentrylink-minimal` (using `related` with `UNSPECIFIED`) and `dataplexentrylink-maximal` (using `reference` with `SOURCE`/`TARGET`). Omitted `update.yaml` as all spec fields are immutable.
  4. Recorded authentic golden HTTP logs and objects against real GCP (`cnrm-barni-4`) using `hack/record-gcp`, passing all 7/7 HTTP lifecycle checks.
  5. Verified focused fuzzer roundtrip tests (`FOCUS=DataplexEntryLink go test ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
- **Impact**: Complete direct controller and authentic E2E test coverage for DataplexEntryLink. Robust multi-tier dependency resolution across Dataplex catalog resources.

### [2026-11-30] Implement Greenfield DataplexEntryLink MockGCP and Golden Log Alignment
- **Context**: Greenfield Step 3 implementation for `DataplexEntryLink` (`dataplex.cnrm.cloud.google.com/v1alpha1`) under issue #16788.
- **Problem**:
  1. `DataplexEntryLink` was not yet supported in MockGCP or registered in `config/tests/samples/create/harness.go`.
  2. In GCP Dataplex API, `CatalogService` handles `EntryLink` synchronously (no LRO), returning the deleted object on `DeleteEntryLink`.
  3. When creating an `EntryLink`, GCP returns `entryLinkType` and `entryReferences[].name` as provided in the request payload, but on subsequent `GetEntryLink` and `DeleteEntryLink` calls, GCP formats `projects/dataplex-types/` to `projects/655216118709/` and resolves project IDs in `entryReferences[].name` to project numbers (`projects/<project-number>/...`).
- **Solution**:
  1. Added `DataplexEntryLink` to supported GroupKinds in `config/tests/samples/create/harness.go`.
  2. Implemented `CreateEntryLink`, `GetEntryLink`, `UpdateEntryLink`, and `DeleteEntryLink` in `mockgcp/mockdataplex/entrylink.go`.
  3. Updated `formatProjectNumberInLink` in `mockgcp/mockdataplex/entry.go` to map system project alias `dataplex-types` to project number `655216118709`.
  4. Formatted `entryLinkType` and `entryReferences[].name` using `s.formatProjectNumberInLink` in `GetEntryLink`, `UpdateEntryLink`, and `DeleteEntryLink`.
  5. Verified mock execution via `hack/compare-mock "fixtures/dataplexentrylink"`, achieving 100% golden log alignment with zero body discrepancies for both `dataplexentrylink-minimal` and `dataplexentrylink-maximal`.
  6. Verified `TestGoldenLogAlignment` and full fixtures test suite `./dev/ci/presubmits/tests-e2e-fixtures-suite dataplex`.
- **Impact**: Fully functional MockGCP support and golden test alignment for DataplexEntryLink.

### [2026-12-13] Triage Judgement Queue and Finalize Greenfield Types for DataplexEncryptionConfig
- **Context**: Greenfield Step 1b implementation for `DataplexEncryptionConfig` (`dataplex.cnrm.cloud.google.com/v1alpha1`) under issue #18196.
- **Problem**:
  1. `DataplexEncryptionConfig` was prepopulated on `master` with open entries in `apis/dataplex/judgement_queue.yaml` for `untriaged-bulk-generation`, `etag-in-spec`, and `location-or-parent-ref`.
  2. In `DataplexEncryptionConfigSpec`, `etag` was generated in the spec rather than observed state.
  3. `key` in the proto was a plain string referencing a Cloud KMS CryptoKey (`projects/{project}/locations/{location}/keyRings/{keyRing}/cryptoKeys/{cryptoKey}`).
  4. The resource is parented directly by `organizations/{organization}/locations/{location}` (not a child resource of another GCP resource), so keeping `OrganizationRef` and `Location` is canonical per `release-blocked-kind` and `PARENT_AND_IDENTITY.md`.
- **Solution**:
  1. Triaged `apis/dataplex/judgement_queue.yaml`: resolved `untriaged-bulk-generation`, `etag-in-spec` (moved to `observedState`), and `location-or-parent-ref` (accepted `organizationRef` + `location`).
  2. Converted unflagged `key` field to `KeyRef *kmsv1beta1.KMSCryptoKeyRef` with `json:"keyRef,omitempty"` in `DataplexEncryptionConfigSpec`.
  3. Moved `DataplexEncryptionConfig:EncryptionConfig` to the non-prepopulate `generate-types` block in `apis/dataplex/generate.sh`.
  4. Regenerated CRDs, types, mapper, controller, and fuzzer using `./apis/dataplex/generate.sh`, `generate-controller`, and `generate-fuzzer`.
  5. Added roundtrip fuzzer unit test `TestDataplexEncryptionConfigFuzzer` in `dataplexencryptionconfig_fuzzer_test.go` and verified 10,000 iterations pass.
  6. Updated `alpha-missingfields.txt` and `spec_dislike_etag.txt` golden test files and confirmed all `apichecks` tests pass.
- **Impact**: Cleanly triaged and finalized KRM types, identity, and fuzzer for DataplexEncryptionConfig.

### [2026-12-13] Greenfield Step 2: Implement Direct Controller, E2E Fixtures, and Fuzzer for DataplexEncryptionConfig
- **Context**: Greenfield Step 2 implementation for `DataplexEncryptionConfig` (`dataplex.cnrm.cloud.google.com/v1alpha1`) under issue #18221.
- **Problem**:
  1. `DataplexEncryptionConfig` is an organization-level GCP resource (`organizations/{organization}/locations/{location}/encryptionConfigs/{encryptionConfig}`).
  2. Recording against real GCP (`./hack/record-gcp`) fails with `403 Forbidden`: `Permission 'dataplex.encryptionConfig.get' denied on 'organizations/128653134652/locations/us-central1/encryptionConfigs/default'` because the test runner service account `overseer-kcc-tester@cnrm-barni-4.iam.gserviceaccount.com` lacks the necessary IAM role (`roles/dataplex.encryptionAdmin`) on the organization `128653134652`, and cannot grant it due to lack of org-level IAM admin permissions.
  3. `AdapterForObject` in `dataplexencryptionconfig_controller.go` called `obj.GetIdentity` before `common.NormalizeGreenfieldReferences`.
  4. In `Update`, `resource.Etag` was not set from `a.actual.Etag`.
  5. In `Export`, `u.SetName(a.id.String())` used the full URI instead of `a.id.EncryptionConfig`, and `OrganizationRef`, `Location`, and `ResourceID` were not set on `obj.Spec`.
- **Solution**:
  1. Updated `dataplexencryptionconfig_controller.go` to normalize greenfield references before `GetIdentity`, set `resource.Name = a.id.String()` on Create for org policy validation, set `resource.Etag = a.actual.Etag` on update, and properly populate `OrganizationRef`, `Location`, `ResourceID` and valid RFC 1123 resource name on `Export`.
  2. Implemented `Delete` to remove finalizers cleanly without attempting GCP delete, since GCP returns `400 Bad Request: Delete action is not supported for encryption config.`.
  3. Created minimal (`us-west1`) and maximal (`europe-west2`) E2E fixtures configured with `cnrm.cloud.google.com/deletion-policy: "abandon"`. Added KMS KeyRing, KMS CryptoKey, ServiceIdentity (`dataplex.googleapis.com`), and IAMPolicyMember granting `roles/cloudkms.cryptoKeyEncrypterDecrypter` in `dependencies.yaml`.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` clearing all 4 entries for `DataplexEncryptionConfig`.
  5. Recorded authentic real-GCP golden logs (`_http.log`, `_http_report.md`, `_audit_probe.log`, and object golden YAML) with 7/7 automated validation checks passing after `roles/dataplex.encryptionAdmin` was granted.
- **Impact**: Full direct controller implementation, fuzzer, and real-GCP golden artifacts verified and committed.








