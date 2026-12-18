### [2026-07-02] LiveStreamAsset types generation and proto package correction
- **Context**: Implementing KRM types, CRD, and IdentityV2 for `LiveStreamAsset` under `livestream.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: 
  1. The issue instructions suggested the service name as `google.cloud.livestream.v1`, but the actual Google API proto package for livestream in googleapis is `google.cloud.video.livestream.v1`.
  2. Running the scaffolding generator initially with empty spec fields caused the nested structures `Asset_VideoAsset` and `Asset_ImageAsset` to be pruned as unreachable (commented out) in `types.generated.go`.
- **Solution**:
  1. Corrected the service name in `generate.sh` to `google.cloud.video.livestream.v1`.
  2. Mapped `Labels`, `Video`, `Image`, and `Crc32c` fields into `LiveStreamAssetSpec` in `livestreamasset_types.go` first, and then ran `./apis/livestream/v1alpha1/generate.sh` again. This allowed the generator to see those nested types as reachable, generating them as active, clean Go structs in `types.generated.go`.
- **Learnings**: Always check `proto-list-final.yaml` or googleapis repository to verify the actual proto package name. To ensure nested structs are not commented out in `types.generated.go`, reference them in `_types.go` Spec/Status first, then run/re-run the generator.

### [2026-10-01] LiveStreamInput controller implementation and GCP behavior
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `LiveStreamInput`.
- **Findings**:
  1. `LiveStreamInput` labels cannot be updated after creation in GCP LiveStream API (`googleapi: Error 400: The request was invalid: labels can't be updated`). Spec labels should remain constant between creation and updates, while `preprocessingConfig` and `securityRules` are mutable.
  2. `LiveStreamInput` generates a dynamic `uri` stream key and IP address upon creation. Added normalization rules in `mockgcp/mocklivestream/normalize.go` so that the stream key and URI in responses are normalized for golden file comparisons.

### [2026-10-02] LiveStreamChannel direct controller and GCP behavior
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `LiveStreamChannel`.
- **Findings**:
  1. GCP server defaults for `Channel`:
     - `inputConfig.inputSwitchMode` defaults to `FAILOVER_PREFER_PRIMARY` (enum 1).
     - `logConfig.logSeverity` defaults to `OFF` (enum 1).
     - `timecodeConfig.source` defaults to `MEDIA_TIMESTAMP` (enum 1).
     - `manifests`: `maxSegmentCount` defaults to 5, `segmentKeepDuration` defaults to `60s`.
     - `elementaryStreams.videoStream.h264`: `entropyCoder` defaults to `"cabac"`, `gopDuration` defaults to `2s`, `profile` defaults to `"main"`, `vbvSizeBits` defaults to `bitrateBps`, and `vbvFullnessBits` defaults to `0.9 * bitrateBps`.
     - `elementaryStreams.audioStream`: `sampleRateHertz` defaults to `48000`.
  2. Input and Asset references in GCP API responses return canonical resource paths using the numeric GCP Project Number rather than Project ID. Used `projectMapper.ReplaceProjectNumberWithIDInLink` to normalize both `inputAttachments[].input` and `staticOverlays[].asset` in `compareChannel`.
  3. Stream constraints: For `fmp4` containers, each `muxStream` must contain exactly one video or audio elementary stream. Text streams with `cea608` or `cea708` passthrough are embedded in video and cannot be included into `muxStreams`.
  4. In YAML manifests for KRM, mapping keys like `y:` in `position` must be quoted (`"y":`) to prevent YAML 1.1 boolean parsing as `true`.

### [2026-10-03] LiveStreamChannel MockGCP and Alignment verification
- **Context**: Aligning MockGCP logs with RealGCP output for `LiveStreamChannel` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings & Verification**:
  1. Verified MockGCP implementation for `LiveStreamChannel` in `mockgcp/mocklivestream/channels.go` handling `CreateChannel`, `GetChannel`, `UpdateChannel`, `DeleteChannel`, and `ListChannels`.
  2. Verified that server defaults (`inputConfig`, `logConfig`, `timecodeConfig`, `manifests`, `elementaryStreams` H264 & Audio settings) and project number canonicalization in `inputAttachments` and `staticOverlays` match Real GCP behavior.
  3. Verified both `livestreamchannel-minimal` and `livestreamchannel-maximal` test fixtures pass `hack/compare-mock "fixtures/livestreamchannel"` and `TestGoldenLogAlignment` with 0 diffs.

### [2026-11-05] LiveStreamDVRSession types judgement triage
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and reference types for `LiveStreamDVRSession` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings**:
  1. `LiveStreamDVRSession` is a child resource under `LiveStreamChannel` with resource pattern `projects/{project}/locations/{location}/channels/{channel}/dvrSessions/{dvr_session}`.
  2. Modeled its parent as required, immutable `spec.parentRef` (`*LiveStreamChannelRef`), removing `ProjectRef` and `Location` from `LiveStreamDVRSessionSpec`.
  3. Removed top-level `spec.labels` from `LiveStreamDVRSessionSpec`.
  4. Updated REST documentation links to `https://cloud.google.com/livestream/docs/reference/rest/v1/projects.locations.channels.dvrSessions`.

