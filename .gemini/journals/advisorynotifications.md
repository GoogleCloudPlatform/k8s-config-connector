# AdvisoryNotifications Journal

## Resource
- Kind: `AdvisoryNotificationsSettings`
- Proto Message: `google.cloud.advisorynotifications.v1.Settings`
- Service: `advisorynotifications`
- API Version: `advisorynotifications.cnrm.cloud.google.com/v1alpha1`

## Notes & Findings
- **Initial Greenfield Prepopulation (Step 1a)**:
  - Added `apis/advisorynotifications/generate.sh` with `generate-types`, `generate-identity`, and `generate-mapper` commands using `--prepopulate-resource`.
  - Identity pattern: `organizations/{organization}/locations/{location}/settings` (Settings also supports `projects/{project}/locations/{location}/settings`).
  - Added `cloud.google.com/go/advisorynotifications` at `v1.12.1` to `go.mod`.
  - Registered `advisorynotifications` in `dev/tools/controllerbuilder/serviceprefixes/service-prefixes.yaml` and removed from `service-prefix-pending.yaml`.
  - Added `AdvisoryNotificationsSettings` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Updated RBAC cluster roles, operator channel manifests golden tests, and apichecks exception lists (`alpha-missingfields.txt` and `spec_dislike_etag.txt`).
  - Recorded open review items in `apis/advisorynotifications/judgement_queue.yaml` for Step 1b triage.
