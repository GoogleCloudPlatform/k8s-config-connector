*   Special shout-outs to @acpana, @anfernee, @anhdle-sso, @barney-s, @fkc1e100, @gazalarora, @gemmahou, @liaodaniel, @maqiuyujoyce, @pcbeingused33, and @sdowell for their contributions to this release.

## New Alpha Resources (Direct Reconciler):

*   `ApiHubDependency`
    *   Manage [API Hub dependencies](https://cloud.google.com/api-hub/docs) to track relationships between APIs.

*   `ApiHubDeployment`
    *   Manage [API Hub deployments](https://cloud.google.com/api-hub/docs) to represent deployed API services.

*   `CCInsightsConversation`
    *   Manage [Contact Center Insights conversations](https://cloud.google.com/contact-center/insights/docs) to store and analyze customer interaction data.

*   `CCInsightsView`
    *   Manage [Contact Center Insights views](https://cloud.google.com/contact-center/insights/docs) to create filtered views of conversations.

*   `ComputeCompositeHealthCheck`
    *   Manage [Compute Engine composite health checks](https://cloud.google.com/load-balancing/docs/health-checks) to aggregate multiple health check evaluations.

*   `ComputeHealthSource`
    *   Manage [Compute Engine health sources](https://cloud.google.com/load-balancing/docs/health-checks) to define sources for health check signals.

*   `ConnectorsConnection`
    *   Manage [Integration Connectors connections](https://cloud.google.com/integration-connectors/docs/overview) to configure connections to external enterprise systems.

*   `DataplexAspectType`
    *   Manage [Dataplex aspect types](https://cloud.google.com/dataplex/docs) to define metadata schemas for entry aspects.

*   `DataplexMetadataFeed`
    *   Manage [Dataplex metadata feeds](https://cloud.google.com/dataplex/docs) to stream metadata changes and events.

*   `DevConnectInsightsConfig`
    *   Manage [Developer Connect insights configurations](https://cloud.google.com/developer-connect/docs) to configure engineering metrics and insights.

*   `DialogflowGenerator`
    *   Manage [Dialogflow CX generators](https://cloud.google.com/dialogflow/cx/docs/concept/generators) to define LLM prompt templates and generate dynamic agent responses.

*   `DialogflowSipTrunk`
    *   Manage [Dialogflow CX SIP trunks](https://cloud.google.com/dialogflow/cx/docs) to integrate telephone systems with Dialogflow CX agents.

*   `DiscoveryEngineConversation`
    *   Manage [Discovery Engine conversations](https://cloud.google.com/generative-ai-app-builder/docs) to manage chat conversations and sessions.

*   `DiscoveryEngineWidgetConfig`
    *   Manage [Discovery Engine widget configurations](https://cloud.google.com/generative-ai-app-builder/docs) to configure search and chat UI widgets.

*   `GeminiDataAnalyticsConversation`
    *   Manage [Gemini Data Analytics conversations](https://cloud.google.com/gemini/docs) to interact with data and analytics agents.

*   `GKEHubFleet`
    *   Manage [GKE Hub fleets](https://cloud.google.com/kubernetes-engine/docs/fleets-overview) to centrally manage and govern Kubernetes clusters.

*   `HypercomputeClusterCluster`
    *   Manage [Hypercompute clusters](https://cloud.google.com/cluster-toolkit/docs/overview) to deploy and scale AI/ML compute infrastructure.

*   `LicenseManagerConfiguration`
    *   Manage [License Manager configurations](https://cloud.google.com/compute/docs/instances/windows/bring-your-own-license) to track and manage software license usage.

*   `NetworkConnectivityMulticloudDataTransferConfig`
    *   Manage [Network Connectivity multicloud data transfer configurations](https://cloud.google.com/network-connectivity/docs) to configure data transfers across cloud providers.

*   `NetworkManagementVpcFlowLogsConfig`
    *   Manage [Network Management VPC flow logs configurations](https://cloud.google.com/vpc/docs/flow-logs) to configure advanced VPC flow log collection and analysis.

*   `NetworkSecurityMirroringDeploymentGroup`
    *   Manage [Network Security packet mirroring deployment groups](https://cloud.google.com/vpc/docs/packet-mirroring) to orchestrate network packet mirroring deployments.

*   `NetworkSecurityUrlList`
    *   Manage [Network Security URL lists](https://cloud.google.com/secure-web-proxy/docs/overview) to define URL patterns for Secure Web Proxy policies.

*   `NetworkServicesAuthzExtension`
    *   Manage [Network Services authorization extensions](https://cloud.google.com/service-extensions/docs/plugins-overview) to integrate custom authorization logic with load balancing.

*   `StorageInsightsDatasetConfig`
    *   Manage [Cloud Storage Insights dataset configurations](https://cloud.google.com/storage/docs/insights/datasets) to configure automated inventory and activity reports.

*   `VectorSearchCollection`
    *   Manage [Vertex AI Vector Search collections](https://cloud.google.com/vertex-ai/docs/vector-search/overview) to organize vector embeddings and indexes.

*   `VMMigrationGroup`
    *   Manage [VM Migration groups](https://cloud.google.com/migrate/virtual-machines/docs) to organize and migrate groups of virtual machines.

## New Fields:

*   [`ComputeBackendService`](https://cloud.google.com/config-connector/docs/reference/resource-docs/compute/computebackendservice)
    *   Added support for `spec.strongSessionAffinityCookie` field.

*   [`ContainerCluster`](https://cloud.google.com/config-connector/docs/reference/resource-docs/container/containercluster)
    *   Added support for `spec.addonsConfig.rayOperatorConfig` field.

*   [`FirestoreDatabase`](https://cloud.google.com/config-connector/docs/reference/resource-docs/firestore/firestoredatabase)
    *   Added support for `spec.type` field.

*   [`FirestoreIndex`](https://cloud.google.com/config-connector/docs/reference/resource-docs/firestore/firestoreindex)
    *   Added support for `spec.apiScope` field.

*   [`MemorystoreInstance`](https://cloud.google.com/config-connector/docs/reference/resource-docs/memorystore/memorystoreinstance)
    *   Added support for `spec.zoneDistributionConfig.zones` and `status.observedState.zoneDistributionConfig.activeZones` fields.

## Reconciliation Improvements

We have added support for direct reconciliation to more resources, with opt-in
behaviour. The API is unchanged. To use the direct reconciler, add the
`alpha.cnrm.cloud.google.com/reconciler: direct` annotation to the corresponding
Config Connector object. The following resources now have direct reconciliation
support (and we list some of the issues that this fixes):

*   `AppEngineDomainMapping`
    *   Support direct reconciliation (opt-in).

The following resources now use the direct reconciler by default:

*   `IAMPartialPolicy`

## New Features:

*   [`AlloyDBCluster`](https://cloud.google.com/config-connector/docs/reference/resource-docs/alloydb/alloydbcluster)
    *   Added support for `POSTGRES_19` database version in `spec.databaseVersion` by updating `cloud.google.com/go/alloydb` to `v1.31.0`.

*   **High Availability (HA) Multi-Cluster Support (Alpha)**:
    *   Implemented `config-connector ha failover` to manually promote a standby cluster in a multi-cluster HA group, with safety checks verifying standby KRMSyncers sync from the leader.
    *   Enhanced `config-connector ha setup` to create `kcc-mcl` and `kcc-syncer` service accounts, reuse existing lease buckets for idempotency, configure `gkeCluster` and `leaderEndpointType`, and verify leader endpoints before modifying clusters.
    *   Raised the default memory request and limit of `syncer-controller-manager` deployed by `config-connector ha setup` from `64Mi`/`128Mi` to `256Mi`/`1Gi` to prevent `OOMKilled` restarts.
    *   Enhanced `config-connector ha status` to report down Config Connector managers (including per-namespace managers in namespaced mode), tolerate lease errors while inspecting cluster syncers, and report unhealthy or restarting HA workloads.
    *   Configured the operator to immediately apply `spec.experiments.multiClusterLease` changes across all namespace managers.

## Bug Fixes:

*   `ComputeBackendBucketSignedURLKey`
    *   Enabled `SkipImport` to fix reconciliation failure upon controller restart.

*   [`ContainerNodePool`](https://cloud.google.com/config-connector/docs/reference/resource-docs/container/containernodepool)
    *   Fixed an infinite update loop caused by GKE-managed `goog-gke*` labels (such as `goog-gke-node-pool-provisioning-model`) in `spec.nodeConfig.resourceLabels`.

*   [`RedisCluster`](https://cloud.google.com/config-connector/docs/reference/resource-docs/redis/rediscluster)
    *   Stopped reconciliation from clearing cluster endpoints when `spec.clusterEndpoints` is unset, which previously removed user-created Private Service Connect connections and left the resource in `Ready=False`.

*   [`SQLInstance`](https://cloud.google.com/config-connector/docs/reference/resource-docs/sql/sqlinstance)
    *   Fixed Cloud SQL instance database version upgrades being skipped due to changecookie collisions on newer database versions.

*   Fixed an issue where `DiscoveryEngine` direct controllers failed with HTTP 400 `INVALID_ARGUMENT` when `spec.location` was set to a non-global multi-region by routing requests to the appropriate regional API endpoint.

*   Fixed multi-cluster leader election standby clusters not receiving the leader's `spec.resourceID`, preventing duplicate resources from being created upon failover for DCL-based kinds with service-generated IDs (such as `MonitoringGroup`).

*   Fixed standby `KRMSyncer` crash loops in multi-cluster HA setups by only generating syncer rules for served kinds with service-generated IDs.

*   Sanitized `metadata.labels` in direct controllers using Google Cloud label normalization to strip Kubernetes-specific label keys and prevent API rejection.

*   Optimized direct controllers to avoid issuing Kubernetes status updates when the computed status is unchanged, eliminating redundant API writes during steady-state reconciliation.
