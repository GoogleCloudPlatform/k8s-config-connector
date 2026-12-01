# Resource Name Patterns in Greenfield Triage

Resource names and URL collection segments often hide whether a GCP resource is durable configuration or non-declarative state. Always inspect the proto message fields and service RPCs under `.build/third_party/googleapis` rather than deciding by name alone. (Examples below use only direct/greenfield and `net-new` GCP resources — not legacy brownfield/TF/DCL kinds.)

## 1. `*Job`
- **Declarative config + trigger (`C R U D L` + `Run*`/`Start*`) → Candidate / `unsure`:** Reusable job configuration or schedule with `Update`, plus a separate trigger RPC (`RunJob`, `MigrationCenterImportJob`, `AIPlatformModelDeploymentMonitoringJob`, `TranscoderJobTemplate`, `VMMigrationDiskMigrationJob`, `CloudDMSMigrationJob`).
- **One-shot execution (`C R D L`, no `Update`, often `Cancel*`) → Gray area / usually `blocked` for greenfield:** Creating the resource immediately launches a single run (`DLPDLPJob`, `StorageBatchOperationsJob`, `VMMigrationCloneJob`, `EnterpriseKnowledgeGraphEntityReconciliationJob`; historical direct exceptions exist such as `BatchJob`, `CloudBuildBuild`, `AIPlatformCustomJob`, `AIPlatformPipelineJob`, `DataplexMetadataJob`, `KMSImportJob`).
- **Read-only child run (`R D L`, no `Create`/`Update`) → `blocked` (read-only):** `CloudDeployJobRun`, `DataplexDataScanJob`, `DataplexJob`, `OSConfigPatchJob`.

## 2. `*Execution`
- **Read-only run history (`R (D) L`) → `blocked` (read-only):** `RunExecution`, `WorkloadManagerExecution`, `BackupDRRestoreTemplateExecution`.
- **User-triggered run (`C R (U) D L`) → `blocked` (ephemeral runtime) or `unsure`:** Point-in-time execution instances like `WorkflowsExecution` / `AIPlatformExecution` (direct precedents exist, though runtime churn for new greenfield).

## 3. `*Snapshot` / `*Backup`
- **User-created infra DR (`C R (U) D L` with user ID) → `unsure` / often `ready`:** Direct precedents include `ComputeInstantSnapshot`, `PubSubSnapshot`, `SQLAdminBackup`, `BigtableBackup`, `GKEBackupBackup`, `MetastoreBackup`; net-new examples include `SpannerBackup`, `NetAppBackup`, `NetAppSnapshot`, `SecretManagerBackup`, `BareMetalSolutionVolumeSnapshot`.
- **System-generated / read-only DR (`R (U) D L`, no `Create`) → `blocked`:** `BigtableSnapshot`, `FirestoreBackup`, `MemorystoreBackup`, `RedisBackup`, `GKEBackupVolumeBackup`, `BackupDRBackup` (`R U D L`, created by backup plans rather than user `Create`).

## 4. `*Report`
- **System-generated / read-only reports (`R L` or no CRUD) → `blocked`:** `AuditmanagerAuditReport`, `OSConfigOSPolicyAssignmentReport`, `OSConfigVulnerabilityReport`, `CloudSecurityComplianceFrameworkComplianceReport`.
- **User-requested report (`C R D L`) → `blocked` or `unsure` depending on payload:** Diagnostic/utilization dumps (`VMMigrationUtilizationReport`) vs a managed report resource under a `ReportConfig` (`MigrationCenterReport`, `implemented (direct)`).

## 5. `*Request`
- **Provisioning queue handle (`C R D L`) → `unsure` / declarative infra candidate:** e.g. `ComputeInstanceGroupManagerResizeRequest` (`in progress`, queues MIG VM capacity provisioning with `ACCEPTED`/`SUCCEEDED`/`CANCELLED` lifecycle).
- **Human workflow / approval queue (`R L`, `C R U L`, or no CRUD) → `blocked`:** `AccessApprovalApprovalRequest` (read-only), `CloudcontrolspartnerAccessApprovalRequest` (`no-crud`), `SecureSourceManagerPullRequest` (ephemeral human PR activity).

## 6. `*Version` / `*Revision`
- **Durable config / key / app version (`C R (U) D L`) → Candidate / `unsure`:** `KMSCryptoKeyVersion`, `AppEngineFlexibleAppVersion`, `ParameterManagerParameterVersion`, `APIHubVersion`, `DesignCenterCatalogTemplateRevision`, `CCInsightsQAScorecardRevision`.
- **Artifact / ML / schema snapshot (`C R (U) D L`) → `blocked` (data-plane / artifact) or `unsure`:** `AgentRegistrySkillRevision` (raw ZIP upload), `ArtifactRegistryVersion`, `AIPlatformDatasetVersion`, `CESAppVersion`, `DialogflowCXPlaybookVersion`, `ManagedKafkaSchemaVersion`.
- **System-published immutable snapshot (`R (D) L`, no `Create`) → `blocked` (read-only):** `RunRevision`, `ConfigRevision`, `BackupDRBackupPlanRevision`, `MemorystoreACLPolicyRevision`.

## 7. `*Operation`
- **Async LRO / background task execution (`blocked`):** Ephemeral operation tracking a background task rather than durable desired state (e.g. `SaaSServiceMgmtUnitOperation`).
- **Normal `C R U D L` GCP configuration resource (`ready` / `unsure`):** e.g. `APIHubAPIOperation` (`Create`/`Get`/`Update`/`Delete`/`List`), which models a persistent API endpoint configuration (`details`, `attributes`) under an `APIHubVersion`, not an async LRO — it only happens to use `/operations/{operation}` in its resource path.

## 8. `*Import` / `*Order` / `*Registration`
- Check whether the resource models ongoing durable configuration (`DomainsRegistration`) versus a one-time onboarding/procurement action (`APIHubHostProjectRegistration`, `CloudCommerceConsumerProcurementOrder`) or a point-in-time import execution (`VMMigrationImageImport`, `MetastoreMetadataImport`).
