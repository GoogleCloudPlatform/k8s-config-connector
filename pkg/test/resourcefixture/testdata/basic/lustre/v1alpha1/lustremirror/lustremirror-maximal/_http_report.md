# HTTP Lifecycle Report: `lustremirror-maximal`

- **Primary Resource:** `LustreMirror` (`lustre.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `lustremirror-maximal-${uniqueId}`
- **Source Log:** `_http.log` (31 total HTTP entries, 22 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:76492345a9decfdd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.deletedFilesRetained` | **from:** `false`<br>**to:** `true` | Yes (#16 `PATCH`) | Yes |
| `spec.description` | **from:** `"Maximal initial description"`<br>**to:** `"Maximal updated description"` | Yes (#16 `PATCH`) | Yes |
| `metadata.labels.team` | **from:** `"alpha"`<br>**to:** `"beta"` | Yes (#16 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 1 | `CREATE` |
| `LustreInstance` | 7 | `CREATE`, `DELETE` |
| `StorageBucket` | 14 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 12 | `CREATE` | `GET` `404` | `.../locations/us-east4-b/instances/lustreinstance-dep-${uniqueId}/mirrors/`<br>`lustremirror-maximal-${uniqueId}` | Pre-create existence check |
| 13 | `CREATE` | `POST` `200` | `.../locations/us-east4-b/instances/lustreinstance-dep-${uniqueId}/`<br>`mirrors`<br>`?mirrorId=lustremirror-maximal-${uniqueId}` | LRO: create -> done (#14)<br>Created resource |
| 15 | `CREATE` | `GET` `200` | `.../locations/us-east4-b/instances/lustreinstance-dep-${uniqueId}/mirrors/`<br>`lustremirror-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 16 | `UPDATE` | `PATCH` `200` | `.../locations/us-east4-b/instances/lustreinstance-dep-${uniqueId}/mirrors/`<br>`lustremirror-maximal-${uniqueId}` | LRO: update -> done (#17)<br>updateMask: deletedFilesRetained, description, labels |
| 18 | `UPDATE` | `GET` `200` | `.../locations/us-east4-b/instances/lustreinstance-dep-${uniqueId}/mirrors/`<br>`lustremirror-maximal-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 19 | `DELETE` | `DELETE` `200` | `.../locations/us-east4-b/instances/lustreinstance-dep-${uniqueId}/mirrors/`<br>`lustremirror-maximal-${uniqueId}` | LRO: delete -> done (#22)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_lustremirror-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