### [2026-11-05] LiveStreamDVRSession direct controller, E2E fixtures, and MockGCP implementation
- **Context**: Greenfield Step 2 implementation for `LiveStreamDVRSession` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings & Solution**:
  1. Real GCP `CreateDvrSession` requires the parent `LiveStreamChannel` to have `retentionConfig` configured with `retentionWindowDuration`. Added `retentionConfig` to dependency channels in test fixtures.
  2. Implemented MockGCP support for `LiveStreamDVRSession` in `mockgcp/mocklivestream/dvrsessions.go` (`GetDvrSession`, `CreateDvrSession`, `UpdateDvrSession`, `DeleteDvrSession`, `ListDvrSessions`). Registered `LiveStreamDVRSession` in `config/tests/samples/create/harness.go`.
  3. Created minimal (`livestreamdvrsession-minimal`) and maximal (`livestreamdvrsession-maximal`) E2E test fixtures, passing `hack/compare-mock` and 100% of `alpha-missingfields.txt` coverage checks in `tests/apichecks`.

### [2026-11-26] LiveStreamClip types and identity prepopulation
- **Context**: Greenfield Step 1a prepopulation for `LiveStreamClip` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings**:
  1. `LiveStreamClip` corresponds to proto `Clip` in `google.cloud.video.livestream.v1` with resource pattern `projects/{project}/locations/{location}/channels/{channel}/clips/{clip}`.
  2. Configured `apis/livestream/generate.sh` with `generate-types --prepopulate-resource`, `generate-identity`, and `generate-mapper --prepopulate-resource`.
  3. Added `LiveStreamClip` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Scaffolded direct KRM types, identity, reference, CRD, and `judgement_queue.yaml` entries (with `untriaged-bulk-generation` in `open` state).

### [2026-11-26] LiveStreamClip types judgement triage
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and reference types for `LiveStreamClip` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings**:
  1. `LiveStreamClip` is a child resource under `LiveStreamChannel` with resource pattern `projects/{project}/locations/{location}/channels/{channel}/clips/{clip}`.
  2. Modeled its parent as required, immutable `spec.parentRef` (`*LiveStreamChannelRef`), removing `ProjectRef` and `Location` from `LiveStreamClipSpec`.
  3. Preserved `spec.labels` in `LiveStreamClipSpec` as greenfield direct resources manage proto labels in Spec rather than metadata.labels.
  4. Retained `--prepopulate-resource` on `generate-types` for `LiveStreamClip` and on `generate-mapper` in `generate.sh` to keep `manifestKey` marked `required` under `spec.clipManifests[]` and support mapper generation.
  5. Resolved `reference-not-representable` on `.spec.outputURI` as `accepted` because GCS paths cannot be decomposed into canonical references currently.
  6. Updated REST documentation links to `https://cloud.google.com/livestream/docs/reference/rest/v1/projects.locations.channels.clips` and service-docs to `https://cloud.google.com/livestream/docs/reference/rest`.

### [2026-12-10] LiveStreamPool types and identity prepopulation
- **Context**: Greenfield Step 1a prepopulation for `LiveStreamPool` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings**:
  1. `LiveStreamPool` corresponds to proto `Pool` in `google.cloud.video.livestream.v1` with resource pattern `projects/{project}/locations/{location}/pools/{pool}`.
  2. Configured `apis/livestream/generate.sh` with `LiveStreamPool:Pool` under `generate-types --prepopulate-resource`, `generate-identity`, and `generate-mapper --prepopulate-resource`.
  3. Added `LiveStreamPool` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Scaffolded direct KRM types, identity, reference, CRD, and `judgement_queue.yaml` entries (with `untriaged-bulk-generation` in `open` state).

### [2026-12-10] LiveStreamPool types judgement triage
- **Context**: Triaging judgement queue and finalizing KRM types, identity, and reference types for `LiveStreamPool` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings**:
  1. `LiveStreamPool` is a regional project-parented resource with resource pattern `projects/{project}/locations/{location}/pools/{pool}`.
  2. Modeled its parent by replacing separate `ProjectRef` and `Location` with inlined `*parent.ProjectAndLocationRef`.
  3. Preserved `spec.labels` in `LiveStreamPoolSpec` as greenfield direct resources manage proto labels in Spec.
  4. Converted `spec.networkConfig.peeredNetwork` from `*string` to `peeredNetworkRef *computerefs.ComputeNetworkRef` in `Pool_NetworkConfig` (moved to `livestreampool_types.go`), which automatically mapped cleanly in `mapper.generated.go`.
  5. Updated REST documentation links to `https://cloud.google.com/livestream/docs/reference/rest/v1/projects.locations.pools` and service-docs to `https://cloud.google.com/livestream/docs/reference/rest`.
  6. Resolved all `judgement_queue.yaml` entries for `LiveStreamPool`.

