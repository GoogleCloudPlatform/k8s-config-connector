### [2026-10-06] NetAppActiveDirectory Greenfield Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for Greenfield resource `NetAppActiveDirectory`.
- **Problem**:
  1. `netBiosPrefix` in GCP NetApp Volumes must be at most 10 characters (otherwise GCP returns `400: Invalid netbios prefix, length must not be longer than 10 characters`).
  2. GCP defaults `organizational_unit` to `"CN=Computers"` on the server side when omitted.
- **Solution**:
  1. Used concise static prefixes (`adnetbios` / `maxnetbios`) for fixture test configurations.
  2. Handled server default for `organizational_unit` in `compareActiveDirectory` to prevent unwanted diffs and extra updates during re-reconciliation.
- **Impact**: All minimal and maximal fixtures successfully verified, recorded against real GCP, and passed re-reconciliation testing.

### [2026-11-26] NetAppStoragePool Types Finalization
- **Context**: Greenfield Step 1b types finalization and judgement queue triage for `NetAppStoragePool`.
- **Hierarchy & References**:
  - `StoragePool` is regional project-parented (`projects/{project}/locations/{location}/storagePools/{storagePool}`), so `ProjectRef` and `Location` were replaced by inlined `*parent.ProjectAndLocationRef`.
  - Converted `network` to `networkRef` (`*computerefs.ComputeNetworkRef`).
  - Converted `active_directory` to `activeDirectoryRef` (`*NetAppActiveDirectoryRef`).
  - Converted `kms_config` to `kmsConfigRef` (`*NetAppKMSConfigRef`).
- **Fields & Conventions**:
  - `spec.labels` was removed in accordance with KCC conventions (`metadata.labels` managed by KCC).
  - Deprecated field `global_access_allowed` was verified omitted from Spec.
  - `spec.zone` was kept as a plain string parameter specifying the active zone for regional storage pools.

### [2026-11-26] NetAppStoragePool Greenfield Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for Greenfield resource `NetAppStoragePool`.
- **GCP NetApp Volumes API Behaviors**:
  1. `network`: GCP converts project ID in `projects/<project-id>/global/networks/<name>` to project number `projects/<project-number>/global/networks/<name>` upon creation, and `network` cannot be updated (returns `400: invalid update mask path "network"`). Added normalization logic in `StoragePoolAdapter.Update` to normalize network string when pointing to the same network.
  2. `zone` & `replicaZone`: These fields are write-only / create-only parameters for regional storage pools and are not returned in GET/LIST responses by the GCP API. Furthermore, including them in `updateMask` causes GCP to fail with `400: invalid update mask path "replica_zone"`. Added normalization in `StoragePoolAdapter.Update` adopting actual state when empty to prevent false update diffs.
  3. `labels`: Handled via `label.GCPLabels` on creation and `common.CompareGreenfieldSpecAndLabels` on update.
- **Fixtures & Tests**:
  - `netappstoragepool-minimal` and `netappstoragepool-maximal` fixtures recorded and verified against real GCP with clean CREATE -> UPDATE -> RE-RECONCILE -> DELETE lifecycles.

### [2026-11-27] NetAppVolume Types Finalization
- **Context**: Greenfield Step 1b types finalization and judgement queue triage for `NetAppVolume`.
- **Hierarchy & References**:
  - `Volume` is regional project-parented (`projects/{project}/locations/{location}/volumes/{volume}`), so `ProjectRef` and `Location` were replaced by inlined `*parent.ProjectAndLocationRef`.
  - Converted `storagePool` to `storagePoolRef` (`*NetAppStoragePoolRef`).
  - Converted `backupConfig.backupPolicies` to `backupPolicyRefs` (`[]BackupPolicyRef`) and `backupConfig.backupVault` to `backupVaultRef` (`*BackupVaultRef`).
  - Converted `blockDevices[].hostGroups` to `hostGroupRefs` (`[]NetAppHostGroupRef`).
  - Converted `hybridReplicationParameters.replication` to `replicationRef` (`*NetappReplicationRef`).
  - Created external-only references `NetAppBackupRef` and `NetAppSnapshotRef` for `restoreParameters.sourceBackupRef` and `restoreParameters.sourceSnapshotRef`.
