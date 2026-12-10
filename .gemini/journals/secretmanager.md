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