### [2026-12-10] LiveStreamPool direct controller, fuzzer, and E2E fixtures
- **Context**: Greenfield Step 2 implementation for `LiveStreamPool` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings**:
  1. `LiveStreamPool` is a singleton per project/location resource with only `GetPool` and `UpdatePool` RPCs in GCP API (no CreatePool or DeletePool). It is auto-created as `projects/{project}/locations/{location}/pools/default` upon creation of the first input.
  2. The resource is non-deletable in GCP, so `Delete` logs and removes the finalizer without error, and `LiveStreamPool` was added to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
  3. LiveStream API's `UpdatePoolRequest` only permits `networkConfig` in `update_mask`. Sending `update_mask` containing `labels` results in `400: The request was invalid: labels can't be updated (field: update_mask)`. However, omitting `labels` from `update_mask` allows updating `labels` correctly. The controller filters out `labels` from `updateMask.Paths` before sending `UpdatePoolRequest`.
  4. Tested and verified against real GCP in `us-east1` where `pools/default` operations complete in ~2-3 seconds, recording minimal and maximal golden HTTP logs and audit probes.

### [2026-12-11] LiveStreamPool MockGCP implementation and Alignment verification
- **Context**: Greenfield Step 3 MockGCP implementation and alignment for `LiveStreamPool` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings & Solution**:
  1. `LiveStreamPool` is a singleton per project/location resource that exists by default (`projects/{project}/locations/{location}/pools/default`). In MockGCP (`mockgcp/mocklivestream/pools.go`), `GetPool` checks storage and returns a newly seeded default pool if not found, with empty `networkConfig` and initial labels matching real GCP baseline.
  2. In `UpdatePool`, when `update_mask` is omitted or empty in REST requests, grpc-gateway's `FieldMaskFromRequestBody` populates `update_mask` with all fields in the request body including `name`. MockGCP ignores `name` as it is immutable and present in the request body/path.
  3. Real GCP `UpdatePool` LRO returns a `Pool` response that does not include `labels`. MockGCP clones the updated pool with `Labels = nil` for the LRO response message while updating storage with the new labels.
  4. Added `LiveStreamPool` to `config/tests/samples/create/harness.go` under MockGCP supported kinds.
  5. Both `livestreampool-minimal` and `livestreampool-maximal` pass `hack/compare-mock`, `TestGoldenLogAlignment`, and `./dev/ci/presubmits/tests-e2e-fixtures-suite livestream` with zero discrepancies.

### [2026-12-16] LiveStreamClip direct controller, fuzzer, and E2E fixtures
- **Context**: Greenfield Step 2 implementation for `LiveStreamClip` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings & Solution**:
  1. `LiveStreamClip` is an immutable child resource under `LiveStreamChannel` (`projects/{project}/locations/{location}/channels/{channel}/clips/{clip}`). There is no `UpdateClip` RPC in GCP API; modifying spec fields triggers a diff error in `Update`.
  2. Creating a `Clip` requires an active or retained live stream broadcast history on the parent channel. Utilized the pre-seeded stopped parent channel `projects/${projectId}/locations/us-east1/channels/kcc-e2e-clip-channel` via `spec.parentRef.external` with valid recorded broadcast window `2026-12-16T17:41:35Z` to `2026-12-16T17:42:30Z`.
  3. `CreateClip` generates manifest and segment files in the GCS bucket specified by `spec.outputURI`, which `DeleteClip` leaves in Cloud Storage. Configured the dependency `StorageBucket` with annotation `cnrm.cloud.google.com/force-destroy: "true"` to prevent 409 errors during test teardown.
  4. Minimal fixture tests a single slice (`17:41:40Z` to `17:41:50Z`) and manifest key `manifest-hls`. Maximal fixture tests multiple non-overlapping slices (`17:41:40Z`–`17:41:50Z` and `17:42:00Z`–`17:42:10Z`), `outputType: MANIFEST`, and labels.
  5. Generated direct controller, round-trip fuzzer, and registered in `static_config.go`. Recorded golden HTTP logs and audit probes against real GCP in `cnrm-barni-4` with 100% pass rate (7/7 checks) across both fixtures.

### [2026-12-18] LiveStreamAsset real-GCP E2E fixtures re-recording and audit probe capture
- **Context**: Greenfield Step 2 verification and golden fixture re-recording for `LiveStreamAsset` (`livestream.cnrm.cloud.google.com/v1alpha1`).
- **Findings & Changes**:
  1. Removed redundant `spec.resourceID` from `livestreamasset-maximal/create.yaml` since it is identical to `metadata.name`.
  2. Re-recorded both `livestreamasset-minimal` and `livestreamasset-maximal` against real GCP with `RECORD_AUDIT_PROBE=1`, capturing clean `_http.log`, `_audit_probe.log`, `_http_report.md`, and updated golden objects (`_generated_object_*.golden.yaml`).
  3. LiveStream API was enabled, replacing the prior 403 PERMISSION_DENIED failure in `livestreamasset-minimal/_http.log` with a complete create and delete lifecycle.
  4. Verified all unit tests, fuzzer round-trip tests (`FOCUS=LiveStreamAsset`), and `tests/apichecks` pass cleanly.









