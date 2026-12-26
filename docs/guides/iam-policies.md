<!--
Copyright 2026 Google LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
-->

# IAM Policies in Config Connector

Config Connector allows you to manage Google Cloud Identity and Access Management (IAM) policies declaratively using Kubernetes Custom Resources.

Config Connector provides four Custom Resource Definitions (CRDs) in the `iam.cnrm.cloud.google.com` group:

* [**`IAMPolicy`**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicy): Authoritative control over the entire IAM policy of a resource.
* [**`IAMPartialPolicy`**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampartialpolicy): Non-authoritative management of a set of role bindings.
* [**`IAMPolicyMember`**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicymember): Non-authoritative grant of a single role to a single member.
* [**`IAMAuditConfig`**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iamauditconfig): Audit log configuration for a single service on hierarchical resources.

This guide explains how each IAM resource works, their trade-offs and pitfalls, when to choose which resource, and why you should never mix authoritative and non-authoritative resources on the same target.

---

## Choosing an IAM Resource

### Summary Comparison

| Resource Kind | Scope & Granularity | Authoritative? | Deletion Behavior | Best For |
|---|---|---|---|---|
| **`IAMPolicy`** | Entire IAM policy (all bindings & audit configs) | **Yes** (replaces entire policy) | Deletes **all** bindings & audit configs on the target GCP resource | Standalone, dedicated resources where a single manifest owns all access |
| **`IAMPartialPolicy`** | Multiple bindings across specified roles & members | **No** (manages only its listed bindings) | Deletes **only** the bindings owned by this resource | Teams or modules managing multiple grants on shared resources |
| **`IAMPolicyMember`** | Exactly one member in one role | **No** (manages only this specific grant) | Deletes **only** the single member grant | Least-privilege grants, app-specific bindings, self-service access |
| **`IAMAuditConfig`** | Audit log configuration for one service | **No** (for role bindings); authoritative for the specified service | Deletes the audit config for the specified service | Data Access audit log configuration on Project, Folder, or Organization |

---

### IAMPolicy

`IAMPolicy` provides **authoritative** management of the entire IAM policy attached to a Google Cloud resource. When Config Connector reconciles an `IAMPolicy`, the target resource's IAM policy is overwritten to match the exact list of bindings and audit configs declared in `spec.bindings` and `spec.auditConfigs`.

#### Key Characteristics

* **Full Desired State**: Any existing role bindings or audit configs on the GCP resource that are **not** listed in the `IAMPolicy` spec are removed during reconciliation.
* **Deletion Impact**: When an `IAMPolicy` Kubernetes resource is deleted, Config Connector deletes **all** bindings and audit configs from the associated Google Cloud resource's IAM policy.

#### Pitfalls and Risks

* **Accidental Lockout**: If you apply an `IAMPolicy` on a `Project` or `Folder` without including the identities required to administer the resource (such as your own user or group with `roles/owner` or `roles/resourcemanager.organizationAdmin`), you can permanently lock yourself out of the resource.
* **Breaking Google Cloud Services**: Google Cloud automatically provisions default service accounts and service agents (for example, the default Compute Engine service account or the Google APIs Service Agent) with required IAM roles on projects. Omitting these bindings from an `IAMPolicy` causes dependent GCP services to lose access and fail.
* **External Conflicts**: Any IAM bindings added through the Google Cloud Console, `gcloud`, Terraform, or other tools will be overwritten and removed on the next reconciliation loop of `IAMPolicy`.
* **Reconciliation Fights**: Combining `IAMPolicy` with `IAMPartialPolicy`, `IAMPolicyMember`, or `IAMAuditConfig` on the same target resource results in conflicting reconcilers clobbering each other's changes.

#### Example

The following example manages the complete IAM policy on a `LoggingLogView` resource:

```yaml
# Based on pkg/test/resourcefixture/testdata/iampolicies/iampolicy/resources/logginglogview/create.yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicy
metadata:
  name: iampolicy-sample
spec:
  resourceRef:
    apiVersion: logging.cnrm.cloud.google.com/v1beta1
    kind: LoggingLogView
    name: logginglogview-sample
  bindings:
    - role: roles/logging.viewAccessor
      members:
        - serviceAccount:my-sa@my-project.iam.gserviceaccount.com
```

---

### IAMPartialPolicy

