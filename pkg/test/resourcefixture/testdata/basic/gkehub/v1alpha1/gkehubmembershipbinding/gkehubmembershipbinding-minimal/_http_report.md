# HTTP Lifecycle Report: `gkehubmembershipbinding-minimal`

- **Primary Resource:** `GKEHubMembershipBinding` (`gkehub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `gkehubmembershipbinding-${uniqueId}`
- **Source Log:** `_http.log` (33 total HTTP entries, 24 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:96c950f4a78b1a97`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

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
| 20 | `DELETE` | `DELETE` `200` | `.../locations/global/memberships/${membershipID}/bindings/`<br>`gkehubmembershipbinding-${uniqueId}` | LRO: delete -> done (#21)<br>Deleted resource |
| 30 | `DELETE` | `GET` `200` | `.../zones/us-central1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_gkehubmembershipbinding-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
