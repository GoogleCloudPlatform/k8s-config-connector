# Service Management Journal

## Resource
- Kind: `ServiceManagementManagedService`
- Proto Message: `google.api.servicemanagement.v1.ManagedService`
- Service: `servicemanagement`
- API Version: `servicemanagement.cnrm.cloud.google.com/v1alpha1`

## Notes & Findings
- **Initial Greenfield Prepopulation (Step 1a)**:
  - Added `apis/servicemanagement/generate.sh` configuring `generate-types`, `generate-identity`, and `generate-mapper` with `--prepopulate-resource`.
  - Registered `servicemanagement` service prefix (`ServiceManagement`) in `dev/tools/controllerbuilder/serviceprefixes/service-prefixes.yaml` with `google.api.servicemanagement.v1` and removed from `service-prefix-pending.yaml`.
  - Added `cloud.google.com/go/servicemanagement v1.8.0` to `go.mod`.
  - Identity URL template: `services/{service}` with host `servicemanagement.googleapis.com` (matching CAIS `//servicemanagement.googleapis.com/services/{{SERVICE_ID}}`).
  - Added `ServiceManagementManagedService` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Added RBAC cluster role rules for `servicemanagement.cnrm.cloud.google.com` to `cnrm_admin.yaml` and `cnrm_viewer.yaml`.
  - Synchronized operator golden manifests `0-cnrm-system.yaml` and `operator/pkg/controllers/configconnector/testdata/golden/simple/_expected.yaml`.
  - Recorded open review items in `apis/servicemanagement/judgement_queue.yaml` for Step 1b triage.
  - Recorded missing test fields in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
