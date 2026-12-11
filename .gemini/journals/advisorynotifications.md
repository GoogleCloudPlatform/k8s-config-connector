# Advisory Notifications Journal

## Resource
- Kind: `AdvisoryNotificationsSetting`
- Proto Message: `google.cloud.advisorynotifications.v1.Settings`
- Service: `advisorynotifications`
- API Version: `advisorynotifications.cnrm.cloud.google.com/v1alpha1`

## Notes & Findings
- **Initial Greenfield Prepopulation (Step 1a)**:
  - Added `apis/advisorynotifications/generate.sh` with `generate-types`, `generate-identity`, and `generate-mapper` commands using `--prepopulate-resource`.
  - Used Kind `AdvisoryNotificationsSetting:Settings` adhering to KCC singularization conventions, avoiding any exception in `kind_name_violations.txt`.
  - Identity pattern: `organizations/{organization}/locations/{location}/settings` (Settings also supports `projects/{project}/locations/{location}/settings`).
  - Added `cloud.google.com/go/advisorynotifications` at `v1.12.1` to `go.mod`.
  - Registered `advisorynotifications` in `dev/tools/controllerbuilder/serviceprefixes/service-prefixes.yaml` and removed from `service-prefix-pending.yaml`.
  - Added `AdvisoryNotificationsSetting` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Updated RBAC cluster roles, operator channel manifests golden tests, and apichecks exception lists (`alpha-missingfields.txt` and `spec_dislike_etag.txt`).
  - Recorded open review items in `apis/advisorynotifications/judgement_queue.yaml` for Step 1b triage.
- **Judgement Queue Triage & Finalization (Step 1b)**:
  - Triaged all entries in `apis/advisorynotifications/judgement_queue.yaml`:
    - `untriaged-bulk-generation`: marked `edited`.
    - `empty-observedstate`: marked `edited`; enabled `ObservedState` and moved `etag` from `Spec` to `ObservedState`.
    - `identity-multi-pattern`: marked `edited`; modeled both `ProjectRef` and `OrganizationRef` on Spec with CEL validation to support multi-parent identity (`projects/{project}/locations/{location}/settings` and `organizations/{organization}/locations/{location}/settings`).
    - `verify-resource-docs-link`: marked `edited`; updated resource docs URL to `https://cloud.google.com/advisory-notifications/docs/reference/rest/v1/organizations.locations/getSettings`.
    - `etag-in-spec`: marked `edited`; moved `Etag *string` from `Spec` to `ObservedState`.
    - `location-or-parent-ref`: marked `accepted`; preserved `ProjectRef`/`OrganizationRef` and `Location` in `Spec` as top-level parent hierarchy fields.
    - `message-map-derived`: marked `accepted`; verified `map[string]NotificationSettings` type and mappers.
  - Removed `ResourceID` from `AdvisoryNotificationsSettingSpec` as this is a singleton resource without a user-defined resource ID segment.
  - Added unit tests in `advisorynotificationssetting_identity_test.go` covering spec extraction for both project and organization parents, annotation fallback, multi-parent exclusivity error, and status externalRef drift detection.
  - Re-recorded apichecks exceptions (`spec_dislike_etag.txt` and `alpha-missingfields.txt`).
- **Direct Controller, Fuzzer, and E2E Fixtures (Step 2)**:
  - Generated direct controller and roundtrip fuzzer with `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`.
  - Registered controller in `pkg/controller/direct/register/register.go` and `static_config.go`.
  - **Singleton Lifecycle**: `Settings` has no GCP Create or Delete RPC. The controller uses `GetSettings` to find and `UpdateSettings` to update. Delete cleanly removes the finalizer without deleting GCP resources. Added `AdvisoryNotificationsSetting` to `IsNonDeletable` in `pkg/test/httplogreport/fixture/loader.go`.
  - **Project Number Requirement**: The Advisory Notifications API strictly requires the numeric project number in `projects/{projectNumber}/locations/global/settings`; passing an alphanumeric project ID causes 500/400 errors from the API. The controller maps project IDs to numbers using `m.config.ProjectMapper.LookupProjectNumber`. Updated `GetIdentity` to preserve status identity with numeric project number when spec identity uses project ID.
  - **Etag Concurrency**: Populated `resource.Etag` from `a.actual.GetEtag()` during `Update` and `Create` since etag is in `status.observedState`.
  - **Notification Types Constraints**: `NOTIFICATION_TYPE_SECURITY_PRIVACY_ADVISORY` and `NOTIFICATION_TYPE_SECURITY_MSA` are mandatory security advisories that cannot be disabled on GCP (API returns 400). `NOTIFICATION_TYPE_THREAT_HORIZONS` and `NOTIFICATION_TYPE_SENSITIVE_ACTIONS` are mutable (`enabled: true` or `enabled: false`).
  - **Map Adoption**: The API manages notification types together; controller merges unmentioned notification types from `a.actual.NotificationSettings` into desired state to avoid false re-reconciliation diff loops and preserve existing server settings.
  - Created minimal and maximal E2E fixtures and recorded golden HTTP traffic and object states against real GCP.
- **MockGCP and Alignment (Step 3)**:
  - Added grpc-gateway generation for `google/cloud/advisorynotifications/v1/*.proto` to `mockgcp/Makefile`.
  - Implemented `mockgcp/mockadvisorynotifications`:
    - Registered mock service for host `advisorynotifications.googleapis.com` with reverse-proxy HTTP mux.
    - Supported singleton resource lifecycle in `GetSettings` and `UpdateSettings`: auto-initializes default settings with default notification types (`NOTIFICATION_TYPE_SECURITY_MSA` and `NOTIFICATION_TYPE_SECURITY_PRIVACY_ADVISORY` enabled by default) on initial retrieval.
    - Handled project number/ID resolution and organization scoping for settings resource paths.
    - Scoped HTTP normalization in `normalize.go` for `.etag` on `advisorynotifications.googleapis.com`.
  - Added `AdvisoryNotificationsSetting` to supported mock resources in `config/tests/samples/create/harness.go`.
  - Registered `mockadvisorynotifications` in `mockgcp/register.go`.
  - Generated and aligned `_http_mock.log` for both minimal and maximal fixtures with 0 diff against real GCP traffic.
  - Verified with `./dev/ci/presubmits/tests-e2e-fixtures-suite advisorynotifications` and `TestGoldenLogAlignment/advisorynotifications`.

