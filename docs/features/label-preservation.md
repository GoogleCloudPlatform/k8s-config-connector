# Preserving External GCP Labels

By default, Config Connector treats the labels declared on a Kubernetes resource as **authoritative** for the underlying Google Cloud resource: any labels added out-of-band in Google Cloud (for example, by FinOps/billing automation, security tooling, `gcloud`, or Google Cloud services) are removed on the next reconciliation.

Config Connector provides opt-in per-resource annotations to preserve externally managed Google Cloud labels during resource updates while keeping existing default behavior 100% backward compatible.

> [!NOTE]
> **Opt-In & Backward Compatible**: When none of the label preservation annotations are set (or all are empty `""`), Config Connector preserves its existing authoritative behavior with zero change to existing resources.

## Supported Annotations

| Annotation | Allowed Values | Default | Behavior |
| :--- | :--- | :--- | :--- |
| **`cnrm.cloud.google.com/label-mode`** | `"authoritative"`, `"merge"`, or `""`/unset | `"authoritative"` | Controls how declared labels are applied against live Google Cloud labels. `"merge"` preserves all existing non-system Google Cloud labels not declared on the Kubernetes resource. |
| **`cnrm.cloud.google.com/owned-labels`** | Comma-separated `path.Match` glob patterns (e.g., `"app-*,env"`) | Unset (`""`) | Config Connector authoritatively manages (adds, updates, and **deletes**) only label keys matching these patterns, preserving all non-matching live Google Cloud labels untouched. Declaring a non-matching label on the Kubernetes resource fails reconciliation with a validation error. |
| **`cnrm.cloud.google.com/ignored-labels`** | Comma-separated `path.Match` glob patterns (e.g., `"finops-*,goog-*"`) | Unset (`""`) | Config Connector preserves live Google Cloud label keys matching these patterns untouched, while authoritatively managing (adding, updating, and **deleting**) all other label keys. Declaring a label matching an ignored pattern on the Kubernetes resource fails reconciliation with a validation error. |

### Pattern Syntax (`path.Match`)

