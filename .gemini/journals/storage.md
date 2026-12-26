### [2026-12-13] Triaging StorageRapidCache KRM types and Identity
- **Context**: Triaged `judgement_queue.yaml` and finalized direct KRM types and identity for `StorageRapidCache` (`google.storage.control.v2`).
- **Problem**:
  1. Proto declares two resource patterns (`projects/{project}/buckets/{bucket}/rapidCaches/{rapid_cache}` and `b/{bucket}/rapidCaches/{rapidcacheid}`). `generate-identity` defaulted to the non-standard `b/{bucket}/...` pattern.
  2. `StorageRapidCache` is a child of `StorageBucket` (`projects/{project}/buckets/{bucket}`), but `ProjectRef` was originally scaffolded instead of `spec.parentRef`.
  3. `CreateRapidCacheRequest` does not have a dedicated `rapid_cache_id` parameter, causing `generate-identity` to flag `identity-server-generated-id`.
  4. `spec.zone` was flagged under `location-or-parent-ref`.
  5. The resource documentation link guessed a non-existent `/v2/projects.buckets.rapidCaches` page.
- **Solution**:
  1. Modeled the parent as `ParentRef *storagev1beta1.StorageBucketRef` with `+required` and `parentRef is immutable` validation, removing `ProjectRef`.
  2. Configured `--pattern StorageRapidCache=projects/{project}/buckets/{bucket}/rapidCaches/{rapidCache}` in `apis/storage/generate.sh`.
  3. Confirmed `ServerGeneratedIdentity` correctly handles both server-assigned and client-specified IDs with `status.externalRef` drift cross-checking in `GetIdentity`.
  4. Kept `spec.zone` as a plain string representing the cache runtime zone (not a hierarchy field).
  5. Updated the resource documentation URL to `https://cloud.google.com/storage/docs/rapid/rapid-cache` and removed `+kcc:guess=source-link`.
  6. Triaged and resolved all entries in `apis/storage/judgement_queue.yaml`.
  7. Re-recorded `alpha-missingfields.txt` to reflect the updated `spec.parentRef`.

### [2026-12-13] Implementing Direct Controller and Fuzzer for StorageRapidCache
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and E2E fixtures for `StorageRapidCache` (`google.storage.control.v2`).
- **Findings & Architecture**:
  1. **StorageControl REST vs gRPC**: Storage Control API (`google.storage.control.v2`) does not support the GAPIC REST client (`NewStorageControlRESTClient` sends `$alt=json` which GCS rejects with `400 Invalid argument: Invalid query parameter: $alt`). Following Standard 1, `m.client(ctx)` falls back to `gcp.NewStorageControlClient(ctx, opts...)` with `m.config.GRPCClientOptions()`.
  2. **Storage Control Resource Path Formatting**: GCS Control API strictly requires GCP request paths to start with `projects/_/buckets/{bucket}` (sending project ID returns `InvalidArgument: The resource name must begin with 'projects/_'`). The controller formats parent paths as `projects/_/buckets/{bucket}` and resource names as `projects/_/buckets/{bucket}/rapidCaches/{rapidCache}` when invoking the GCP client, while `status.externalRef` and `a.id` retain the canonical project ID resolved from `spec.parentRef`.
  3. **Mapper Isolation**: Kept `storagerapidcache_mapper.go` isolated under `pkg/controller/direct/storage/` matching `TestDirectResourceFileNaming` without touching `storagebucket`'s `mapper.generated.go`.
  4. **Live GCP Availability**: Probing `CreateRapidCache` on real GCP returns `rpc error: code = InvalidArgument desc = Rapid Cache feature is disabled.` because Rapid Cache is an invitation-only early access allowlist feature in GCP Storage Control.
  5. **RapidCache Deletion**: GCS Control API deactivates Rapid Cache instances via `DisableRapidCache` (`controlpb.DisableRapidCacheRequest`) returning an LRO `*control.DisableRapidCacheOperation`. In `Delete`, the adapter invokes `DisableRapidCache` and waits on the operation, avoiding orphaning active cache allocations in GCP upon KCC resource deletion.

