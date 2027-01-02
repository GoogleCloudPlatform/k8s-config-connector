# Config Connector Preview Command

The `config-connector preview` command supports two strictly read-only modes:

1. **Local-Manifest Adoption Preview (Clusterless):** Compare local KRM YAML manifests against live GCP state without a Kubernetes cluster or kubeconfig, showing a plan-style field diff (`+` / `-` / `!`) of what Config Connector would create, update, leave unchanged, or reject on immutable fields if applied.
2. **Live Cluster Controller Migration Preview:** List resources already in a Kubernetes cluster and compare baseline controller reconciliation against an alternative controller implementation (e.g., Terraform/DCL vs. Direct).

---

## Mode 1: Local-Manifest Adoption Preview (Clusterless, Read-Only)

Use local-manifest mode before applying manifests to adopt existing GCP resources. No Kubernetes cluster is required; manifests are reconciled in-memory against live GCP using a strict read-only transport interceptor.

### Safety Guarantees

- **Zero GCP mutations:** All mutating HTTP calls (`POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`, HTTP method-override headers, unsafe/opaque URL paths, and HTTP `307`/`308` redirects to mutating endpoints) are blocked before reaching upstream GCP, and cross-host, cross-port, or HTTPS-to-HTTP downgrade redirects are refused to protect OAuth 2.0 bearer tokens. Only `GET` and an explicit read-only `POST` custom-method allowlist (such as `:getIamPolicy`, `:getOrgPolicy`, `:testIamPermissions`) are permitted.
- **Strict default-deny unary gRPC interception:** In local-manifest mode, unary gRPC calls are enforced at runtime via `GRPCUnaryClientInterceptor` using a strict default-deny read-only allowlist (such as `Get*`, `List*`, `Describe*`, `BatchGet*`) with composite mutating-verb denial (`ReadModifyWriteRow`, `CheckAndMutateRow`, `*And*`/`*Or*` mutations, and all unknown methods are blocked before reaching upstream GCP). No current Config Connector controllers invoke streaming gRPC RPCs; `GRPCStreamClientInterceptor()` is also implemented on the preview client for future `ControllerConfig` wiring.
- **Defense-in-depth Terraform credential isolation:** The Terraform provider is initialized with a placeholder `"dummytoken"` failsafe while read-only HTTP calls receive live OAuth 2.0 credentials inside the preview `RoundTripper`. Terraform-backed Bigtable resources that use gRPC (`BigtableInstance`, `BigtableTable`, and Terraform-mode `BigtableGCPolicy`) intentionally retain this failsafe and fail closed (`Unauthenticated`) against live GCP rather than weakening Terraform credential isolation; Direct gRPC controllers (such as `BigtableCluster`, `BigtableBackup`, and `BigtableGCPolicy` with `cnrm.cloud.google.com/reconciler: direct`) perform read-only gRPC queries safely through `GRPCUnaryClientInterceptor`.
- **Zero Kubernetes cluster writes:** All Kubernetes client operations run in an in-memory store with synthetic Server-Side Apply (`managedFields`) metadata so minimal manifests preserve unspecified live GCP fields accurately.

### Usage

Preview adopting a single local manifest:

```bash
config-connector preview -i bucket.yaml --project my-project
```

Preview with Cloud Asset Inventory (`--cai-name`) target cross-check and JSON output:

```bash
config-connector preview \
  --file bucket.yaml \
  --project my-project \
  --cai-name //storage.googleapis.com/my-bucket \
  --format json
```

Preview all `.yaml`/`.yml` manifests in a directory:

```bash
config-connector preview --dir ./manifests --project my-project
```

Preview a multi-document manifest stream from stdin as YAML:

```bash
cat manifests.yaml | config-connector preview --stdin --project my-project --format yaml
```

### Example Output (`--format text`)

```text
Config Connector Adoption Preview (read-only; no changes were made to GCP or Kubernetes)

~ StorageBucket default/my-bucket [UPDATE] (controller: tf)
  target: https://storage.googleapis.com/storage/v1/b/my-bucket
  + labels.env: "prod"
  + labels.managed-by-cnrm: "true"
  + labels.team: "platform"
  - labels.legacy: "true"
  ! storageClass: "STANDARD" -> "NEARLINE"
  planned GCP calls (blocked):
    - PATCH https://storage.googleapis.com/storage/v1/b/my-bucket

= PubSubTopic default/my-topic [NO_OP] (controller: direct)
  target: https://pubsub.googleapis.com/v1/projects/my-project/topics/my-topic
  No changes. Resource matches live GCP state and is safe to adopt.

+ StorageBucket default/new-bucket [CREATE] (controller: tf)
  WARNING: Resource was not found in GCP; applying this manifest will CREATE a new resource instead of adopting an existing one.
  + location: "US"
  + name: "new-bucket"

! BigQueryDataset default/my-dataset [IMMUTABLE_CONFLICT] (controller: direct)
  target: https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my-dataset
  IMMUTABLE FIELDS: location
  WARNING: Resource cannot be adopted with the current manifest because one or more immutable fields differ from live GCP state; applying this manifest will fail.

Plan: 1 no-op, 1 to update, 1 to create, 1 immutable conflict, 0 errors.
```