- **Fields & Conventions**:
  - `spec.labels` is preserved on `NetAppVolumeSpec` per Greenfield direct conventions.
  - Moved child structs `BackupConfig` (plus `BackupConfigObservedState`), `BlockDevice` (plus `BlockDeviceObservedState`), `HybridReplicationParameters`, and `RestoreParameters` into `netappvolume_types.go`.
  - Added custom mapper functions in `pkg/controller/direct/netapp/netappvolume_mapper.go` for `BackupConfig` and `RestoreParameters` to handle irregular pluralization and oneof proto source fields.

### [2026-11-27] NetAppVolume Greenfield Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for Greenfield resource `NetAppVolume`.
- **GCP NetApp Volumes API Behaviors**:
  1. `storagePool`: GCP NetApp Volumes requires `storagePool` in `CreateVolumeRequest` and `UpdateVolumeRequest` payloads to be the short storage pool ID (`<storagePoolId>`) rather than the fully-qualified resource name (`projects/<project>/locations/<location>/storagePools/<name>`). Supplying the full resource name causes the backend to prepend the parent resource prefix, producing `GetInternalStoragePool failed for "projects/.../locations/.../storagePools/projects/...": Malformed name`. Normalized `StoragePool` to `tokens[len(tokens)-1]` in `VolumeAdapter.Create`, `VolumeAdapter.Update`, and the `normalize` callback in `CompareGreenfieldSpec`. In `VolumeAdapter.Export`, formatted the exported `StoragePoolRef.External` back to the canonical fully-qualified resource URL.
  2. `Private Service Access (PSA)`: GCP Cloud NetApp Volumes requires VPC peering with service `netapp.servicenetworking.goog` on the consumer network (e.g. `gcloud services vpc-peerings connect --service=netapp.servicenetworking.goog`).
  3. `Fuzzer FilterStatus for Volume_CloneDetails`: The Go client protobuf struct `pb.Volume_CloneDetails` includes `SplitState` (added in newer SDK releases), which is not part of the pinned KRM `Volume_CloneDetailsObservedState`. Configured `f.FilterStatus` in `netappvolume_fuzzer.generated.go` to zero out `SplitState` during fuzz round-trips.
- **Fixtures & Tests**:
  - `netappvolume-minimal` and `netappvolume-maximal` recorded against real GCP. Both fixtures passed all 7 automated checks (V1 through V7) in `_http_report.md` with complete and clean CREATE -> UPDATE -> RE-RECONCILE -> DELETE lifecycles.

### [2026-11-29] NetappReplication Types Finalization
- **Context**: Greenfield Step 1b types finalization and judgement queue triage for `NetappReplication`.
- **Hierarchy & Parent**:
  - `NetappReplication` is a child resource under `NetAppVolume` (`projects/{project}/locations/{location}/volumes/{volume}/replications/{replication}`).
  - Modeled parent as required immutable `spec.parentRef` (`*NetAppVolumeRef`), removing `ProjectRef` and `Location`.
  - Identity implements `IdentityV2` using `spec.parentRef` and `ResourceID`.
- **References & Nested Structs**:
  - Moved `DestinationVolumeParameters` into `netappreplication_types.go` and converted `storagePool` to `storagePoolRef` (`*NetAppStoragePoolRef`).
  - Marked `destinationVolumeParameters.volumeID` as `not-applicable` (desired destination volume resource ID to be created, not an existing resource reference).
  - Preserved `spec.labels` on `NetappReplicationSpec` per Greenfield direct conventions.
