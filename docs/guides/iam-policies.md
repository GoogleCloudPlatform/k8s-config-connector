# IAM Policy Resources in Config Connector

Config Connector allows you to manage Google Cloud Identity and Access Management (IAM) permissions declaratively using Kubernetes Custom Resources.

Config Connector provides four Custom Resource Definitions (CRDs) for managing IAM:

- **`IAMPolicy`**: Authoritative management of the entire IAM policy for a Google Cloud resource. Any bindings not explicitly listed in `IAMPolicy` are removed from the target resource upon reconciliation.
- **`IAMPartialPolicy`**: Non-authoritative management of specific role bindings. Only manages the roles and members defined in its spec and preserves other bindings managed outside this resource.
- **`IAMPolicyMember`**: Non-authoritative, fine-grained management of a single member bound to a single role.
- **`IAMAuditConfig`**: Configures service-level audit logging for `Project`, `Folder`, and `Organization` resources.

> **Caution:** Because `IAMPolicy` is authoritative, it overwrites the full policy on the target resource. Never manage the same target resource with both `IAMPolicy` and `IAMPartialPolicy` or `IAMPolicyMember`.

This guide details how to reference target GCP resources (`resourceRef`) and IAM identities (`member` vs `memberFrom`), including tested examples from the Config Connector test suite.

---

## Referencing Target Resources (`resourceRef`)

Every IAM resource (`IAMPolicy`, `IAMPartialPolicy`, `IAMPolicyMember`, and `IAMAuditConfig`) specifies the target Google Cloud resource whose permissions are being configured using the `spec.resourceRef` field.

`spec.resourceRef` is **immutable**. Once created, an IAM resource cannot be pointed to a different target resource.

### Referencing KCC-Managed Resources (`name` and `namespace`)

When the target Google Cloud resource is managed by Config Connector in your Kubernetes cluster, reference it using `name` and `kind` (and optionally `apiVersion`):

- **Same-namespace references**: If the target resource resides in the same Kubernetes namespace as the IAM resource, specify `name` and `kind`:
  ```yaml
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: my-topic
  ```
- **Cross-namespace references**: If the target resource resides in a different Kubernetes namespace, specify `namespace` along with `name` and `kind`:
  ```yaml
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: my-topic
    namespace: shared-infrastructure
  ```

Config Connector automatically resolves the target resource's Google Cloud URI once the referenced Kubernetes resource has reconciled and acquired its Google Cloud identifier.

### Referencing Resources Not Managed by KCC (`external`)

When the target Google Cloud resource is not managed by Config Connector (for example, a pre-existing GCP project, an external folder, or a resource created outside Kubernetes via the Google Cloud console or Terraform), use the `external` field:

```yaml
resourceRef:
  apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
  kind: Project
  external: projects/my-project-id
```

When specifying `external`:
- Do **not** provide `name` or `namespace`.
- Provide the GCP resource identifier matching the format required for that resource kind.

### External Reference Formats per Kind

Each GCP resource kind expects a specific format for its `external` field. For example:
- **`Project`**: `projects/{{project_id}}` or `{{project_id}}`
- **`Folder`**: `folders/{{folder_id}}`
- **`Organization`**: `{{org_id}}` or `organizations/{{org_id}}`
- **`BillingAccount`**: `{{billing_account_id}}`
- **`PubSubTopic`**: `projects/{{project}}/topics/{{name}}`
- **`StorageBucket`**: `{{name}}`

Because the supported formats are generated directly from the Config Connector IAM support definitions (`pkg/controller/iam/iamsupport`), refer to the canonical reference tables instead of relying on hardcoded lists:

