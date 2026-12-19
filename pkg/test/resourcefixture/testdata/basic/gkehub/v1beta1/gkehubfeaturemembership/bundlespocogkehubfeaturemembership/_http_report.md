# HTTP Lifecycle Report: `bundlespocogkehubfeaturemembership`

- **Primary Resource:** `GKEHubFeatureMembership` (`gkehub.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `gkehubfeaturemembership-bundles-poco-${uniqueId}`
- **Source Log:** `_http.log` (52 total HTTP entries, 32 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:bb29dbb280fa1e68`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.policycontroller.`<br>`.policyControllerHubConfig.`<br>`.policyContent.bundles.`<br>`.cis-k8s-v1.5.1.`<br>`.exemptedNamespaces` | **from:** `["test-ns-1"]`<br>**to:** `["test-ns-1", "test-ns-2"]` | Yes (#39 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ContainerCluster` | 9 | `CREATE`, `DELETE` |
| `GKEHubFeature` | 2 | `CREATE` |
| `Project` | 1 | `CREATE` |
| `Service` | 20 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `/v1/projects/example-project-01/`<br>`billingInfo` | Pre-create read |
| 27 | `CREATE` | `GET` `200` | `.../zones/us-west1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-create read |
| 29 | `CREATE` | `GET` `200` | `.../zones/us-west1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-create read |
| 31 | `CREATE` | `GET` `404` | `.../locations/us-west1/memberships/`<br>`${membershipID}` | Pre-create existence check |
| 32 | `CREATE` | `POST` `200` | `.../locations/us-west1/memberships`<br>`?membershipId=${membershipID}` | LRO: create -> done (#33)<br>Created resource |
| 34 | `CREATE` | `GET` `200` | `.../locations/us-west1/memberships/`<br>`${membershipID}` | Post-create read (matches `create.yaml`) |
| 36 | `CREATE` | `PATCH` `200` | `.../locations/global/features/`<br>`policycontroller` | LRO: update -> done (#37)<br>Composite create follow-up (updateMask: membershipSpecs) |
| 38 | `UPDATE` | `GET` `200` | `.../locations/global/features/`<br>`policycontroller`<br>`?returnPartialSuccess=true` | Pre-update read |
| 39 | `UPDATE` | `PATCH` `200` | `.../locations/global/features/`<br>`policycontroller` | LRO: update -> done (#40)<br>updateMask: membershipSpecs |
| 41 | `DELETE` | `GET` `200` | `.../locations/global/features/`<br>`policycontroller`<br>`?returnPartialSuccess=true` | Pre-delete read |
| 42 | `DELETE` | `PATCH` `200` | `.../locations/global/features/`<br>`policycontroller` | LRO: update -> done (#43)<br>Teardown (`PATCH`) |
| 44 | `DELETE` | `GET` `200` | `.../locations/us-west1/memberships/`<br>`${membershipID}` | Pre-delete read |
| 45 | `DELETE` | `DELETE` `200` | `.../locations/us-west1/memberships/`<br>`${membershipID}` | LRO: delete -> done (#46)<br>Deleted resource |
| 47 | `DELETE` | `GET` `404` | `.../locations/us-west1/memberships/`<br>`${membershipID}` | Post-delete 404 confirmation |
| 49 | `DELETE` | `GET` `200` | `.../zones/us-west1-a/instanceGroupManagers/`<br>`gke-containercluster-abcdef-normalized-grp` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bundlespocogkehubfeaturemembership.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
