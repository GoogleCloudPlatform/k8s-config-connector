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

# Managing GCP IAM with Config Connector

Config Connector allows you to declaratively manage Google Cloud Identity and Access Management (IAM) policies, partial policies, policy members, and audit configs using Kubernetes resources.

Config Connector provides four Custom Resource Definitions (CRDs) in the `iam.cnrm.cloud.google.com` API group for managing access to Google Cloud resources:

1. **`IAMPolicy`**: Authoritative management of the entire IAM policy on a resource.
2. **`IAMPartialPolicy`**: Non-authoritative management of specific role bindings without overwriting unmanaged bindings.
3. **`IAMPolicyMember`**: Fine-grained, non-authoritative management of an individual identity-role pair.
4. **`IAMAuditConfig`**: Management of IAM audit logging configurations for Google Cloud services (supported on `Project`, `Folder`, and `Organization`).

---

## Choosing an IAM resource

When deciding which IAM resource to use, consider whether your team requires exclusive, authoritative control over all permissions on a resource or whether multiple teams and automated tools need to share access management:

- **`IAMPolicy` (Authoritative)**:
  - Represents the entire, desired IAM policy for the target resource.
  - Replaces all existing bindings on the resource with the ones declared in `spec.bindings`. Any existing bindings or audit configs omitted from the manifest are **removed**.
  - *Pitfalls*: Applying an `IAMPolicy` to a project or folder without specifying existing administrative bindings (such as project owners, Google-managed service accounts, or your current identity) can lock you out of the resource or disrupt cloud services. Do not mix `IAMPolicy` with `IAMPartialPolicy` or `IAMPolicyMember` on the same resource.
- **`IAMPartialPolicy` (Non-authoritative, binding-level)**:
  - Manages only the list of bindings specified in `spec.bindings`.
  - Preserves any other bindings on the Google Cloud resource that are not declared in this resource.
  - Tracks the specific bindings it owns; deleting the `IAMPartialPolicy` removes only its managed bindings, leaving unmanaged bindings intact.
- **`IAMPolicyMember` (Non-authoritative, member-level)**:
  - Represents a single grant of a single `role` to a single `member` (or `memberFrom`).
  - Best suited when different teams or pipelines need to grant access independently without coordinating full policy or binding lists.
- **`IAMAuditConfig`**:
  - Configures audit logging behavior for a specific Google Cloud service.
  - Supported only on hierarchical containers: `Project`, `Folder`, and `Organization`.

For detailed specifications, see the reference documentation for [IAMPolicy](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicy), [IAMPartialPolicy](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampartialpolicy), [IAMPolicyMember](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicymember), and [IAMAuditConfig](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iamauditconfig).

---

## Referencing resources and members: resourceRef and memberFrom

IAM resources connect to target Google Cloud resources and identities via references:

- **`spec.resourceRef`**:
  - **By `name`**: References a Config Connector resource in the same Kubernetes namespace (e.g. `name: my-pubsub-topic`).
  - **By `name` and `namespace`**: References a Config Connector resource in another Kubernetes namespace (e.g. `name: my-bucket`, `namespace: storage-ns`).
  - **By `external`**: References an existing Google Cloud resource not managed by Config Connector, or resources that only exist at the organizational/billing level (e.g. `external: projects/my-project-id/topics/my-topic` or `external: organizations/123456789012`).
  - For accepted `external` reference string formats per resource kind, refer to the generated "External Reference Formats" tables on the IAM reference pages.
- **`spec.member` vs. `spec.memberFrom`**:
  - `member`: A raw IAM member string (e.g. `serviceAccount:my-sa@my-project.iam.gserviceaccount.com`, `user:alice@example.com`, `group:devs@example.com`).
  - `memberFrom`: Supported by `IAMPolicyMember` and `IAMPartialPolicy` to reference other Config Connector-managed identities dynamically (such as `serviceAccountRef` or `serviceIdentityRef`).
  - `memberFrom` references resolve once the referenced identity resource is `Ready`.

---

## IAM support per resource kind and controller choice

Not all Google Cloud resources support IAM policies, conditional bindings, or audit configurations. Furthermore, Config Connector's internal reconciliation architecture decouples resource lifecycle management from IAM reconciliation.

### Finding IAM support for a resource kind

Config Connector maintains a single source of truth for IAM capabilities across all supported resources in `pkg/controller/iam/iamsupport`. Documentation tables and resource specifications are generated directly from this code.

To avoid configuration drift, **do not rely on hardcoded or third-party lists**. Always check the generated tables and resource pages:

