# Migration Journal: MonitoringNotificationChannel

## Observations

### Test Fixtures
- Resource: `MonitoringNotificationChannel` (`monitoring.cnrm.cloud.google.com/v1beta1`)
- Tested Fixtures:
  - `pkg/test/resourcefixture/testdata/basic/monitoring/v1beta1/monitoringnotificationchannel/monitoringnotificationchannel`

### Real GCP Execution & Recording
- **GCP Project Used:** `cnrm-barni-4`
- **Execution Command:**
  ```bash
  ./hack/record-gcp TestMigrationToDirect/fixtures/monitoringnotificationchannel$
  ```
- **Execution Result:**
  - Initial baseline run against live GCP revealed a diff during Phase 3 direct takeover due to missing `cnrm.cloud.google.com/mutable-but-unreadable-fields-hash` on legacy-created objects.
  - After updating the direct controller to fall back to inspecting the legacy `cnrm.cloud.google.com/mutable-but-unreadable-fields` annotation when the MBUR hash annotation is unset, re-recording against live GCP succeeded with clean 0-write takeover in Phase 3 and clean 0-write re-reconciliation in Phase 4.

### Takeover & Re-reconciliation Verification
- **Phase 1 (Legacy Create):** Successfully provisioned `MonitoringNotificationChannel` using the legacy Terraform controller (`_http_migration_phase1_legacy_create.log`).
- **Phase 2 (Legacy Re-reconcile):** Re-reconciled under the legacy controller with a no-op annotation; only read requests (`GET /v3/projects/${projectId}/notificationChannels/${notificationChannelID}`) were made (`_http_migration_phase2_legacy_re-reconciliation.log`).
- **Phase 3 (Direct Takeover):** The Direct controller adopted the resource cleanly with a single read-only `GetNotificationChannel` gRPC request and a **0-write no-op reconciliation** (`_http_migration_phase3_direct_takeover.log`). Zero takeover diffs (`"isNewObject": false`) were detected.
- **Phase 4 (Direct Re-reconcile):** Re-reconciled with a no-op annotation under the Direct controller with a single read-only `GetNotificationChannel` gRPC request and a **0-write no-op reconciliation** (`_http_migration_phase4_direct_re-reconciliation.log`). Zero diffs were detected.
- The recorded `_migration_diffs.json` file confirms that there are zero `"isNewObject": false` diff blocks for `MonitoringNotificationChannel`. Full state compatibility is maintained between the legacy Terraform controller and the direct controller.

### Ratcheting Exclusions
- `MonitoringNotificationChannel` is confirmed not present in the ratcheting exclusions list in `tests/e2e/ratcheting.go`.
- Hermetic MockGCP test execution was verified via `./hack/compare-mock 'fixtures/monitoringnotificationchannel$'` and passed cleanly.
- `TestAllInSeries` fixtures were also verified against live GCP (`./hack/record-gcp 'fixtures/monitoringnotificationchannel$'`) and passed cleanly.
