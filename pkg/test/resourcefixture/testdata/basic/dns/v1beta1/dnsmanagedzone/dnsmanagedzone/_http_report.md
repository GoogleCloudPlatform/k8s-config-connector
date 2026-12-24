# HTTP Lifecycle Report: `dnsmanagedzone`

- **Primary Resource:** `DNSManagedZone` (`dns.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dnsmanagedzone-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 1 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9ec63e0f045e3ac0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Example DNS zone"`<br>**to:** `"Example updated DNS zone"` | Yes (#5 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../managedZones/`<br>`dnsmanagedzone-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../managedZones` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../managedZones/`<br>`dnsmanagedzone-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PUT` `200` | `.../managedZones/`<br>`dnsmanagedzone-${uniqueId}` | LRO: update -> pending (sync)<br>Updated resource (`PUT`) |
| 6 | `UPDATE` | `GET` `200` | `.../managedZones/`<br>`dnsmanagedzone-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 7 | `DELETE` | `DELETE` `200` | `.../managedZones/`<br>`dnsmanagedzone-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dnsmanagedzone.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
