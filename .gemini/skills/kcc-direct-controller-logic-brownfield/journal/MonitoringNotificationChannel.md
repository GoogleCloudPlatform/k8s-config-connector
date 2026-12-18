# MonitoringNotificationChannel Migration Journal

## Overview
Migrated `MonitoringNotificationChannel` from the legacy Terraform-based reconciler to the `direct` reconciler architecture.

## Key Observations and Decisions
1. **Service-Generated ID Architecture**:
   - `MonitoringNotificationChannel` has a server-generated ID (canonical name format: `projects/{project}/notificationChannels/{channel_id}`).
   - Implemented standard `kcc-direct-service-generated-id` rules:
     - `getIdentityFromMonitoringNotificationChannelSpec` reads directly from `obj.Spec.ResourceID` and does not fall back to `metadata.name`.
     - `GetIdentity` adopts `status.name` when `spec.resourceID` is empty.
     - `Find()` guards against empty `a.id.NotificationChannel` and returns `(false, nil)` prior to creation.
     - `Create()` leaves `desired.Name` empty, sends `CreateNotificationChannel`, extracts `channelID` from the response, and backfills `spec.resourceID` via `createOp.SetSpecResourceID`.

2. **Metadata and Label Mapping**:
   - `metadata.name` maps to `displayName` in GCP (matching legacy `metadataMapping.name: display_name`).
   - `metadata.labels` maps to `userLabels` in GCP (matching legacy `metadataMapping.labels: user_labels`).
   - `spec.labels` maps to `labels` in GCP.
   - `spec.sensitiveLabels` contains secret references (`authToken`, `password`, `serviceKey`). The secrets are resolved and merged into `desired.Labels`.

3. **Mutable-But-Unreadable Sensitive Labels & Zero-Write Steady State**:
   - GCP masks sensitive labels (`password`, `auth_token`, `service_key`) as `"*********"` on read.
   - Used `directbase.Operation` MBUR hashing (`SetMBUR`, `CompareMBUR`) to compute a deterministic SHA256 hash of resolved secret values.
   - In `Update()`, when MBUR hash matches, `normalize` strips masked sensitive labels from `actual.Labels` before comparison to ensure zero-write steady-state.
   - When MBUR hash differs (e.g. secret content was updated), `"labels"` is added to `updateMask` and the new secret value is propagated to GCP.

4. **Transport & Client Choice**:
   - GAPIC `cloud.google.com/go/monitoring/apiv3/v2` does not provide a REST constructor (`NewNotificationChannelRESTClient` is unavailable).
   - Per `kcc-direct-controller-implementer` fallback rules, used GAPIC gRPC client `NewNotificationChannelClient` with `m.config.GRPCClientOptions()`.
   - Verified that both live GCP (`hack/record-gcp` on `cnrm-barni-4`) and MockGCP (`hack/compare-mock`) run and pass cleanly.