### Action & Diff Legend

| Symbol | Action / Diff | Meaning |
| :--- | :--- | :--- |
| `=` | `NO_OP` | Live GCP resource matches the manifest; safe to adopt with no GCP mutations. |
| `~` | `UPDATE` | Live GCP resource exists and would be updated in place (`+` added, `-` removed, `!` modified). |
| `+` | `CREATE` | Resource was not found in GCP (404); applying this manifest would create a new resource rather than adopt an existing one. |
| `!` | `IMMUTABLE_CONFLICT` | One or more immutable fields differ from live GCP state; reconciliation will fail on apply. |
| `x` | `ERROR` | Preview reconciliation failed (e.g., invalid manifest, permission denied, or unresolved reference). |

> **Note on `labels.managed-by-cnrm`:** Config Connector adds the `managed-by-cnrm: "true"` label on resources that support GCP labels and removes existing GCP labels not present in `metadata.labels`. When adopting an existing resource that was not previously managed by Config Connector, `preview` accurately surfaces `+ labels.managed-by-cnrm: "true"` (and any `- labels.<key>` removals) as an `UPDATE`.

### Local-Manifest Mode Flags

| Flag | Description | Default |
| :--- | :--- | :--- |
| `--file`, `-i` | Path to a local KRM YAML file, directory, or `-` for stdin (repeatable). | *(none)* |
| `--dir`, `-d` | Path to a directory scanned recursively for `.yaml`/`.yml` manifests. | *(none)* |
| `--stdin` | Read KRM YAML manifest(s) from standard input. | `false` |
| `--project` | Default GCP project ID applied when a manifest omits `spec.projectRef` and `cnrm.cloud.google.com/project-id`. | *(none)* |
| `--cai-name` | Optional Cloud Asset Inventory asset name (e.g. `//storage.googleapis.com/my-bucket`) to cross-check against a single manifest. | *(none)* |
| `--format` | Output format written to stdout (`text`, `json`, or `yaml`). | `text` |
| `--oauth2-token` | Optional static GCP OAuth 2.0 access token; falls back to Application Default Credentials (ADC) when unset. | *(ADC)* |
| `--namespace`, `-n` | Default Kubernetes namespace for manifests omitting `metadata.namespace`. | `default` |
| `--timeout` | Timeout for preview execution in minutes. | `15` |
| `--gcp-qps`, `-q` | Maximum QPS for GCP API requests per service (`0` disables rate limiting). | `5.0` |
| `--gcp-burst`, `-b` | Maximum burst for GCP API requests per service. | `5` |
| `--verbose`, `-v` | Log verbosity level (diagnostics written to stderr; stdout stays clean). | `0` |

> **Mutual exclusivity:** Cluster-only flags (`--kubeconfig`, `--in-cluster`, `--report-prefix`, `--full-report`/`-f`) cannot be combined with local-manifest flags (`--file`/`-i`, `--dir`/`-d`, `--stdin`).

---

## Mode 2: Live Cluster Controller Migration Preview

When none of `--file`, `--dir`, or `--stdin` is provided, `config-connector preview` runs in cluster controller-migration mode.

### Overview

The cluster-mode `preview` command performs two separate reconciliation runs:

1.  **Default Run (Baseline):** Reconciles resources using their default configured controllers. This establishes a baseline of the current "healthy" state of your resources.
2.  **Alternative Run:** Reconciles the same resources but forces them to use an alternative controller type (if supported for that resource kind). This is typically used to test the "direct" controller implementation for resources currently managed by Terraform or DCL.

After both runs complete, the tool generates a summary report comparing the results, highlighting any differences in resource state (diffs) or reconciliation health.

## Requirements

