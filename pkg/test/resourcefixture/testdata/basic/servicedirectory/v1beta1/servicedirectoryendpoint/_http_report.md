# HTTP Lifecycle Report: `servicedirectoryendpoint`

- **Primary Resource:** `ServiceDirectoryEndpoint` (`servicedirectory.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `servicedirectoryendpoint-${uniqueId}`
- **Source Log:** `_http.log` (32 total HTTP entries, 25 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:368a58d5b103bf0f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.port` | **from:** `443`<br>**to:** `80` | Yes (#20 `PATCH`) | Yes |
| `metadata.labels.label-two` | **from:** *(unset)*<br>**to:** `"value-two"` | Yes (#20 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeAddress` | 13 | `CREATE`, `UPDATE`, `DELETE` |
| `ComputeNetwork` | 1 | `CREATE` |
| `ServiceDirectoryNamespace` | 6 | `CREATE`, `DELETE` |
| `ServiceDirectoryService` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 16 | `CREATE` | `GET` `404` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/endpoints/`<br>`servicedirectoryendpoint-${uniqueId}` | Pre-create existence check |
| 17 | `CREATE` | `POST` `200` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/`<br>`endpoints`<br>`?endpointId=servicedirectoryendpoint-${uniqueId}` | Created resource |
| 19 | `UPDATE` | `GET` `200` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/endpoints/`<br>`servicedirectoryendpoint-${uniqueId}` | Pre-update read |
| 20 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/endpoints/`<br>`servicedirectoryendpoint-${uniqueId}` | updateMask: metadata, port |
| 22 | `DELETE` | `GET` `200` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/endpoints/`<br>`servicedirectoryendpoint-${uniqueId}` | Pre-delete read |
| 24 | `DELETE` | `GET` `200` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/endpoints/`<br>`servicedirectoryendpoint-${uniqueId}` | Pre-delete read |
| 25 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/namespaces/servicedirectorynamespace-${uniqueId}/services/servicedirectoryservice-${uniqueId}/endpoints/`<br>`servicedirectoryendpoint-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_servicedirectoryendpoint.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
