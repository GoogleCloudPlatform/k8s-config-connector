# CAIS Identity Export Powertool

The `cais` powertool calculates and exports the official Google Cloud Asset Inventory (CAI) asset name (`caisURL`) for Config Connector (KCC) resources. It is useful for joining KCC manifests or live cluster resources against Cloud Asset Inventory exports (`gcloud asset list`, `gcloud asset export`, and CAI BigQuery tables).

> **WARNING:** This is an **experimental** powertool and is subject to change or removal in future releases without notice.

## Overview

Cloud Asset Inventory uses canonical resource names defined in the [Cloud Asset Inventory asset names reference](https://cloud.google.com/asset-inventory/docs/asset-names) — for example:

- Global resources such as `StorageBucket`: `//storage.googleapis.com/<bucket>`
- Project-ID-keyed resources such as `PubSubTopic`: `//pubsub.googleapis.com/projects/<project-id>/topics/<topic>`
- Project-number-keyed resources such as `Service`, `MonitoringDashboard`, `LoggingLogMetric`, and project-scoped `LoggingLogSink`: `//<host>/projects/<project-number>/...`
- Revision-qualified resources such as `PubSubSchema`: `//pubsub.googleapis.com/projects/<project-id>/schemas/<schema>@<revision>`

The powertool supports two main modes of operation:
1. **Local Files / Directories / Stdin Mode (Offline by Default):** Parses local YAML manifests and computes CAI asset names with zero GCP network calls unless `--resolve-gcp` is explicitly enabled.
2. **Live Cluster Mode:** Queries resources in a running Kubernetes cluster and resolves CAI asset names using live object state (including `Project` `status.number`).

---

## How to Run

Since this tool is part of the experimental `powertools` suite, you can run it directly using `go run` from the root of the Config Connector repository:

```bash
go run cmd/config-connector/main.go powertools cais [flags]
```

Alternatively, if the `config-connector` binary is compiled and installed on your system, you can run:

```bash
config-connector powertools cais [flags]
```

---

## Input Modes

### 1. Static Files, Directories, or Standard Input (`--file`, `--dir`, `--stdin`)

You can run the powertool against local YAML files, directory trees, or piped YAML manifests:

```bash
# Read a single manifest file (supplying a project number for Project)
go run cmd/config-connector/main.go powertools cais -f config/samples/resources/project/project-in-folder/resourcemanager_v1beta1_project.yaml --project-number project-sample-in-folder=123456789012

# Read a directory recursively
go run cmd/config-connector/main.go powertools cais -d config/samples/resources/pubsubsubscription/bigquery-pubsub-subscription

# Read from standard input with explicit offline project-number mapping
cat manifests.yaml | go run cmd/config-connector/main.go powertools cais --stdin --project-number my-project=123456789012
```

### 2. Live Kubernetes Cluster Mode

If no local file, directory, or standard input flag is provided, the tool defaults to **Live Cluster Mode**. It connects to your active Kubernetes cluster (using the default kubeconfig context or `--kubeconfig`) and reads live resources.

In Live Cluster Mode, `Project` (`resourcemanager.cnrm.cloud.google.com`) objects in the cluster automatically supply `status.number` for project-number-keyed CAI asset types without needing `--resolve-gcp`.

```bash
# Get CAI asset names for all KCC resources in a specific namespace in the cluster
go run cmd/config-connector/main.go powertools cais --match-namespace my-namespace

# Get CAI asset name for a specific resource by kind and name
go run cmd/config-connector/main.go powertools cais --match-kind DNSManagedZone --match-name my-zone --match-namespace my-namespace
```

---

## Project-Number Resolution, `PubSubSchema` Revisions, and Non-CAI Kinds

### Project-Number-Keyed Asset Types

Some CAI asset types (including `Service`, `MonitoringDashboard`, `LoggingLogMetric`, project-scoped `LoggingLogSink`, `LoggingLogBucket`, `MonitoringAlertPolicy`, `Project`, and others) require a numeric GCP `<PROJECT_NUMBER>` rather than a string `<PROJECT_ID>`. Folder-, organization-, and billing-account-scoped resources (such as folder/org `LoggingLogSink` and `LoggingLogBucket`) do not require a project number and resolve completely offline.

For project-number-keyed resources, `powertools cais` resolves project numbers in strict precedence order (making zero GCP network calls by default):

1. **Numeric pass-through:** If the manifest already specifies a numeric project number (e.g., `123456789012`), it is used directly.
2. **Explicit static mapping (`--project-number`):** Repeatable `<project-id>=<project-number>` flag entries (for example, `--project-number my-project=123456789012`).
3. **KRM `Project` `status.number` auto-harvest:** Automatically indexes `resourcemanager.cnrm.cloud.google.com/Project` resources present in the full unfiltered input set (even when `--match-*` filters are set) or in the Kubernetes cluster.
4. **Opt-in online GCP lookup (`--resolve-gcp`):** Queries the Cloud Resource Manager API (`projects.get`, cached in memory) using Application Default Credentials or `--oauth2-token`.

If no project number is available for a project-number-keyed resource, `powertools cais` sets `caisURL` to `unknown` and records an actionable message in `error` instead of emitting a non-matching project-ID URL.

### `PubSubSchema` Revision Suffix (`@<revision>`)

Cloud Asset Inventory names `pubsub.googleapis.com/Schema` assets per revision (`//pubsub.googleapis.com/projects/<project-id>/schemas/<schema>@<revision>`). Because Config Connector's `PubSubSchema` status does not store the server-assigned revision ID, offline manifests without an explicit `@<revision>` suffix in `spec.resourceID` (or populated revision status) emit `caisURL: unknown` with an explanatory `error`. Enable `--resolve-gcp` to query the Pub/Sub Schema API for the latest revision ID.

### Kinds With No Cloud Asset Inventory Asset Type

KCC kinds that do not correspond to a Cloud Asset Inventory asset type (such as `BigtableGCPolicy`, `LoggingLogExclusion`, `ServiceIdentity`, and structural sub-resources like `BigQueryDatasetAccess`, `AlloyDBUser`, `ComputeRouterInterface`, and `ComputeRouterNAT`) emit `caisURL: unknown` with an explicit error (`<Kind> has no Cloud Asset Inventory asset type`).

Note: `PrivilegedAccessManagerEntitlement` is supported in Cloud Asset Inventory (`privilegedaccessmanager.googleapis.com/Entitlement`, added October 19, 2026) and emits its canonical CAI asset name directly.

---

## Flags and Filtering

### Target and Filtering Flags

| Flag | Description |
| :--- | :--- |
| `--stdin` | Read YAML manifests from standard input. |
| `-f`, `--file` | Path to a file containing a YAML manifest. |
| `-d`, `--dir` | Path to a directory containing YAML manifests (scanned recursively). |
| `--match-kind` | Filter results to match only the specified Kubernetes Kind (e.g., `StorageBucket`). |
| `--match-name` | Filter results to match only the specified resource Name. |
| `--match-namespace` | Filter results to match only the specified Kubernetes Namespace. |

### Resolution Flags

| Flag | Description |
| :--- | :--- |
| `--project-number` | Map a GCP project ID to its numeric project number in `<project-id>=<project-number>` format (can be repeated). |
| `--resolve-gcp` | Enable online GCP API lookups for project numbers (Cloud Resource Manager) and `PubSubSchema` revisions (Pub/Sub). Disabled by default. |
| `--oauth2-token` | Optional OAuth 2.0 access token used when `--resolve-gcp` is enabled (defaults to Application Default Credentials). |

### Cluster Configuration Flags (Live Cluster Mode)

| Flag | Description |
| :--- | :--- |
| `--kubeconfig` | Path to the kubeconfig file to use for CLI requests. |
| `--as` | Username to impersonate for the operation. |
| `--as-group` | Group(s) to impersonate for the operation (can be repeated). |

### Output Formatting

The tool can output results in multiple formats using the `--format` flag:

| Format | Description |
| :--- | :--- |
| `text` (Default) | A human-readable, tab-separated table. |
| `yaml` or `yml` | Structured YAML array of CAIS identity results. |
| `json` | Structured JSON array of CAIS identity results. |

Example command requesting JSON output:
```bash
go run cmd/config-connector/main.go powertools cais -f config/samples/resources/project/project-in-folder/resourcemanager_v1beta1_project.yaml --project-number project-sample-in-folder=123456789012 --format json
```

---

## Structured Output

The output includes metadata about the resource and the calculated CAI asset name:

```yaml
- caisURL: //storage.googleapis.com/my-bucket
  group: storage.cnrm.cloud.google.com
  kind: StorageBucket
  name: my-bucket
  namespace: test-namespace
  version: v1beta1
```

If a resource cannot be mapped (for example, it has no CAI asset type, is not yet supported, or requires an unavailable project number or schema revision), `caisURL` is `unknown` and the `error` field describes the reason.

> **Note:** As this is an experimental powertool, the structured output format and schema are subject to change as we continue its development.
