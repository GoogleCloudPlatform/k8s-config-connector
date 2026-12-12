# HTTP Lifecycle Report: `oidcworkloadidentitypoolprovider`

- **Primary Resource:** `IAMWorkloadIdentityPoolProvider` (`iam.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `iamwipp-${uniqueId}`
- **Source Log:** `_http.log` (17 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:af4c0a65f84813bc`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.oidc.allowedAudiences` | **from:** `["sample-audience"]`<br>**to:** `["sample-audience", "new-sample-audience"]` | Yes (#9 `PATCH`, #12 `PATCH`) | Yes |
| `spec.oidc.issuerUri` | **from:** `"https://example.com/"`<br>**to:** `"https://new-example.com/"` | Yes (#9 `PATCH`, #12 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMWorkloadIdentityPool` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/`<br>`providers`<br>`?workloadIdentityPoolProviderId=iamwipp-${uniqueId}` | LRO: create -> done (#7)<br>Created resource |
| 8 | `CREATE` | `GET` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 9 | `UPDATE` | `PATCH` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | LRO: update -> done (#10)<br>updateMask: oidc.allowedAudiences, oidc.issuerUri |
| 11 | `UPDATE` | `GET` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 12 | `UPDATE` | `PATCH` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | LRO: update -> done (#13)<br>updateMask: oidc.allowedAudiences, oidc.issuerUri |
| 14 | `UPDATE` | `GET` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 15 | `DELETE` | `DELETE` `200` | `.../locations/global/workloadIdentityPools/iamwip-${uniqueId}/providers/`<br>`iamwipp-${uniqueId}` | LRO: delete -> pending (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent across 2 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_oidcworkloadidentitypoolprovider.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
