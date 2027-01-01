# BigQueryDataset Cross-Region Replication Scenario Tests

This directory contains real GCP scenario tests verifying BigQueryDataset cross-region replication lifecycle, out-of-band replica role changes, location and regional CMEK drift detection, Advanced DR opt-in behavior, and safe cleanup.

## Scenarios

### 1. Direct Controller — Replica Role Changes (`replica_role_changes_direct`)
Verifies the Direct controller (`alpha.cnrm.cloud.google.com/reconciler: direct`) behavior:
- **Baseline creation:** Dataset created with US primary and EU secondary replicas with regional CMEK configuration.
- **Out-of-band promotion (default):** When EU is promoted outside KCC via BigQuery SQL DDL (`ALTER SCHEMA SET OPTIONS(primary_replica = 'eu-replica')`) without Advanced DR enabled, KCC surfaces drift with `Ready: False` (`UpdateFailed`) while preserving live state and regional CMEK on GCP.
- **Advanced DR opt-in:** Adding `cnrm.cloud.google.com/bigquerydataset-advanced-dr: "enabled"` causes KCC to recover to `Ready: True`, recognize `status.primaryLocation: EU`, update `status.observedState.replicas`, and preserve regional encryption without unnecessary mutations.
- **Unrelated mutations:** Updating `spec.description` successfully reconciles on GCP while EU remains primary.
- **Disabling Advanced DR:** Removing the annotation resumes drift detection and reports `Ready: False`.
- **Out-of-band failback:** Promoting US back to primary outside KCC automatically recovers KCC to `Ready: True` with updated observed replica roles.
- **Failover with annotation pre-enabled:** Out-of-band promotion with Advanced DR already enabled converges smoothly to `Ready: True`.
- **Safe deletion:** Deletion while EU is active primary drops secondary replicas using the live primary before deleting the dataset.

### 2. Default Terraform Controller — Replica Role Changes (`replica_role_changes_terraform`)
Verifies the default Terraform controller behavior:
- **Baseline creation:** Dataset created with US primary and EU secondary replicas with regional CMEK configuration.
- **Out-of-band promotion:** When EU is promoted outside KCC via BigQuery SQL DDL, Terraform controller detects location drift (`location` is ForceNew/immutable in Terraform schema). KCC blocks recreation and sets `Ready: False` (`UpdateFailed`), protecting the live resource.
- **Mutation blocking:** Unrelated spec updates (e.g. description) are prevented while location is drifted because immutable field diff requires recreation, which KCC safeguards against.
- **Out-of-band failback:** Promoting US back to primary resolves location drift and recovers KCC to `Ready: True`, reconciling pending changes.
- **Safe deletion:** Deletion while EU is active primary drops secondary replicas using the live primary before deleting the dataset.
