# HTTP Lifecycle Report: `computeinstancesetting-maximal`

- **Primary Resource:** `ComputeInstanceSetting` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computeinstancesetting-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2f44cb668aa36988`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.metadata.items.managed-by` | **from:** `"cnrm"`<br>**to:** `"cnrm-updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.metadata.items.stage` | **from:** *(unset)*<br>**to:** `"test"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../zones/us-central1-b/`<br>`instanceSettings` | Pre-create read |
| 2 | `CREATE` | `PATCH` `200` | `.../zones/us-central1-b/`<br>`instanceSettings` | LRO: update -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../zones/us-central1-b/`<br>`instanceSettings` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PATCH` `200` | `.../zones/us-central1-b/`<br>`instanceSettings` | LRO: update -> done (#6)<br>updateMask: metadata.items.managed-by, metadata.items.stage |
| 7 | `UPDATE` | `GET` `200` | `.../zones/us-central1-b/`<br>`instanceSettings` | Post-update read (matches `update.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computeinstancesetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
