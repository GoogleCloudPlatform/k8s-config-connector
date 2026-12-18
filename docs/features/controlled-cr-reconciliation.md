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
  * In **namespaced mode**: Gradually updates `cnrm.cloud.google.com/cc-config-hash` and rolls out per-namespace `cnrm-controller-manager` `StatefulSet`s across active namespaces, bounding the number of simultaneously rolling/unavailable controller-manager `StatefulSet`s according to `spec.experiments.rolloutStrategy.maxUnavailable` (default: `"10%"`, minimum `1`). As each updated `StatefulSet` completes its rollout and becomes ready, the operator proceeds to the next namespace.
* **Namespace changes (`ConfigConnectorContext` object)**:
  * Automatically updates `cnrm.cloud.google.com/ccc-config-hash` and rolls out **only** the `cnrm-controller-manager` `StatefulSet` managing that specific namespace.

#### Configuring Gradual Rollouts in Namespaced Mode

You can tune the concurrency of global configuration rollouts in namespaced mode using `spec.experiments.rolloutStrategy.maxUnavailable` on the cluster-wide `ConfigConnector` object:

```yaml
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: namespaced
  experiments:
    rolloutStrategy:
      # Positive integer (e.g. 5) or percentage between 1% and 100% (e.g. "10%").
      # Percentage values round down with a minimum of 1. Defaults to "10%".
      # Set to "100%" to update all namespaces immediately without throttling.
      maxUnavailable: "10%"
    resourceSettings:
      mode: exclude
      resources:
        - group: pubsub.cnrm.cloud.google.com
```

Modifying `spec.experiments.rolloutStrategy` does not alter `cnrm.cloud.google.com/cc-config-hash` and does not trigger controller-manager restarts on its own. If you adjust `maxUnavailable` while a global rollout is already in progress, deferred namespaces pick up the new limit on their next requeue.

During a gradual rollout:
* **Status and events**: Deferred `ConfigConnectorContext` objects keep `status.healthy: true` and emit a `Normal` `RolloutDeferred` Kubernetes event (rate-limited while waiting) instead of failing reconciliation.
* **Local changes while deferred**: Non-`StatefulSet` local `ConfigConnectorContext` updates (such as `googleServiceAccount` updates on the per-namespace `ServiceAccount`) apply immediately, while `StatefulSet`-level updates (including `NamespacedControllerResource` and `NamespacedControllerReconciler` customizations) wait until the namespace acquires a rollout slot.
* **Recovery without deadlock**: If an existing per-namespace `StatefulSet` is already unavailable (for example, stalled on an unhealthy configuration), it proceeds immediately to allow roll-forward or rollback recovery without waiting for additional rollout budget.
* **Unaffected cases**: Cluster mode, initial `ConfigConnectorContext` installations, scaled-to-zero `StatefulSet`s, and `ConfigConnectorContext` deletions are not throttled by `rolloutStrategy`.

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