### [2026-12-19] Prepopulating StorageIntelligenceConfig KRM types, Identity, and Judgement Queue
- **Context**: Prepopulated initial direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `StorageIntelligenceConfig` (`google.storage.control.v2.IntelligenceConfig`).
- **Details**:
  1. Configured `generate-types` and `generate-identity` for `StorageIntelligenceConfig:IntelligenceConfig` with `--prepopulate-resource` in `apis/storage/generate.sh`.
  2. Placed `StorageIntelligenceConfig` alphabetically into `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  3. Emitted open judgement queue items in `apis/storage/judgement_queue.yaml` (`untriaged-bulk-generation`, `identity-multi-pattern`, `identity-not-in-cai`, `verify-resource-docs-link`, `possible-reference-by-description` on bucketIDRegexes, and `location-or-parent-ref`).
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for untriaged alpha fields.

### [2026-12-19] Triaging StorageIntelligenceConfig KRM types and Identity
- **Context**: Triaged `judgement_queue.yaml` and finalized direct KRM types and identity for `StorageIntelligenceConfig` (`google.storage.control.v2.IntelligenceConfig`).
- **Details**:
  1. Modeled root hierarchy scopes using optional `ProjectRef`, `FolderRef`, and `OrganizationRef` on `StorageIntelligenceConfigSpec` with CEL validation ensuring at most one is set.
  2. Retained `Location *string` on Spec.
  3. Removed inapplicable `ResourceID` from singleton Spec.
  4. Generated multi-parent IdentityV2 supporting `projects/`, `folders/`, and `organizations/` hierarchy scopes.
  5. Updated resource documentation URL to `https://cloud.google.com/storage/docs/configure-storage-intelligence` and removed `+kcc:guess=source-link`.
  6. Resolved `bucketIDRegexes` entries as `not-applicable` (RE2 regex matchers) and recorded them in `tests/apichecks/testdata/exceptions/refs_deferred.txt` without modifying shared generator tooling.
  7. Triaged and resolved all entries in apis/storage/judgement_queue.yaml.
  8. Re-recorded alpha-missingfields.txt to reflect the updated fields (projectRef, organizationRef).

  ### [2026-12-19] Direct Controller, Fuzzer, and E2E Fixtures for StorageIntelligenceConfig
  - **Context**: Implemented direct controller, round-trip fuzzer, and recorded real-GCP E2E fixtures for `StorageIntelligenceConfig` (`google.storage.control.v2`).
  - **Details**:
  1. Isolated mapper functions in `pkg/controller/direct/storage/storageintelligenceconfig_mapper.go` to prevent clobbering existing `storage` service mappers.
  2. Implemented `StorageIntelligenceConfig` direct controller using `cloud.google.com/go/storage/control/apiv2` REST client (`NewStorageControlRESTClient`).
  3. Handled singleton configuration semantics: GCP Storage Control API does not provide Create or Delete RPCs for `IntelligenceConfig` (Get and Update only). The controller handles `Create` via Update, and `Delete` removes the finalizer without deleting the GCP resource.
  4. Registered `StorageIntelligenceConfig` as a direct controller in `pkg/controller/resourceconfig/static_config.go`.
  5. Added `StorageIntelligenceConfig` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` and `loader_test.go` to account for the absence of a DELETE RPC in GCP Storage Control API.
  6. Added folder- and organization-scoped intelligenceConfig templates to `ignoredTemplates` in `pkg/gcpurls/registry_test.go`.
  7. Created minimal, maximal (testing `includedCloudStorageLocations` / `includedCloudStorageBuckets`), and excluded (testing `excludedCloudStorageLocations` / `excludedCloudStorageBuckets`) E2E fixtures and recorded clean golden HTTP logs against real GCP.

### [2026-12-19] Adding enableObjectRetention to StorageBucket
- **Context**: Added `enableObjectRetention` to `StorageBucket` (`storage.cnrm.cloud.google.com/v1beta1`) via Terraform controller.
- **Details**:
  1. Patched vendored Terraform Google Beta provider `resource_storage_bucket.go` to add `enable_object_retention` schema (`TypeBool`, `Optional: true`, `ForceNew: true`), pass `insertCall.EnableObjectRetention(true)` on `Buckets.Insert`, and map live state in `setStorageBucket` via `flattenBucketObjectRetention`.
  2. Added `EnableObjectRetention *bool` to `StorageBucketSpec` in `apis/storage/v1beta1/storagebucket_types.go` and regenerated CRD manifests and documentation.
  3. Aligned MockGCP in `mockgcp/mockstorage/bucket.go` to populate `ObjectRetention` (`mode: "Enabled"`) when `req.GetEnableObjectRetention()` is true.
  4. Scoped re-reconciliation testing in `tests/e2e/ratcheting.go` to `storagebucketobjectretention` so existing fixtures without SSA compatibility remain untouched while validating the new fixture with re-reconciliation.




