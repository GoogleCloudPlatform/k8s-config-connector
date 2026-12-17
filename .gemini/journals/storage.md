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