1. **Generated "Supported Resources" tables on IAM reference pages**:
   Each IAM reference page contains a generated **Supported Resources** table listing every supported Kubernetes resource kind, whether it supports conditions, whether it supports audit configs, and its accepted external reference formats:
   - [IAMPolicy Supported Resources](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicy#supported_resources) (Repo source: [`scripts/generate-google3-docs/.../iam/iampolicy.md`](../../scripts/generate-google3-docs/resource-reference/generated/resource-docs/iam/iampolicy.md#supported-resources))
   - [IAMPartialPolicy Supported Resources](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampartialpolicy#supported_resources) (Repo source: [`scripts/generate-google3-docs/.../iam/iampartialpolicy.md`](../../scripts/generate-google3-docs/resource-reference/generated/resource-docs/iam/iampartialpolicy.md#supported-resources))
   - [IAMPolicyMember Supported Resources](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicymember#supported_resources) (Repo source: [`scripts/generate-google3-docs/.../iam/iampolicymember.md`](../../scripts/generate-google3-docs/resource-reference/generated/resource-docs/iam/iampolicymember.md#supported-resources))
   - [IAMAuditConfig Supported Resources](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iamauditconfig#supported_resources) (Repo source: [`scripts/generate-google3-docs/.../iam/iamauditconfig.md`](../../scripts/generate-google3-docs/resource-reference/generated/resource-docs/iam/iamauditconfig.md#supported-resources))

2. **Per-resource reference documentation**:
   On each resource's page in the [Config Connector Resource Reference](https://cloud.google.com/config-connector/docs/reference/overview), the summary properties table includes the following **IAM support** rows:
   - **Can Be Referenced by IAMPolicy/IAMPolicyMember**: `Yes` or `No`.
   - **Supports IAM Conditions**: `Yes` or `No` (or distinct rows for `IAMPolicy/IAMPartialPolicy Supports Conditions` and `IAMPolicyMember Supports Conditions` on DCL-backed resources).
   - **Supports IAM Audit Configs**: `Yes` (only on `Project`, `Folder`, and `Organization`) or `No`.
   - **IAM External Reference Format**: The exact template patterns accepted when referencing an external resource via `spec.resourceRef.external`.

> [!NOTE]
> **Special case: `BigQueryDataset`**  
> Resource-level access control for `BigQueryDataset` must be configured through the dataset's own `spec.access` field. `BigQueryDataset` does not expose standard Cloud IAM endpoints and cannot be referenced by `IAMPolicy`, `IAMPartialPolicy`, or `IAMPolicyMember`.

### Webhook validation and rejection rules

Config Connector enforces IAM invariants at admission time through its validating webhook (`pkg/webhook/iam_validator.go`). If a manifest violates any of the following constraints, the API server rejects the request immediately:

- **Unsupported resource kinds**: Referencing a resource kind in `spec.resourceRef` that does not support IAM in Config Connector is rejected with an HTTP 403 error (e.g., `GroupVersionKind <GVK> does not support IAM Policy`).
- **IAM conditions where unsupported**: Specifying conditional IAM bindings (`condition` with `title` and `expression`) on target resources that do not support conditions is rejected:
  - **Direct IAM kinds**: Resources whose IAM is reconciled by direct IAM adapters (such as `BigQueryTable`, `BigtableInstance`, etc.) do not yet support IAM conditions. The webhook rejects conditions on these resources.
  - **`ApigeeEnvironment`**: The Apigee API does not support conditional IAM bindings; any condition is rejected.
  - **DCL-based resources with `IAMPolicyMember`**: For DCL-backed resources, `IAMPolicy` and `IAMPartialPolicy` support conditions, but `IAMPolicyMember` does not. Specifying a condition on `IAMPolicyMember` targeting a DCL resource is rejected.
  - **Terraform-based resources with `supportsConditions: false`**: Any legacy resource whose underlying Terraform provider schema does not support IAM conditions rejects conditional bindings.
- **Audit configs on non-container resources**:
  - `IAMAuditConfig` is supported **only** on `Project`, `Folder`, and `Organization`. Referencing any other kind in `IAMAuditConfig` is rejected with `GroupVersionKind <GVK> does not support IAM Audit Configs`.
  - Specifying `spec.auditConfigs` within an `IAMPolicy` resource targeting anything other than `Project`, `Folder`, or `Organization` is likewise rejected.

### Controller choice and IAM reconciliation

In Config Connector, resources can be reconciled by different underlying controllers: Terraform (TF), Declarative Client Library (DCL), or Direct controllers (using official Google Cloud Go SDKs).

Users can configure a resource to use its direct controller using either:
- The resource annotation: `cnrm.cloud.google.com/reconciler: direct`
- The `ConfigConnectorContext` experiment override: `spec.experiments.controllerOverrides`

> [!IMPORTANT]
> **Controller choice does not affect IAM reconciliation**  
> Switching a resource to its direct controller **does not change how its IAM is reconciled**, nor does it change how you write `resourceRef` or `memberFrom`.
>
> IAM for a kind goes through **one IAM path chosen per kind**:
> - Config Connector's IAM controller routes reconciliation independently of the target resource's controller mode.
> - The routing path (Terraform IAM client, DCL IAM client, Direct IAM client, or External-only client) is determined solely by the target resource's `GroupKind` as defined in `pkg/controller/iam/iamsupport` and `pkg/controller/iam/iamclient`.
> - For example, even if a resource like `BigQueryDataset` or `SpannerInstance` is reconciled by a direct controller, its IAM policy (or lack thereof) follows the designated IAM client for that kind.
> - As a user, your `IAMPolicy`, `IAMPartialPolicy`, and `IAMPolicyMember` manifests remain identical regardless of whether the target resource is reconciled by Terraform, DCL, or a Direct controller.

### Reference resolution and readiness (DependencyNotReady)

When an IAM resource references a Config Connector resource in `spec.resourceRef` or an identity in `spec.memberFrom`:

1. **Resolution requires readiness**: References resolve **only after the referenced resource is `Ready`** (its `status.conditions` includes `type: Ready` with `status: "True"` and `reason: "UpToDate"`).
2. **Identity discovery**: Config Connector needs the referenced resource to be fully provisioned in Google Cloud before it can discover runtime details—such as project numbers, service account email addresses, unique resource IDs, or canonical Google Cloud resource URIs.
3. **`DependencyNotReady` status**: Until the referenced resource reaches the `Ready` state, the IAM controller cannot proceed with IAM policy reconciliation. The IAM resource will report:
   ```yaml
   status:
     conditions:
     - type: Ready
       status: "False"
       reason: DependencyNotReady
       message: "Resource '...' is not ready"
   ```
4. **Automatic reconciliation**: Once the dependency finishes provisioning and its condition transitions to `Ready: True`, the IAM controller detects the change and automatically reconciles the IAM permissions on Google Cloud.