- **Controller & Fuzzer**:
  - Regenerated controller and fuzzer in lockstep using `dev/tools/controllerbuilder` (`generate-controller` and `generate-fuzzer`), adding `common.NormalizeGreenfieldReferences` and updating labels in fuzzer. Fuzzer tests pass cleanly.

### [2026-11-29] NetappQuotaRule Greenfield Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for Greenfield resource `NetappQuotaRule`.
- **GCP NetApp Volumes API Behaviors**:
  1. `parentRef`: Child of `NetAppVolume` (`projects/{project}/locations/{location}/volumes/{volume}`).
  2. `types & targets`: Supports `DEFAULT_USER_QUOTA` and `DEFAULT_GROUP_QUOTA` (no target needed), as well as `INDIVIDUAL_USER_QUOTA` and `INDIVIDUAL_GROUP_QUOTA` with `target` as UID or GID.
  3. `updateMask`: Updates correctly propagate `diskLimitMib`, `description`, and `labels` via updateMask.
  4. `Export`: Populated `obj.Spec.ParentRef = &krm.NetAppVolumeRef{External: a.id.ParentString()}` and `obj.Spec.ResourceID = direct.LazyPtr(a.id.QuotaRule)` in `QuotaRuleAdapter.Export`.
- **Fixtures & Tests**:
  - `netappquotarule-minimal` and `netappquotarule-maximal` recorded against real GCP. Both fixtures passed all 7 automated checks (V1 through V7) in `_http_report.md` with complete and clean CREATE -> UPDATE -> RE-RECONCILE -> DELETE lifecycles.
  - Updated `alpha-missingfields.txt` as all spec fields (`description`, `diskLimitMIB`, `labels`, `parentRef`, `target`, `type`) are covered.

### [2026-11-29] NetappQuotaRule Greenfield MockGCP and Alignment
- **Context**: Implementing Phase 3 (MockGCP and Alignment) for Greenfield resource `NetappQuotaRule`.
- **Mock Service Implementation**:
  - Implemented `GetQuotaRule`, `ListQuotaRules`, `CreateQuotaRule`, `UpdateQuotaRule`, and `DeleteQuotaRule` in `mockgcp/mocknetapp/quotarule.go` implementing `pb.NetAppServer`.
  - Added parent volume validation in `CreateQuotaRule` ensuring the parent volume exists before creating the quota rule.
  - Handled defaults (`State = READY`, `StateDetails = "Available for use"`) on both mutation (`CreateQuotaRule`, `UpdateQuotaRule`) and retrieval (`GetQuotaRule`, `ListQuotaRules`) paths.
  - Field updates handled through `fields.UpdateByFieldMask`.
  - Supported asynchronous long-running operations (LROs) for create, update, and delete verbs.
- **Harness & Fixtures**:
  - Registered `NetappQuotaRule` in `config/tests/samples/create/harness.go` under mock-supported GroupKinds.
  - Generated and verified `_http_mock.log` for both minimal (`netappquotarule-minimal`) and maximal (`netappquotarule-maximal`) fixtures.
  - Verified `TestGoldenLogAlignment` and `./dev/ci/presubmits/tests-e2e-fixtures-suite netapp` pass with 0 discrepancies and all 15 tests green.

