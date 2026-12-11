# HTTP Lifecycle Report: `gkehubmembershipbinding-maximal`

- **Primary Resource:** `GKEHubMembershipBinding` (`gkehub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `gkehubmembershipbinding-${uniqueId}`
- **Source Log:** `_http.log` (36 total HTTP entries, 24 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e51566b26f01b618`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"prod"` | Yes (#20 `PATCH`) | Yes |
| `spec.labels.updated` | **from:** *(unset)*<br>**to:** `"true"` | Yes (#20 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ContainerCluster` | 9 | `CREATE`, `DELETE` |
| `GKEHubMembership` | 8 | `CREATE`, `DELETE` |
| `GKEHubScope` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-create read |
| 7 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-create read |
| 16 | `CREATE` | `GET` `404` | `.../locations/global/memberships/${membershipID}/bindings/`<br>`gkehubmembershipbinding-${uniqueId}` | Pre-create existence check |
| 17 | `CREATE` | `POST` `200` | `.../locations/global/memberships/${membershipID}/`<br>`bindings`<br>`?membershipBindingId=gkehubmembershipbinding-${uniqueId}` | LRO: create -> done (#18)<br>Created resource |
| 19 | `CREATE` | `GET` `200` | `.../locations/global/memberships/${membershipID}/bindings/`<br>`gkehubmembershipbinding-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 20 | `UPDATE` | `PATCH` `200` | `.../locations/global/memberships/${membershipID}/bindings/`<br>`gkehubmembershipbinding-${uniqueId}` | LRO: update -> done (#21)<br>updateMask: labels |
| 22 | `UPDATE` | `GET` `200` | `.../locations/global/memberships/${membershipID}/bindings/`<br>`gkehubmembershipbinding-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 23 | `DELETE` | `DELETE` `200` | `.../locations/global/memberships/${membershipID}/bindings/`<br>`gkehubmembershipbinding-${uniqueId}` | LRO: delete -> done (#24)<br>Deleted resource |
| 33 | `DELETE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_gkehubmembershipbinding-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
