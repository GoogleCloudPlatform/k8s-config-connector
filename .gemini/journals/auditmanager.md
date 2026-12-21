# Service Journal: auditmanager

## Service Information
- **Service Name**: `auditmanager`
- **Proto Package**: `google.cloud.auditmanager.v1`
- **Go Client Library**: `cloud.google.com/go/auditmanager` (v1.9.0)
- **KRM API Version**: `auditmanager.cnrm.cloud.google.com/v1alpha1`

## Kinds
- `AuditManagerAuditSchedule` (backing proto `google.cloud.auditmanager.v1.AuditSchedule`)

## Resource Patterns and Identity
`AuditSchedule` resource patterns declared in protobuf:
- `projects/{project}/locations/{location}/auditSchedules/{audit_schedule}`
- `folders/{folder}/locations/{location}/auditSchedules/{audit_schedule}`
- `organizations/{organization}/locations/{location}/auditSchedules/{audit_schedule}`

Mechanical prepopulation default pattern selected:
`projects/{project}/locations/{location}/auditSchedules/{audit_schedule}`

## Notes
- Recursive type loop `ParamValue -> Parameter -> ParamValue` exists in `parameters.proto`. Handled in KRM types and golden exception in `tests/apichecks/testdata/exceptions/recursivetypes.txt`.
- Step 1b: Triaged all findings in `apis/auditmanager/judgement_queue.yaml`. Modeled multi-parent hierarchy (`ProjectRef`, `FolderRef`, `OrganizationRef` alongside `Location` with CEL validation) in `AuditManagerAuditScheduleSpec`. Resolved unverified resource-docs link as no public REST reference page exists. Verified `gcsURI`, `parameterOverrides`, and `state`.
- Step 2: Implemented direct controller, round-trip fuzzer, and recorded E2E fixtures against real GCP.
  - The GCP Audit Manager API does not support a `DeleteAuditSchedule` RPC. Schedules are either marked deleted via state update (`state: SCHEDULE_STATE_DELETED`) or left undeleted (abandon). Added `AuditManagerAuditSchedule` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
  - GCP Audit Manager API only supports updating `state` (e.g. `SCHEDULE_STATE_ACTIVE` -> `SCHEDULE_STATE_PAUSED`). Fields such as `displayName` are ignored by the server on creation and cannot be updated. Added normalization in the controller adapter to avoid false drift.
  - Audit Schedule requires the destination GCS bucket to be enrolled with Audit Manager (`EnrollResource` / `gcloud audit-manager enrollments add`). The E2E test uses an enrolled bucket `vertexai-schedule-bucket-fawfufzfyuzbrry`.
