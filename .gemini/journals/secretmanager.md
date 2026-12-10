# Secret Manager Journal

### 2026-12-10 SecretManagerBackup Prepopulation
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, identity, and judgement queue for `SecretManagerBackup` (Issue #17552).
- **Details**:
  - `SecretManagerBackup` is backed by `google.cloud.secretmanager.v1.Backup` from `google/cloud/secretmanager/v1/operations_service.proto`.
  - Added the proto files under `mockgcp/apis/google/cloud/secretmanager/v1/` and wired proto overwrite in `dev/tools/controllerbuilder/generate-proto.sh` and `kccProtoOverrides` in `dev/tools/controllerbuilder/pkg/sourcelinks/sourcelinks.go`.
  - Configured `apis/secretmanager/generate.sh` with `--allow-non-declarative` for `SecretManagerBackup` because `controllerbuilder` flags `backups` as a point-in-time backup collection.
  - Bumped `cloud.google.com/go/secretmanager` to `v1.25.0` in `go.mod` and `mockgcp/go.mod` to support the `Backup` protobuf struct.
  - Configured `generate-mapper` with `--multiversion` and `--prepopulate-resource`, adding compatibility and forwarding mappers in `pkg/controller/direct/secretmanager/mapper.go` to maintain full backward compatibility for existing `v1beta1` secretmanager resources.
  - Added `SecretManagerBackup` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Initialized `apis/secretmanager/judgement_queue.yaml` in `status: open` for subsequent Step 1b triage.
  - Recorded golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `spec_dislike_etag.txt`.

### 2026-12-10 SecretManagerBackup Judgement Queue Triage
- **Context**: Greenfield Step 1b triage of `judgement_queue.yaml` and finalization of direct KRM types and identity for `SecretManagerBackup` (Issue #17620).
- **Details**:
  - `SecretManagerBackup` is a regional project-parented resource (`projects/{project}/locations/{location}/backups/{backup}`).
  - Inlined `*parent.ProjectAndLocationRef` in `SecretManagerBackupSpec` to represent `projectRef` and `location`.
  - Resolved `authoritative-proto-reference` by replacing `SourceSecret *string` with required and immutable `SourceSecretRef *v1beta1.SecretManagerSecretRef`.
  - Resolved `etag-in-spec` by removing `etag` from Spec and adding it to `SecretManagerBackupObservedState`.
  - Preserved `Labels map[string]string` in Spec as required for greenfield direct resources.
  - Resolved `verify-resource-docs-link` by pointing `+kcc:source:resource-docs` to `https://cloud.google.com/secret-manager/docs/create-secret-backup` and removing the guess comment.
  - Resolved `identity-not-in-cai` after verifying template format against proto `option (google.api.resource)`.
  - Regenerated CRD, deepcopy, and mapper; updated `tests/apichecks` golden exceptions accordingly.
