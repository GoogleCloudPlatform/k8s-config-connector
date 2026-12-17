# HTTP Lifecycle Report: `livestreamclip-maximal`

- **Primary Resource:** `LiveStreamClip` (`livestream.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `livestreamclip-maximal-${uniqueId}`
- **Source Log:** `_http.log` (42 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:85a2023bdaab13ed`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `StorageBucket` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/clips/`<br>`livestreamclip-maximal-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/`<br>`clips`<br>`?clipId=livestreamclip-maximal-${uniqueId}` | LRO: create -> done (#6)<br>Created resource |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/clips/`<br>`livestreamclip-maximal-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/clips/`<br>`livestreamclip-maximal-${uniqueId}` | LRO: delete -> done (#9)<br>Deleted resource |
| 12 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmanifest.m3u8`<br>`?generation=1797444682764902` | Deleted resource |
| 13 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000013.m4s`<br>`?generation=1797444682848108` | Deleted resource |
| 14 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000004.m4s`<br>`?generation=1797444682837308` | Deleted resource |
| 15 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000008.m4s`<br>`?generation=1797444682846901` | Deleted resource |
| 16 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000014.m4s`<br>`?generation=1797444682843344` | Deleted resource |
| 17 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000006.m4s`<br>`?generation=1797444682857848` | Deleted resource |
| 18 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000015.m4s`<br>`?generation=1797444682857052` | Deleted resource |
| 19 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000016.m4s`<br>`?generation=1797444682856690` | Deleted resource |
| 20 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000003.m4s`<br>`?generation=1797444682833329` | Deleted resource |
| 21 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000007.m4s`<br>`?generation=1797444682837823` | Deleted resource |
| 22 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000017.m4s`<br>`?generation=1797444682842469` | Deleted resource |
| 23 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000005.m4s`<br>`?generation=1797444682856735` | Deleted resource |
| 24 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000018.m4s`<br>`?generation=1797444682854480` | Deleted resource |
| 25 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2Findex-1.m3u8`<br>`?generation=1797444682767084` | Deleted resource |
| 26 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-initialization_segment_0000000000.m4s`<br>`?generation=1797444682858188` | Deleted resource |
| 27 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000003.m4s`<br>`?generation=1797444682861702` | Deleted resource |
| 28 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000004.m4s`<br>`?generation=1797444682845760` | Deleted resource |
| 29 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000006.m4s`<br>`?generation=1797444682852269` | Deleted resource |
| 30 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000007.m4s`<br>`?generation=1797444682835394` | Deleted resource |
| 31 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000005.m4s`<br>`?generation=1797444682845416` | Deleted resource |
| 32 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000008.m4s`<br>`?generation=1797444682846176` | Deleted resource |
| 33 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000013.m4s`<br>`?generation=1797444682832965` | Deleted resource |
| 34 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000014.m4s`<br>`?generation=1797444682834521` | Deleted resource |
| 35 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000015.m4s`<br>`?generation=1797444682839872` | Deleted resource |
| 36 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000016.m4s`<br>`?generation=1797444682856838` | Deleted resource |
| 37 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000018.m4s`<br>`?generation=1797444682845172` | Deleted resource |
| 38 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-initialization_segment_0000000000.m4s`<br>`?generation=1797444682845169` | Deleted resource |
| 39 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000017.m4s`<br>`?generation=1797444682861210` | Deleted resource |
| 40 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-max-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2Findex-1.m3u8`<br>`?generation=1797444682746861` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_livestreamclip-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