Both `cnrm.cloud.google.com/owned-labels` and `cnrm.cloud.google.com/ignored-labels` accept a comma-separated list of Go [`path.Match`](https://pkg.go.dev/path#Match) patterns:

* Surrounding whitespace around each comma-separated pattern is trimmed (for example, `"finops-*, billing-*"`).
* Wildcards supported: `*` (matches any sequence of characters), `?` (matches any single character), and character classes like `[a-z]`. Exact label keys (such as `env` or `cost-center`) are also valid patterns.
* Empty entries (such as `"   "`, `"foo*,"`, `",foo*"`, or `"foo*,,bar*"`), patterns containing `'/'`, and syntactically invalid glob patterns (such as `"[unclosed"` or trailing `'\'`) are rejected with a validation error.

### Mutual Exclusivity and Validation Errors

To avoid ambiguous label ownership, the annotations enforce the following combinations:

| `label-mode` | `owned-labels` | `ignored-labels` | Result |
| :--- | :--- | :--- | :--- |
| Unset / `""` / `"authoritative"` | Unset / `""` | Unset / `""` | **Valid — Default Authoritative** |
| `"merge"` | Unset / `""` | Unset / `""` | **Valid — Merge Mode** |
| Unset / `""` / `"authoritative"` | Non-empty | Unset / `""` | **Valid — Owned-Patterns Mode** |
| Unset / `""` / `"authoritative"` | Unset / `""` | Non-empty | **Valid — Ignored-Patterns Mode** |
| `"merge"` | Non-empty | Any | **Error** (`merge` cannot be combined with `owned-labels`) |
| `"merge"` | Any | Non-empty | **Error** (`merge` cannot be combined with `ignored-labels`) |
| Any | Non-empty | Non-empty | **Error** (`owned-labels` and `ignored-labels` are mutually exclusive) |

Validation is **fail-closed**: if an annotation value is invalid, mutually exclusive, or a declared label violates `owned-labels` / `ignored-labels`, reconciliation fails before mutating Google Cloud resources (create, clone, or update) and records `Ready: False` (`Reason: UpdateFailed`) in `.status.conditions`. External Google Cloud labels are never wiped as a result of a misconfiguration.

## Explicit Label Removal Semantics

How removing a label from your Kubernetes manifest behaves depends on the configured policy:

| Policy Mode | Adding or Updating a Declared Label | Removing a Label from KRM YAML | External Labels Added Out-of-Band in GCP |
| :--- | :--- | :--- | :--- |
| **Default (`"authoritative"`)** | Added / updated in GCP | **Deleted** from GCP | **Deleted** from GCP |
| **`label-mode: "merge"`** | Added / updated in GCP (KRM value wins on key collision; empty value `""` sets empty string value in GCP) | **Remains untouched in GCP** (under pure `merge`, Config Connector cannot distinguish a removed KRM label from an externally added label) | **Preserved** untouched (zero-diff no-op) |
| **`owned-labels: "<patterns>"`** | Added / updated in GCP if key matches; **error** if key does not match | **Deleted** from GCP (for matching keys) | Non-matching keys **preserved** untouched; matching keys absent from KRM are deleted |
| **`ignored-labels: "<patterns>"`** | Added / updated in GCP if key does not match; **error** if key matches | **Deleted** from GCP (for non-matching keys) | Matching keys **preserved** untouched; non-matching keys absent from KRM are deleted |

> [!TIP]
> If you want Config Connector to continue deleting labels when you remove them from your Kubernetes manifests while still preserving external labels, use **`cnrm.cloud.google.com/owned-labels`** (when KCC-managed keys share a naming convention) or **`cnrm.cloud.google.com/ignored-labels`** (when external automation uses known prefixes).

## System Labels and KRM-Prefixed Labels

* **`managed-by-cnrm: "true"`**: Config Connector continues to manage the `managed-by-cnrm` system label on Google Cloud resources and exempts it from `owned-labels` and `ignored-labels` validation.
* **Resource leasing labels (`cnrm-lease-holder-id`, `cnrm-lease-expiration`)**: When `cnrm.cloud.google.com/management-conflict-prevention-policy: resource` is enabled, Config Connector exempts its internal lease labels from `owned-labels` and `ignored-labels` validation and ensures live external labels never leak back into Kubernetes `metadata.labels`.
* **KRM-prefixed labels (`<domain>/<name>`)**: Kubernetes-only labels containing `'/'` (such as `app.kubernetes.io/managed-by` or `argocd.argoproj.io/instance`) are stripped before Google Cloud reconciliation and before `owned-labels` / `ignored-labels` validation.
* **Zero Kubernetes state leakage**: Preserved external Google Cloud labels are merged only into the outbound Google Cloud request and are **never** written back into Kubernetes `metadata.labels`, `spec`, or `status` (under either `state-into-spec: absent` or `state-into-spec: merge`).

## Controller Stack Coverage

| Controller Stack | Coverage |
| :--- | :--- |
| **Terraform (TF)** | Supported automatically across all Terraform-backed resources with `metadataMapping.labels` (including top-level `labels`, `resource_labels`, `user_labels`, `node_affinity_labels`, `metadata`, and nested `settings.user_labels`). |
| **DCL** | Supported automatically across all DCL-backed resources with `x-dcl-labels` (`labels` and `userLabels`). |
| **Direct** | Supported centrally in `directbase` (annotation validation, deletion bypass, context propagation), shared Direct helpers (`CompareGreenfieldSpecAndLabels`, `CompareBrownfieldSpecAndLabels`, `ReconcileProtoLabels`), and representative Direct controllers including `PubSubTopic`, `PubSubSubscription`, `BigQueryDataset`, `BigQueryTable`, `SpannerInstance`, `KMSCryptoKey`, `SQLInstance`, `AlloyDBCluster`, `FilestoreInstance`, `NetworkServicesEdgeCacheService`, `VertexAIFeaturestoreEntityType`, and `VertexAIFeaturestoreEntityTypeFeature`. |

## Configuration Examples

### Example 1: Preserve All External Labels on a `StorageBucket` (`label-mode: "merge"`)

```yaml
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: analytics-raw-data
  labels:
    app: analytics
    env: prod
  annotations:
    cnrm.cloud.google.com/label-mode: "merge"
spec:
  location: US
  uniformBucketLevelAccess: true
```

Any labels added out-of-band on the bucket in Google Cloud (for example, `cost-center: data-eng` or `compliance-tier: restricted`) are preserved across reconciliations without triggering unnecessary updates.

### Example 2: Manage a Fixed Prefix with Full Deletion Support on a `PubSubTopic` (`owned-labels`)

```yaml
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: orders-events
  labels:
    app-service: orders
    app-tier: backend
    env: prod
  annotations:
    cnrm.cloud.google.com/owned-labels: "app-*,env"
spec:
  messageRetentionDuration: "86400s"
```

Removing `app-tier` from `metadata.labels` deletes `app-tier` in Google Cloud, while external labels that do not match `app-*` or `env` (such as `finops-owner: platform`) remain untouched.

### Example 3: Ignore External Automation Prefixes on a `BigQueryDataset` (`ignored-labels`)

```yaml
apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: warehouse_curated
  labels:
    team: data-platform
    domain: commerce
  annotations:
    cnrm.cloud.google.com/ignored-labels: "finops-*,billing-*,goog-*"
spec:
  location: US
```

External labels matching `finops-*`, `billing-*`, or `goog-*` are preserved in Google Cloud, while all other labels remain authoritatively managed (including explicit deletion when removed from `metadata.labels`).

## Operational Notes

* **Immediate reconciliation trigger**: Adding, modifying, or removing `cnrm.cloud.google.com/label-mode`, `cnrm.cloud.google.com/owned-labels`, or `cnrm.cloud.google.com/ignored-labels` immediately triggers reconciliation via Config Connector's watch predicate without waiting for the periodic reconcile interval.
* **Deletion safety**: Label policy validation is bypassed when a Kubernetes resource is being deleted (`metadata.deletionTimestamp` is set), ensuring a misconfigured label policy annotation can never trap a resource in the `Terminating` state.
* **Phased rollout**: Following Config Connector's phased opt-in feature rollout model, label preservation is introduced first via per-resource annotations. Namespace-level (`ConfigConnectorContext`) and cluster-level (`ConfigConnector`) defaults are planned for subsequent rollout phases once resource-level semantics stabilize.

---

## Further Reading

* [Choose Controller Implementations (Direct vs. Terraform)](controller-configuration.md) to check or configure which controller manages a resource.
* [Pause Reconciliation](pause.md) for pausing actuation on a resource, namespace, or cluster.
* [Configure Exponential Backoff](exponential-backoff-configuration.md) for customizing error retry ceilings on Direct-managed resources.
