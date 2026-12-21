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