- [IAMPolicy External Reference Formats](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicy#supported_resources)
- [IAMPartialPolicy External Reference Formats](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampartialpolicy#supported_resources)
- [IAMPolicyMember External Reference Formats](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicymember#supported_resources)
- [IAMAuditConfig External Reference Formats](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iamauditconfig#supported_resources)

### External-Only Kinds (`Organization`, `BillingAccount`)

Certain Google Cloud resource types cannot be created or managed by Config Connector as Custom Resources:

- **`Organization`** (`resourcemanager.cnrm.cloud.google.com/v1beta1`)
- **`BillingAccount`** (`billing.cnrm.cloud.google.com/v1beta1`)

These kinds are **external-only** in Config Connector IAM resources. You **must** reference them using `external`. Referencing an `Organization` or `BillingAccount` by `name` or `namespace` will fail reconciliation because there are no corresponding resource controllers in Config Connector to create or resolve them.

### Tested Examples: `resourceRef`

#### Referencing an External Organization with `IAMPolicyMember`
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/externalonlyref/organizationiampolicymember/create.yaml`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-org-admin
spec:
  member: serviceAccount:my-sa@my-project.iam.gserviceaccount.com
  role: roles/resourcemanager.organizationAdmin
  resourceRef:
    apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
    kind: Organization
    external: "123456789012"
```

#### Referencing an External Billing Account with `IAMPolicyMember`
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/externalonlyref/billingaccountiampolicymember/create.yaml`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-billing-viewer
spec:
  member: serviceAccount:my-sa@my-project.iam.gserviceaccount.com
  role: roles/billing.viewer
  resourceRef:
    apiVersion: billing.cnrm.cloud.google.com/v1beta1
    kind: BillingAccount
    external: "012345-678901-ABCDEF"
```

#### Authoritative `IAMPolicy` on an External Organization
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicy/externalonlyref/organizationiampolicy/create.yaml`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicy
metadata:
  name: iampolicy-organization-root
spec:
  resourceRef:
    apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
    kind: Organization
    external: "123456789012"
  bindings:
    - role: roles/resourcemanager.organizationAdmin
      members:
        - group:cloud-admins@example.com
        - user:admin@example.com
    - role: roles/billing.creator
      members:
        - group:cloud-admins@example.com
```

#### Cross-Namespace Reference to a KCC-Managed Resource
Referencing a `PubSubTopic` provisioned in a different namespace (`infra-prod`):

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: app-topic-publisher
spec:
  member: serviceAccount:app-worker@my-project.iam.gserviceaccount.com
  role: roles/pubsub.publisher
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: events-topic
    namespace: infra-prod
```

---

## Referencing IAM Identities (`member` vs `memberFrom`)

Config Connector supports two ways to specify the identity granted a role:

- **`member`**: A static string formatted as a standard Google Cloud IAM principal.
- **`memberFrom`**: A reference to a Config Connector-managed Kubernetes resource whose identity is resolved dynamically.

### Availability

| Resource Kind | `member` Supported | `memberFrom` Supported | Notes |
| :--- | :---: | :---: | :--- |
| **`IAMPolicyMember`** | Yes (`spec.member`) | Yes (`spec.memberFrom`) | Exactly one of `member` or `memberFrom` must be specified. |
| **`IAMPartialPolicy`** | Yes (`spec.bindings[].members[].member`) | Yes (`spec.bindings[].members[].memberFrom`) | Each entry in `members[]` must specify either `member` or `memberFrom`. |
| **`IAMPolicy`** | Yes (`spec.bindings[].members[]`) | **No** | `IAMPolicy` only accepts static principal strings in `members[]`. `memberFrom` is not available. |

Both `member` and `memberFrom` are **immutable** once configured on a resource.

### Static Identity Strings (`member`)

`member` accepts any valid GCP IAM principal string. Examples include:

- Users: `user:alice@example.com`
- Service accounts: `serviceAccount:my-sa@my-project.iam.gserviceaccount.com`
- Google groups: `group:security-team@example.com`
- Cloud Identity domains: `domain:example.com`
- Public access: `allUsers`, `allAuthenticatedUsers`
- Workload identity pools: `principal://iam.googleapis.com/projects/{{project_number}}/locations/global/workloadIdentityPools/{{pool_id}}/subject/{{subject}}`

Use `member` when the principal already exists or is managed outside of Config Connector.

### Dynamic Identity References (`memberFrom`)

#### What `memberFrom` is For
In declarative workflows and GitOps, application identities (such as a custom `IAMServiceAccount`, a `LoggingLogSink` with a unique writer identity, or a Google-managed service agent via `ServiceIdentity`) are frequently provisioned in the same manifest bundle as the IAM bindings that grant them permissions.

Hardcoding generated email addresses or writer identity service accounts in manifests introduces coupling and order-of-operation headaches. `memberFrom` eliminates this by allowing you to reference the Kubernetes resource by `name` (and optionally `namespace`).

#### Resolution and Readiness
1. **Deferred resolution**: When you apply an `IAMPolicyMember` or `IAMPartialPolicy` referencing another resource via `memberFrom`, Config Connector monitors the referenced identity resource.
2. **Waiting for Ready**: GCP identities are often generated asynchronously (for example, `LoggingLogSink` generates a unique writer identity only after sink creation; `ServiceIdentity` generates a project-specific service agent email). Config Connector waits until the referenced resource reports `Ready` condition with its identity populated in its `status`.
3. **Binding reconciliation**: Once the dependency is ready, Config Connector extracts the identity from status (e.g. `status.email`, `status.writerIdentity`, or `status.serviceAccountEmailAddress`), prefixes the appropriate principal type (such as `serviceAccount:`), and reconciles the IAM policy.
4. **Pending dependencies**: Until the referenced resource is ready, the IAM resource sets its `Ready` condition to `False` with details indicating which dependency is waiting to resolve.

#### Supported `memberFrom` Fields
For the exact schema and supported fields, consult the generated CRD references:

- [IAMPolicyMember Spec Reference (`memberFrom`)](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampolicymember#schema)
- [IAMPartialPolicy Spec Reference (`memberFrom`)](https://cloud.google.com/config-connector/docs/reference/resource-docs/iam/iampartialpolicy#schema)

The supported `memberFrom` fields include:

- **`serviceAccountRef`**: References an `IAMServiceAccount` (`name`, `namespace`). Resolves to `serviceAccount:<email>`.
- **`serviceIdentityRef`**: References a `ServiceIdentity` (`name`, `namespace`). Resolves to the Google Cloud service agent email from `status.email`.
- **`logSinkRef`**: References a `LoggingLogSink` (`name`, `namespace`). Resolves to the sink writer identity from `status.writerIdentity`.
- **`sqlInstanceRef`**: References a `SQLInstance` (`name`, `namespace`). Resolves to the Cloud SQL service account from `status.serviceAccountEmailAddress`.
- **`bigQueryConnectionConnectionRef`**: References a `BigQueryConnectionConnection` (`name`, `namespace`, `type: spark|cloudSQL|cloudResource`). Resolves to the connection service account in `status.observedState.<type>.serviceAccountID`.

> **Note:** Only one subfield can be set within a `memberFrom` object.

### Tested Examples: `memberFrom`

#### `IAMPolicyMember` with `serviceAccountRef`
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/memberfrom/serviceaccountref/`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-sa-editor
spec:
  memberFrom:
    serviceAccountRef:
      name: my-app-sa
  role: roles/editor
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: my-app-topic
---
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMServiceAccount
metadata:
  name: my-app-sa
spec:
  displayName: "Application Service Account"
```

#### `IAMPartialPolicy` with `serviceAccountRef`
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampartialpolicy/memberfrom/serviceaccountref/`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPartialPolicy
metadata:
  name: iampartialpolicy-topic-bindings
spec:
  bindings:
    - role: roles/pubsub.publisher
      members:
        - memberFrom:
            serviceAccountRef:
              name: publisher-sa
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: events-topic
```

#### `IAMPolicyMember` with `logSinkRef` (Writer Identity)
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/memberfrom/logsinkref/`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-logsink-publisher
spec:
  memberFrom:
    logSinkRef:
      name: audit-log-sink
  role: roles/pubsub.publisher
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: audit-logs-topic
---
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: audit-log-sink
spec:
  destination:
    pubSubTopicRef:
      name: audit-logs-topic
  filter: 'resource.type="bigquery_project" AND logName:"cloudaudit.googleapis.com"'
  uniqueWriterIdentity: true
```

#### `IAMPolicyMember` with `serviceIdentityRef` (Service Agent)
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/memberfrom/serviceidentityref/`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-serviceidentity-viewer
spec:
  memberFrom:
    serviceIdentityRef:
      name: artifactregistry-identity
  role: roles/reader
  resourceRef:
    apiVersion: artifactregistry.cnrm.cloud.google.com/v1beta1
    kind: ArtifactRegistryRepository
    name: container-repo
---
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: ServiceIdentity
metadata:
  name: artifactregistry-identity
spec:
  service: artifactregistry.googleapis.com
```

#### `IAMPolicyMember` with `sqlInstanceRef`
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/memberfrom/sqlinstanceref/`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-sql-crypto-user
spec:
  memberFrom:
    sqlInstanceRef:
      name: prod-db-instance
  role: roles/cloudkms.cryptoKeyEncrypterDecrypter
  resourceRef:
    apiVersion: kms.cnrm.cloud.google.com/v1beta1
    kind: KMSCryptoKey
    name: db-encryption-key
```

#### `IAMPolicyMember` with `bigQueryConnectionConnectionRef`
Adapted from `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/memberfrom/bigqueryconnectionconnectionref/`:

```yaml
apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPolicyMember
metadata:
  name: iampolicymember-bq-cloudsql-client
spec:
  memberFrom:
    bigQueryConnectionConnectionRef:
      type: cloudSQL
      name: bq-to-cloudsql-conn
  role: roles/cloudsql.client
  resourceRef:
    apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
    kind: Project
    external: projects/my-project-id
```

---

## Summary of Reference Rules

| Property | Rule |
| :--- | :--- |
| **Target in same namespace** | Use `resourceRef.name` and `resourceRef.kind`. |
| **Target in another namespace** | Use `resourceRef.name`, `resourceRef.namespace`, and `resourceRef.kind`. |
| **Target outside KCC** | Use `resourceRef.external` with the kind's expected URI format. Omit `name` and `namespace`. |
| **Organization or BillingAccount target** | Always use `resourceRef.external`. These resources are external-only in KCC. |
| **Static IAM principal** | Use `member` (e.g. `user:...`, `serviceAccount:...`, `group:...`). |
| **KCC-managed IAM identity** | Use `memberFrom` in `IAMPolicyMember` or `IAMPartialPolicy`. Config Connector waits for the resource to be `Ready` before binding. |
| **`IAMPolicy` member types** | `IAMPolicy` only supports `member` strings; `memberFrom` is not supported. |
| **Immutability** | `resourceRef`, `member`, and `memberFrom` are immutable once created. |