`IAMPartialPolicy` represents **non-authoritative** intent for a set of IAM bindings. Config Connector merges the bindings specified in `spec.bindings` with the existing bindings on the underlying Google Cloud resource, leaving unmanaged bindings and audit configs untouched.

#### Key Characteristics

* **Additive & Non-Destructive**: Existing bindings for roles and members not managed by this `IAMPartialPolicy` are preserved.
* **Ownership Tracking**: Config Connector tracks which bindings are owned by the `IAMPartialPolicy` (reflected in `status.allBindings`). When you update `spec.bindings`, Config Connector only modifies or removes bindings that were previously managed by this resource.
* **Deletion Impact**: Deleting an `IAMPartialPolicy` removes **only** the bindings managed by that specific resource. All other bindings on the GCP resource remain intact.

#### Considerations

* Multiple `IAMPartialPolicy` resources can safely target the same Google Cloud resource, provided they do not attempt to manage conflicting or overlapping `(role, member)` pairs.
* Each entry in `spec.bindings[].members` is an object with either a direct `member` string or a `memberFrom` reference to another Config Connector resource (such as a ServiceAccount).

#### Example

The following example grants roles on a `PubSubTopic` without modifying other existing bindings:

```yaml
# Based on pkg/test/resourcefixture/testdata/iampolicies/iampartialpolicy/resources/pubsubtopic/create.yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPartialPolicy
metadata:
  name: iampartialpolicy-sample
spec:
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: pubsubtopic-sample
  bindings:
    - role: roles/pubsub.publisher
      members:
        - member: user:alice@example.com
        - member: serviceAccount:my-app-sa@my-project.iam.gserviceaccount.com
```

---

### IAMPolicyMember

`IAMPolicyMember` is the simplest and most granular IAM resource in Config Connector. It represents a **single grant** of one role to one member on a target resource.

#### Key Characteristics

* **Granular and Isolated**: Manages exactly one `(member, role)` binding (with an optional condition, where supported). Other members of the same role and other roles are completely unaffected.
* **Deletion Impact**: Deleting an `IAMPolicyMember` removes **only** that specific member grant from the associated Google Cloud resource's IAM policy.
* **Ideal for Workload Grants**: Highly suited for co-locating permission grants alongside workload manifests. For example, an application deployment manifest can include an `IAMPolicyMember` granting its own ServiceAccount permission to publish to a Pub/Sub topic or read from a Storage bucket.

#### Example (Direct Member)

```yaml
# Based on pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/externalonlyref/billingaccountiampolicymember/create.yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-sample
spec:
  member: serviceAccount:my-sa@my-project.iam.gserviceaccount.com
  role: roles/pubsub.publisher
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: pubsubtopic-sample
```

#### Example (Member via `memberFrom`)

`IAMPolicyMember` can also resolve identities dynamically from KCC-managed resources using `spec.memberFrom`:

```yaml
# Based on pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/resources/logginglogview/create.yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-memberfrom-sample
spec:
  memberFrom:
    serviceAccountRef:
      name: my-serviceaccount
  role: roles/logging.viewAccessor
  resourceRef:
    apiVersion: logging.cnrm.cloud.google.com/v1beta1
    kind: LoggingLogView
    name: logginglogview-sample
```

---

### IAMAuditConfig

`IAMAuditConfig` manages Data Access audit logging configurations (such as `ADMIN_READ`, `DATA_READ`, and `DATA_WRITE` log types) and exempted members for a single Google Cloud service (or `allServices`).

#### Key Characteristics

* **Target Scope**: Data Access audit configs in GCP IAM are only supported on hierarchical container resources: **`Project`**, **`Folder`**, and **`Organization`**. The GCP API does not accept audit configs on individual resource kinds (such as buckets, topics, or compute instances). The admission webhook rejects `IAMAuditConfig` targeting other resource kinds.
* **Service Isolation**: Each `IAMAuditConfig` manages audit logging for one Google Cloud service (specified in `spec.service`, e.g., `allServices` or `storage.googleapis.com`). It does not alter IAM role bindings or audit configs for other services.
* **Deletion Impact**: Deleting an `IAMAuditConfig` removes the audit logging configuration for the specified service from the target resource's IAM policy.

#### Example

The following example configures Data Access audit logs on a `Project`:

