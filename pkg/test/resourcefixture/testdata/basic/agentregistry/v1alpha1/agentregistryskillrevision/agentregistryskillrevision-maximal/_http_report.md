# HTTP Lifecycle Report: `agentregistryskillrevision-maximal`

- **Primary Resource:** `AgentRegistrySkillRevision` (`agentregistry.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `agentregistryskillrevision-maximal-${uniqueId}`
- **Source Log:** `_http.log` (12 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0625e4e25f0531ab`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AgentRegistrySkill` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/global/skills/private-agentregistryskill-max-${uniqueId}/revisions/`<br>`agentregistryskillrevision-maximal-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../locations/global/skills/private-agentregistryskill-max-${uniqueId}/`<br>`revisions`<br>`?skillRevisionId=agentregistryskillrevision-maximal-${uniqueId}` | LRO: create -> done (#6)<br>Created resource |
| 7 | `DELETE` | `GET` `200` | `.../locations/global/skills/private-agentregistryskill-max-${uniqueId}/revisions/`<br>`agentregistryskillrevision-maximal-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/global/skills/private-agentregistryskill-max-${uniqueId}/revisions/`<br>`agentregistryskillrevision-maximal-${uniqueId}` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_agentregistryskillrevision-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