### [2026-11-29] NetappReplication Greenfield Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for Greenfield resource `NetappReplication`.
- **GCP NetApp Volumes API Behaviors & Discoveries**:
  1. `Supported Region Pairs & Service Levels`: GCP NetApp Volumes cross-region volume replication requires specific supported region pairs (e.g., `us-central1` and `us-east4`). Used `us-central1` (source) and `us-east4` (destination) with `serviceLevel: STANDARD`.
  2. `Create Lifecycle & READY State`: The `CreateReplication` LRO may complete before the replication finishes the initial setup and reaches `READY` (initial state is `CREATING` / `PREPARING`). Added polling in `ReplicationAdapter.Create` until `created.GetState() == netapppb.Replication_READY` before marking the resource ready.
  3. `Delete Lifecycle Requirements`:
     - If deleted while in `PREPARING` or before `READY`, GCP returns `400: Replication in preparing state. Please wait until replication is in 'READY' STATE and try again later.` The controller waits until `state` is `READY` before proceeding with deletion.
     - A replication cannot be deleted while in `MIRRORED` state; GCP requires stopping it first (`Cannot delete this replication in current state. Please STOP the replication before deleting`). The controller invokes `StopReplication(Force: true)` and waits until `mirrorState` is `STOPPED`.
     - Deleting a replication in GCP breaks the relationship but leaves the destination volume behind in the destination storage pool. The controller automatically cleans up the destination volume created by the replication (`DeleteVolume(Force: true)`), allowing the destination storage pool to be deleted cleanly without hitting `Error deleting pool - Pool still contains volumes`.
  4. `Source Volume Deletion`: Volume replication creates internal replication snapshots on the source volume. Set `Force: true` in `DeleteVolumeRequest` in `netappvolume_controller.go` so volumes that participated in replication can be deleted cleanly without being blocked by nested replication snapshots.
- **Fixtures & Tests**:
  - `netappreplication-minimal` and `netappreplication-maximal` fixtures recorded against real GCP (`RECORD_AUDIT_PROBE=1`).
  - Both fixtures passed all 7 automated checks (V1 through V7) in `_http_report.md` with complete and clean CREATE -> UPDATE -> DELETE lifecycles.

### [2026-12-10] NetAppBackup Greenfield Types Prepopulation
- **Context**: Prepopulating direct KRM types, identity, CRD, and judgement queue for Greenfield resource `NetAppBackup` (Step 1a: `prepopulate/SKILL.md`).
- **Configuration & Flags**:
  - `NetAppBackup` has pattern `projects/{project}/locations/{location}/backupVaults/{backupVault}/backups/{backup}`. Because the leaf collection is `backups`, `controllerbuilder generate-types` flagged it as a suspected point-in-time backup resource. Added `--allow-non-declarative` to `generate-types` in `apis/netapp/generate.sh`.
- **Identity & References**:
  - Replaced earlier handwritten external-only reference placeholders (`netappbackup_identity.go`, `netappbackup_reference.go`, and `netappbackup_identity_test.go` from commit 521b453) with standard deterministic generation via `generate-identity` (`netappbackup_identity.generated.go`, `netappbackup_reference.generated.go`, and `netappbackup_identity_generated_test.go`).
  - NetAppVolume's `sourceBackupRef` schema automatically gained `name` and `namespace` fields in the generated CRD alongside `external`.
