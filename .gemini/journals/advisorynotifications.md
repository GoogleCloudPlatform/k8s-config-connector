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
