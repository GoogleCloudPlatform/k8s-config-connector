# HTTP Lifecycle Report: `awsworkloadidentitypoolprovider`

- **Primary Resource:** `IAMWorkloadIdentityPoolProvider` (`iam.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `iamwipp-${uniqueId}`
- **Source Log:** `_http.log` (23 total HTTP entries, 15 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:3e5c80a29df73253`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.attributeCondition` | **from:** `"true"`<br>**to:** `"false"` | Yes (#18 `PATCH`) | Yes |
| `spec.attributeMapping.google.`<br>`.subject` | **from:** `"true"`<br>**to:** `"false"` | Yes (#18 `PATCH`) | Yes |
| `spec.aws.accountId` | **from:** `"999999999999"`<br>**to:** `"555555555555"` | Yes (#18 `PATCH`) | Yes |
| `spec.aws.stsUri` | **from:** `["https://sts.amazonaws.com/sample-sts"]`<br>**to:** `["https://sts.amazonaws.com/new-sample-sts"]` | Yes (#18 `PATCH`) | Yes |
| `spec.description` | **from:** `"A sample workload identity pool provider using aws"`<br>**to:** `"An updated sample workload identity pool provider using aws"` | Yes (#18 `PATCH`) | Yes |
| `spec.disabled` | **from:** `false`<br>**to:** `true` | Yes (#18 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"sample-provider"`<br>**to:** `"updated-sample-provider"` | Yes (#18 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMWorkloadIdentityPool` | 15 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 14 | `CREATE` | `GET` `404` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Pre-create existence check |
| 15 | `CREATE` | `POST` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/`<br>`providers`<br>`?workloadIdentityPoolProviderId=iamwipp-${uniqueId}` | LRO: create -> done (#16)<br>Created resource |
| 17 | `CREATE` | `GET` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 18 | `UPDATE` | `PATCH` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | LRO: update -> done (#19)<br>updateMask: attributeCondition, attributeMapping, aws.accountId, aws.stsUri, description, disabled, displayName |
| 20 | `UPDATE` | `GET` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 21 | `DELETE` | `DELETE` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | LRO: delete -> pending (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 7/7 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_awsworkloadidentitypoolprovider.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