- **Blocklist & Exceptions**:
  - Added `NetAppBackup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Re-recorded `alpha-missingfields.txt` and removed resolved `netappbackup` naming violations from `naming_violations.txt`.

### [2026-12-10] NetAppSnapshot Types Prepopulation
- **Context**: Greenfield Step 1a prepopulation for `NetAppSnapshot` (`netapp.cnrm.cloud.google.com/v1alpha1`) backing proto `google.cloud.netapp.v1.Snapshot`.
- **Prepopulation & Identity**:
  - Replaced earlier stub reference and identity files (`netappsnapshot_identity.go`, `netappsnapshot_reference.go`, and `netappsnapshot_identity_test.go`, which were external-only reference placeholders for `NetAppVolume`) with standard deterministic generated files (`netappsnapshot_identity.generated.go`, `netappsnapshot_reference.generated.go`, and `netappsnapshot_identity_generated_test.go`).
  - Added `--allow-non-declarative` to `generate-types` in `apis/netapp/generate.sh` because `NetAppSnapshot` represents a point-in-time snapshot resource.
  - Emitted `netappsnapshot_types.go`, CRD, mappers, and open entries in `apis/netapp/judgement_queue.yaml`.
  - Added `NetAppSnapshot` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Updated `tests/apichecks` golden files (`alpha-missingfields.txt` and removed resolved entries from `naming_violations.txt`).

### [2026-12-10] NetAppSnapshot Types Judgement Queue Triage
- **Context**: Triaging `apis/netapp/judgement_queue.yaml` entries and finalizing direct KRM types, identity, and references for Greenfield resource `NetAppSnapshot` (`netapp.cnrm.cloud.google.com/v1alpha1`) following Step 1b (`judgement/SKILL.md`).
- **Parent & Hierarchy**:
  - `NetAppSnapshot` is a child resource under `NetAppVolume` with resource pattern `projects/{project}/locations/{location}/volumes/{volume}/snapshots/{snapshot}`.
  - Replaced `projectRef` and `location` with a single required immutable `spec.parentRef` (`*NetAppVolumeRef`) following `go/kcc-oneparent` and Case B of `PARENT_AND_IDENTITY.md`.
  - Re-ran `./apis/netapp/generate.sh`, updating `netappsnapshot_identity.generated.go` to parse and build the snapshot identity from `spec.parentRef`.
- **Judgement Queue**:
  - Resolved `identity-root-unknown`, `location-or-parent-ref`, and `parent-ref-guessed` with `resolution: edited`.
  - Audited proto fields against KRM types: preserved `description`, `labels`, client-provided `resourceID`, and observed state fields (`state`, `stateDetails`, `usedBytes`, `createTime`).
  - Resolved `untriaged-bulk-generation` with `resolution: edited`.
- **Verification**:
  - Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for `spec.parentRef`.
  - Verified `tests/apichecks/...`, `apis/netapp/...`, `pkg/controller/direct/netapp/...`, `pkg/gcpurls/...`, `pkg/test/resourcefixture/...`, and `pkg/cli/preview/...` pass.

### [2026-12-10] NetAppBackup Types Finalization
- **Context**: Greenfield Step 1b types finalization and judgement queue triage for `NetAppBackup`.
- **Hierarchy & Parent**:
  - `NetAppBackup` is a child resource under `NetAppBackupVault` (`projects/{project}/locations/{location}/backupVaults/{backupVault}/backups/{backup}`).
  - Modeled parent as required immutable `spec.parentRef` (`*BackupVaultRef`), removing `ProjectRef` and `Location`.
  - Identity implements `IdentityV2` using `spec.parentRef` and `ResourceID`.
- **References & Fields**:
  - Converted `sourceVolume` to `sourceVolumeRef` (`*NetAppVolumeRef`).
  - Converted `sourceSnapshot` to `sourceSnapshotRef` (`*NetAppSnapshotRef`).
  - Added `spec.ontapSource` (`*OntapSource`) supporting `storagePoolRef` (`*NetAppStoragePoolRef`), `volumeUuid`, and `snapshotUuid` as an alternative to `sourceVolumeRef`.
  - Fixed typo `projects_id` to `project_id` in documentation.
  - Preserved `spec.labels` on `NetAppBackupSpec` per Greenfield direct conventions.
- **Mapper Implementation**:
  - Implemented custom `NetAppBackupSpec_FromProto` and `NetAppBackupSpec_ToProto` in `pkg/controller/direct/netapp/netappbackup_mapper.go` to handle `SourceSnapshotRef` pointer semantics (`*string`) cleanly via `direct.LazyPtr` without modifying shared generator tooling.
  - Implemented `OntapSource_FromProto` and `OntapSource_ToProto` in `netappbackup_mapper.go` mapping `StoragePoolRef` via `direct.LazyPtr`, `VolumeUuid`, and `SnapshotUuid`.
- **Verification**:
  - Re-recorded `alpha-missingfields.txt` for `NetAppBackup`.
  - Added unit test coverage for `OntapSource` and `SourceSnapshotRef` in `pkg/controller/direct/netapp/netappbackup_mapper_test.go`.
  - Verified all apichecks, gcpurls, resourcefixture, and netapp unit tests pass cleanly.

### [2026-12-10] NetAppSnapshot Greenfield Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for Greenfield resource `NetAppSnapshot` (`netapp.cnrm.cloud.google.com/v1alpha1`).
- **Controller & Fuzzer Generation**:
  - Autogenerated controller and fuzzer using `dev/tools/controllerbuilder` (`generate-controller` and `generate-fuzzer` with `--prepopulate-resource` and `--proto-source-path` pointing to pinned googleapis descriptor).
  - Updated `pkg/controller/resourceconfig/static_config.go` via `dev/tasks/generate_static_config.py`.
  - Updated `Export` in `SnapshotAdapter` to set `u.SetName(a.id.Snapshot)` for canonical KRM object naming.
  - Round-trip fuzzer tests (`FOCUS=NetAppSnapshot go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`) passed cleanly.
- **Fixtures & Live GCP Recording**:
  - Created `netappsnapshot-minimal` (minimal required `parentRef` in `create.yaml` and added `description` in `update.yaml`) and `netappsnapshot-maximal` (populating `parentRef`, `description`, and `labels`, modifying `description` and `labels` in `update.yaml`).
  - Included `NetAppStoragePool` and `NetAppVolume` dependencies in `us-central1`.
  - Recorded against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
  - Both fixtures passed all 7 automated checks (V1 through V7) in `_http_report.md` with complete and clean CREATE -> UPDATE -> RE-RECONCILE -> DELETE lifecycles.
  - Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` verifying complete coverage for `description`, `labels`, and `parentRef`.