-   The `config-connector` CLI must be installed. See the [installation guide](../../../../docs/cli/README.md) for details on installing via `gcloud`.
-   The tool requires credentials to access the Kubernetes cluster (via `kubeconfig`).
-   The tool requires GCP credentials (ADC) to perform read-only checks against GCP resources to verify state.

## How it Works

1.  **Resource Discovery:** The tool connects to your Kubernetes cluster and lists all Config Connector resources (either in a specific namespace or across all namespaces).
2.  **In-Memory Reconciliation:** It uses an internal manager that mimics the standard Config Connector controller but captures all interactions (Kube API calls, GCP API calls, and object diffs) without actually applying changes to the cluster or GCP (it uses interceptors).
3.  **Analysis:** It tracks whether resources reached a "Healthy" state (successfully reconciled without unexpected GCP side effects) or an "Unhealthy" state.
4.  **Reporting:** It outputs a summary report and detailed logs of any discrepancies found during the alternative run.

## Usage

### Basic Usage

Preview all resources in the current context:

```bash
config-connector preview
```

Preview resources in a specific namespace:

```bash
config-connector preview --namespace my-namespace
```

### Advanced Usage

Enable full reports with detailed object events:

```bash
config-connector preview --full-report
```

Adjust GCP API rate limiting:

```bash
config-connector preview --gcp-qps 10 --gcp-burst 10
```

## Flags

| Flag | Description | Default |
| :--- | :--- | :--- |
| `--kubeconfig` | Path to the kubeconfig file. | Uses default rules |
| `--namespace`, `-n` | Namespace to preview. If not specified, all namespaces are previewed. | All namespaces |
| `--timeout` | Timeout for each reconciliation run in minutes. | 15 |
| `--report-prefix` | Prefix for the generated report files. A timestamp is appended. | `preview-report` |
| `--full-report`, `-f` | Write a full report with all captured objects and events. | `false` |
| `--gcp-qps`, `-q` | Maximum QPS for GCP API requests per service. Set to 0 to disable. | 5.0 |
| `--gcp-burst`, `-b` | Maximum burst for GCP API requests per service. | 5 |
| `--in-cluster` | Run the tool within a GKE cluster (uses in-cluster config). | `false` |
| `--verbose`, `-v` | Log verbosity level (klog). | 0 |

## Reports

The tool generates several files:

-   `preview-report-<timestamp>`: A summary table showing the Group, Kind, Namespace, Name, and the reconciliation status/diffs for both the default and alternative runs.
-   `preview-report-<timestamp>-detail`: (Generated if errors occur) A JSON file containing detailed information about "Unhealthy" resources.
-   `preview-report-<timestamp>-full-default`: (Generated if `--full-report` is set) Detailed event log for the default run.
-   `preview-report-<timestamp>-full-alternative`: (Generated if `--full-report` is set) Detailed event log for the alternative run.

### Understanding the Summary Report

The summary report contains the following columns:

-   **GROUP/KIND/NAMESPACE/NAME**: Identifies the resource.
-   **CURRENT-STATUS**: The current status/reason of the resource in the cluster (e.g., `UpToDate`, `UpdateFailed`).
-   **DEFAULT-CONTROLLER**: The controller used in the baseline run (e.g., `Terraform`, `Direct`).
-   **DEFAULT-RESULT**: `HEALTHY` or `UNHEALTHY`.
-   **ALTERNATIVE-CONTROLLER**: The alternative controller being tested.
-   **ALTERNATIVE-RESULT**: `HEALTHY`, `UNHEALTHY`, or `Missing` (if the alternative controller failed to pick up the resource).
-   **DEFAULT-DIFFS**: Fields that had diffs during reconciliation in the default run.
-   **ALTERNATIVE-DIFFS**: Fields that had diffs during reconciliation in the alternative run.

---

## User Instructions & Execution Methods

### Listing Available Versions

To list recent container image versions:
```bash
gcloud container images list-tags gcr.io/gke-release/cnrm/config-connector-cli --sort-by=~TIMESTAMP --limit=10
```

To list recent Git release tags:
```bash
git tag -l "v*" --sort=-v:refname | head -n 20
```

---

### Method 1: Build & Run from Local Source

Recommended for developers testing against a specific local or release branch.

1. **Authenticate with GCP and Kubernetes**:
   ```bash
   gcloud auth application-default login
   gcloud container clusters get-credentials <CLUSTER_NAME> --region <REGION> --project <PROJECT_ID>
   ```

2. **Check Out Target Version & Build**:
   ```bash
   VERSION="1.153.0"
   git clone https://github.com/GoogleCloudPlatform/k8s-config-connector.git
   cd k8s-config-connector
   git checkout tags/v${VERSION}   # Or your target release branch
   go build -o config-connector ./cmd/config-connector
   ```

