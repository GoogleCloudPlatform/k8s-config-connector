# Controlled CR Reconciliation

Config Connector supports **Controlled CR Reconciliation**, allowing you to explicitly dictate which GCP resources Config Connector handles, both at the cluster (global) level and the namespace (local) level. 

By defining `ResourceSettings` within the `ConfigConnector` and `ConfigConnectorContext` configurations, platform administrators can opt-in or opt-out specific Resource groups/kinds to conserve cluster memory, avoid overlapping management, or restrict certain namespaces from provisioning specific resources.

## Precedence and Constraints

### Valid Modes
Resource lists can act in one of two modes:
* **Exclusive (Deny-list)**: `mode: exclude`. The system reconciles everything EXCEPT the resources explicitly listed. This is the default mode.
* **Inclusive (Allow-list)**: `mode: include`. The system reconciles ONLY the resources explicitly listed and ignores all others.

> [!WARNING]
> **Mode Conflicts Forbidden**: To prevent unpredictable behaviors, you cannot mix inclusive and exclusive modes across configurations. The `ConfigConnector` (global) and `ConfigConnectorContext` (namespace) **must** utilize the same `mode` value. If they clash, the `ConfigConnectorContext` will report an error (`Healthy: False`) and the Manager pod for that namespace will refuse to start tracking reconciliation until the conflict is resolved.

### Additive Layering
Because both global and local settings use the same mode, they combine **additively**:
* **In Exclusive Mode**: A resource is excluded (ignored) if it is listed in the `ConfigConnector` **OR** the `ConfigConnectorContext`.
* **In Inclusive Mode**: A resource is included (reconciled) if it is listed in the `ConfigConnector` **OR** the `ConfigConnectorContext`.

### Applying Changes (Automatic Rolling Restart)

Selective controller registration and initialization take place when the controller manager pod starts up. Whenever `resourceSettings` is modified, the Config Connector Operator automatically computes configuration hashes (`cnrm.cloud.google.com/cc-config-hash` and `cnrm.cloud.google.com/ccc-config-hash`) and triggers a graceful `RollingUpdate` of the affected controller manager `StatefulSet`s:

* **Global changes (`ConfigConnector` object)**:
  * In **cluster mode**: Automatically rolls out the central `cnrm-controller-manager` `StatefulSet` in the `cnrm-system` namespace.
  * In **namespaced mode**: Automatically updates `cnrm.cloud.google.com/cc-config-hash` and rolls out **all** per-namespace `cnrm-controller-manager` `StatefulSet`s across all active namespaces.
* **Namespace changes (`ConfigConnectorContext` object)**:
  * Automatically updates `cnrm.cloud.google.com/ccc-config-hash` and rolls out **only** the `cnrm-controller-manager` `StatefulSet` managing that specific namespace.

## Configuration Options

To configure this feature, manipulate the `ResourceSettings` block in your `ConfigConnector` and `ConfigConnectorContext` definitions.

```yaml
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector   # OR ConfigConnectorContext
metadata:
  name: configconnector.core.cnrm.cloud.google.com # Or 'configconnectorcontext.core.cnrm.cloud.google.com'
spec:
  # ... other specs ...
  experiments:
    resourceSettings:
      mode: exclude  # (Optional) Defaults to "exclude". "exclude" = Exclusive, "include" = Inclusive
      resources:
        # Exclude/Include an entire Group
        - group: pubsub.cnrm.cloud.google.com
        # Exclude/Include a specific Kind within a Group
        - group: storage.cnrm.cloud.google.com
          kind: StorageBucket 
```

### Example: Exclusion (Deny-list)

In this example, the global `ConfigConnector` ignores all `PubSub` resources cluster-wide, and a specific `ConfigConnectorContext` further ignores `StorageBucket` resources for its namespace. 

```yaml
# Global Configurator (Excludes PubSub)
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: namespaced
  experiments:
    resourceSettings:
      mode: exclude
      resources:
      - group: pubsub.cnrm.cloud.google.com
---
# Namespace Configurator (Further excludes StorageBucket)
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: test-namespace
spec:
  experiments:
    resourceSettings:
      mode: exclude
      resources:
      - group: storage.cnrm.cloud.google.com
        kind: StorageBucket
```

With this setup:
* The `test-namespace` WILL NOT reconcile any `PubSub` resources (disabled globally).
* The `test-namespace` WILL NOT reconcile any `StorageBucket` resources (disabled locally).
* Other namespaces WILL reconcile `StorageBucket`s, but NOT `PubSub` resources.

### Example: Inclusion (Allow-list)

In this example, the system only manages explicitly authorized resources.

```yaml
# Global Configurator (Permits IAMServiceAccounts)
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: namespaced
  experiments:
    resourceSettings:
      mode: include
      resources:
      - group: iam.cnrm.cloud.google.com
        kind: IAMServiceAccount
---
# Namespace Configurator (Further permits PubSubTopics)
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: data-namespace
spec:
  experiments:
    resourceSettings:
      mode: include
      resources:
      - group: pubsub.cnrm.cloud.google.com
        kind: PubSubTopic
```

With this setup:
* The `data-namespace` WILL reconcile `IAMServiceAccount` and `PubSubTopic` ONLY. Rest will be ignored.
* Other namespaces WILL reconcile `IAMServiceAccount` ONLY. Rest will be ignored.

## Opt-In Unused CRD Pruning (Experimental)

By default, Config Connector installs and retains all `v1beta1` GCP resource CRDs even when `resourceSettings` disables reconciliation for some of them. To reduce API server discovery size and CRD footprint, cluster administrators can opt in to omitting and pruning unused KCC resource CRDs by setting `spec.experiments.uninstallUnusedCRDs: true` on the cluster-scoped `ConfigConnector` resource.