### [2026-12-10] NetAppBackup Greenfield Direct Controller
- **Context**: Greenfield Step 2 implementation (direct controller, fuzzer, and E2E fixtures recorded against real GCP) for `NetAppBackup` (`netapp.cnrm.cloud.google.com/v1alpha1`).
- **Generation & Fuzzer**:
  - Generated deterministic controller and fuzzer via `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  - Configured `f.SpecField(".ontap_source")` in `netappbackup_fuzzer.generated.go` to handle the spec field `ontapSource` during round-trip fuzzing. Verified 200-seed round-trip tests pass.
  - Registered `NetAppBackup` in `pkg/controller/resourceconfig/static_config.go` using `dev/tasks/generate_static_config.py`.
- **GCP NetApp Volumes API Behaviors & Normalization**:
  - `source_volume` / `source_snapshot` Project Number vs Project ID: GCP returns `source_volume` and `source_snapshot` populated with the GCP project number (`projects/<number>/...`) instead of the project ID. In addition, `source_volume` and `source_snapshot` are create-only immutable fields in GCP NetApp Backup API; including `source_volume` in `updateMask` causes GCP to fail with `400: invalid update_mask path "source_volume"`.
  - Added a `normalize` callback to `common.CompareGreenfieldSpec` in `BackupAdapter.Update` that checks whether the location and volume name (or snapshot name) match between desired and actual. When they match, `normalize` aligns the desired proto field to the actual value, avoiding false diffs and invalid `updateMask` paths.
- **Fixtures & Real GCP Verification**:
  - Created `netappbackup-minimal` and `netappbackup-maximal` fixtures under `pkg/test/resourcefixture/testdata/basic/netapp/v1alpha1/netappbackup/` with dependencies (`NetAppBackupVault`, `NetAppStoragePool`, and `NetAppVolume` with `backupConfig.backupVaultRef`).
  - Recorded golden HTTP logs and KRM objects against real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`).
  - Both minimal and maximal fixtures passed all 7 automated checks (V1 through V7) in `_http_report.md` with complete and clean CREATE -> UPDATE (mutating description and labels) -> RE-RECONCILE -> DELETE lifecycles.