```yaml
# Based on config/samples/resources/iamauditconfig/project-level-audit-config/iam_v1beta1_iamauditconfig.yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMAuditConfig
metadata:
  name: iamauditconfig-sample
spec:
  service: allServices
  auditLogConfigs:
    - logType: DATA_WRITE
    - logType: DATA_READ
      exemptedMembers:
        - serviceAccount:audited-sa@my-project.iam.gserviceaccount.com
  resourceRef:
    apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
    kind: Project
    external: projects/my-project-id
```

---

## When to Use Which

When deciding which IAM resource to use, consider the following decision guidelines:

1. **Use `IAMPolicyMember` when:**
   * You want to grant an individual identity (such as a ServiceAccount, user, or group) access to a resource.
   * Multiple teams, applications, or pipelines manage access to the same resource independently.
   * You are bundling access permissions alongside the application manifest that requires them.

2. **Use `IAMPartialPolicy` when:**
   * You need to declare a coherent batch of bindings together (e.g., granting several roles to multiple members of a development team).
   * You want to manage a subset of bindings declaratively while allowing other teams, GCP defaults, or automated tools to manage the rest.

3. **Use `IAMPolicy` when:**
   * You need complete, authoritative control over the entire IAM policy of a dedicated, standalone resource (such as a KMS KeyRing or an isolated Secret).
   * No other team, pipeline, or external tool modifies IAM on that resource.
   * **Caution**: Avoid using `IAMPolicy` on `Project`, `Folder`, or `Organization` resources unless you are prepared to explicitly specify every binding, including all Google-managed service agents and admin access.

4. **Use `IAMAuditConfig` when:**
   * You need to enable or customize Data Access audit logging on a `Project`, `Folder`, or `Organization` without affecting IAM role bindings.

---

## Why You Must Not Mix IAMPolicy with Other Kinds

> **Important**: Never use `IAMPolicy` in conjunction with `IAMPartialPolicy`, `IAMPolicyMember`, or `IAMAuditConfig` for the same target resource.

### The Conflict Mechanism

* `IAMPolicy` is **authoritative**: on every reconciliation loop, it fetches the current policy from GCP and removes any binding or audit config that is not declared in its `spec`.
* `IAMPartialPolicy`, `IAMPolicyMember`, and `IAMAuditConfig` are **additive**: on every reconciliation loop, they ensure their declared bindings or audit configs are present in GCP.

If both types manage the same target resource:
1. `IAMPolicyMember` (or `IAMPartialPolicy` / `IAMAuditConfig`) adds its binding to the GCP resource.
2. `IAMPolicy` reconciles, detects the new binding as unexpected drift, and deletes it.
3. `IAMPolicyMember` detects that its binding is missing and writes it back to GCP.
4. Steps 2 and 3 repeat continuously on every reconcile cycle.

### Consequences

* **Infinite Reconciliation Loops**: Both controllers continuously issue write calls to the GCP IAM API.
* **Quota Exhaustion**: High-frequency API calls quickly deplete Google Cloud IAM API rate limits, blocking legitimate administrative actions across your project.
* **Flapping Permissions**: Access is intermittently granted and revoked as the two controllers fight, resulting in transient permission errors for workloads.

### The Rule

For any given Google Cloud resource, choose **one** of these two models:
* **Option A (Authoritative)**: Use a single `IAMPolicy` resource to manage all bindings and audit configs.
* **Option B (Non-Authoritative)**: Use any combination of `IAMPartialPolicy`, `IAMPolicyMember`, and `IAMAuditConfig` to manage individual or grouped grants.

---

## Supported Resources and Reference Formats

Different Google Cloud resources support different IAM capabilities (for example, some kinds support IAM Conditions, while others do not; and only `Project`, `Folder`, and `Organization` support `IAMAuditConfig`).

To see the exact list of supported resources, external reference formats, and supported features for each IAM kind, refer to the generated reference documentation:

* [**`IAMPolicy` Supported Resources**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicy#supported_resources)
* [**`IAMPartialPolicy` Supported Resources**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampartialpolicy#supported_resources)
* [**`IAMPolicyMember` Supported Resources**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicymember#supported_resources)
* [**`IAMAuditConfig` Supported Resources**](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iamauditconfig#supported_resources)

These tables are generated directly from Config Connector's single source of truth (`pkg/controller/iam/iamsupport`), ensuring they reflect the exact capabilities of your version of Config Connector.