* **Default**: `false` (strictly opt-in; when omitted or `false`, all `v1beta1` KCC resource CRDs remain installed).
* **Scope**: Cluster-scoped only (`ConfigConnector.spec.experiments.uninstallUnusedCRDs`). This field is not available on namespace-scoped `ConfigConnectorContext` objects because CRDs are cluster-scoped.

### Example: Exclusion Mode with Unused CRD Pruning

```yaml
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: namespaced
  experiments:
    uninstallUnusedCRDs: true
    resourceSettings:
      mode: exclude
      resources:
      - group: pubsub.cnrm.cloud.google.com
      - group: storage.cnrm.cloud.google.com
        kind: StorageBucket
```

### Example: Inclusion Mode with Unused CRD Pruning

```yaml
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: namespaced
  experiments:
    uninstallUnusedCRDs: true
    resourceSettings:
      mode: include
      resources:
      - group: iam.cnrm.cloud.google.com
        kind: IAMServiceAccount
---
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: data-namespace
spec:
  experiments:
    resourceSettings:
      mode: include
      resources:
      - group: pubsub.cnrm.cloud.google.com
        kind: PubSubTopic
```

In this example, the operator installs and keeps `IAMServiceAccount` and `PubSubTopic` CRDs (the cluster-wide union across `ConfigConnector` and all `ConfigConnectorContext` objects), omits all other GCP resource CRDs during installation, and prunes any other already-installed GCP resource CRDs that have zero existing Custom Resource instances.

### Safety Guarantees

1. **Namespaced Mode `ConfigConnectorContext` Union & Fail-Closed Validation**:
   * **Inclusion (`mode: include`)**: The operator computes the cluster-wide union of resources enabled in `ConfigConnector` and every `ConfigConnectorContext` (including terminating `ConfigConnectorContext` objects still finalizing resources). A CRD enabled in any namespace is never omitted or pruned.
   * **Exclusion (`mode: exclude` or omitted mode)**: Only global exclusions on `ConfigConnector` make a CRD eligible for omission or pruning. Namespace-local exclusions on `ConfigConnectorContext` do not prune cluster-wide CRDs needed by other namespaces.
   * **Unrestricted Global Config**: When `ConfigConnector.spec.experiments.resourceSettings` is unset, no CRDs are omitted or pruned.
   * **Mode Conflicts / Invalid Modes**: If any `ConfigConnectorContext` conflicts with `ConfigConnector` (mixing `include` and `exclude`) or specifies an unrecognized mode, the operator fails closed, preserves all CRDs, and emits a `Warning` event (`CRDPruningSkipped`) identifying the conflicting namespace(s).
2. **Apply-Before-Prune Ordering**: Active CRDs and system components are applied first. If manifest application fails, pruning does not run.
3. **Fail-Closed Zero-Instance Pre-Flight Check**: Before deleting any installed CRD, the operator performs a quorum metadata list (`limit=1`) across all namespaces for the CRD's served storage version (or all served versions if the storage version is not served).
   * If any Custom Resource instance exists in any namespace (including terminating resources held by finalizers), the CRD is **preserved** and a `Warning` event (`CRDPruningSkipped`) is recorded on `ConfigConnector`.
   * If the instance check returns any error (such as RBAC `403 Forbidden`, `404 NotFound`, timeout, or no served versions), the operator **fails closed**, preserves the CRD, and records a `Warning` event (`CRDPruningSkipped`).
   * Only when zero instances are verified does the operator delete the CRD (using a UID precondition) and record a `Normal` event (`CRDPruned`). Individual skipped CRDs do not mark `ConfigConnector` unhealthy and do not block pruning other verified-empty CRDs.
4. **Core, Operator, Ignored, and Third-Party CRD Protection**: Operator core CRDs (`core.cnrm.cloud.google.com`, `customize.core.cnrm.cloud.google.com`), ignored CRDs, CRDs annotated with `addons.k8s.io/ignore`, CRDs without KCC system/managed labels, and third-party CRDs are never omitted or pruned.
5. **No Spurious Controller-Manager Restarts**: Toggling `uninstallUnusedCRDs` does not change `cnrm.cloud.google.com/cc-config-hash` and does not trigger rolling restarts of `cnrm-controller-manager` pods.
6. **Lossless Re-Enablement**: Setting `uninstallUnusedCRDs: false`, removing a resource from an `exclude` list, or adding a resource to `ConfigConnector` or any `ConfigConnectorContext` `include` list triggers immediate reconciliation and re-installation of the CRD from the operator's bundle.

### Recommended Workflow & Operational Notes

1. **Apply `resourceSettings` first** with `uninstallUnusedCRDs` disabled (default `false`) and wait for `cnrm-controller-manager` rolling restarts to complete.
2. **Pause creation of excluded resources** in GitOps/CI pipelines and verify no instances remain (`kubectl get <kind> -A`) to avoid concurrent creation races during pruning.
3. **Enable `spec.experiments.uninstallUnusedCRDs: true`** on `ConfigConnector` and monitor events with `kubectl describe configconnector configconnector.core.cnrm.cloud.google.com` for `CRDPruned` and `CRDPruningSkipped` events.

> [!NOTE]
> `cnrm-deletiondefender` and `cnrm-unmanaged-detector` watch KCC CRDs present in the cluster without evaluating `resourceSettings`. CRDs omitted during initial installation are never watched by these components. If an already-installed CRD is pruned while those pods are running, their reflectors may log benign `404 NotFound` watch errors for the removed CRD until those pods are restarted.