3. **Run Preview**:
   ```bash
   mkdir -p reports
   ./config-connector preview --kubeconfig ~/.kube/config --report-prefix reports/preview-report --full-report
   ```

---

### Method 2: Run via Docker Image Locally

Recommended for administrators who want to run the pre-built release container without a local Go setup.

1. **Authenticate on Host**:
   ```bash
   gcloud auth application-default login
   gcloud container clusters get-credentials <CLUSTER_NAME> --region <REGION> --project <PROJECT_ID>
   ```

2. **Run Container Image**:
   ```bash
   VERSION="1.153.0"
   mkdir -p reports
   docker run --rm -it \
     --net=host \
     -u $(id -u):$(id -g) \
     -v ~/.kube/config:/configconnector/.kube/config:ro \
     -v ~/.config/gcloud:/configconnector/.config/gcloud:ro \
     -v /usr/bin/gke-gcloud-auth-plugin:/usr/bin/gke-gcloud-auth-plugin:ro \
     -v /usr/bin/gcloud:/usr/bin/gcloud:ro \
     -v /usr/lib/google-cloud-sdk:/usr/lib/google-cloud-sdk:ro \
     -v $(pwd)/reports:/configconnector/reports \
     -e KUBECONFIG=/configconnector/.kube/config \
     -e GOOGLE_APPLICATION_CREDENTIALS=/configconnector/.config/gcloud/application_default_credentials.json \
     gcr.io/gke-release/cnrm/config-connector-cli:${VERSION} \
     preview --kubeconfig=/configconnector/.kube/config --report-prefix=/configconnector/reports/preview-report
   ```

---

### Method 3: Run In-Cluster as a Kubernetes Job

Recommended for automated CI/CD pipelines or cluster-level health audits using GKE Workload Identity. When running in-cluster, specify the `--in-cluster` flag.

#### Namespace and Service Account Configuration

The Job is deployed in the `cnrm-system` namespace where Config Connector controllers run:
- **Cluster Mode**: Launch a single Job using the controller manager Service Account (`cnrm-controller-manager-config-control` or cluster SA).
- **Namespace Mode**: Launch a separate Job for each enabled namespace with:
  1. `--namespace <TARGET_NAMESPACE>` in the container command arguments.
  2. `serviceAccount` and `serviceAccountName` set to `cnrm-controller-manager-<TARGET_NAMESPACE>`.

#### 1. Create the Job Manifest (`preview-job.yaml`)

```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: preview-job-config-control
  namespace: cnrm-system
spec:
  backoffLimit: 0
  activeDeadlineSeconds: 900        # 15 minute timeout
  ttlSecondsAfterFinished: 86400    # Retain completed Job for 24 hours
  template:
    metadata:
      labels:
        cnrm.cloud.google.com/component: cnrm-controller-manager
    spec:
      serviceAccount: cnrm-controller-manager-config-control       # GSA for target namespace
      serviceAccountName: cnrm-controller-manager-config-control   # KSA for target namespace
      restartPolicy: Never
      terminationGracePeriodSeconds: 10
      volumes:
        - name: preview-volume
          emptyDir: {}
      containers:
        - name: preview
          image: gcr.io/gke-release/cnrm/config-connector-cli:1.153.0
          imagePullPolicy: Always
          workingDir: /workspace
          command: ["/bin/sh", "-c"]
          args:
            - |
              config-connector preview --in-cluster --namespace config-control --timeout 15 --report-prefix /workspace/preview-report
              echo ""
              echo "==================== PREVIEW SUMMARY REPORT ===================="
              cat /workspace/preview-report-*
          volumeMounts:
            - name: preview-volume
              mountPath: /workspace
          env:
            - name: GOMEMLIMIT
              value: "1840MiB"
          resources:
            requests:
              cpu: "500m"
              memory: "2048Mi"
            limits:
              memory: "2048Mi"
          securityContext:
            privileged: false
            runAsUser: 1000
            runAsNonRoot: true
            allowPrivilegeEscalation: false
```

#### 2. Deploy the Job & View Output

```bash
# 1. Apply the preview Job
kubectl apply -f preview-job.yaml

# 2. Wait for completion
kubectl wait --for=condition=complete job/preview-job-config-control -n cnrm-system --timeout=15m

# 3. View the generated summary table directly in your terminal
kubectl logs job/preview-job-config-control -n cnrm-system
```