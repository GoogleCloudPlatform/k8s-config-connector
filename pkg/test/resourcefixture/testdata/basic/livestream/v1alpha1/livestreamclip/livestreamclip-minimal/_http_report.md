# HTTP Lifecycle Report: `livestreamclip-minimal`

- **Primary Resource:** `LiveStreamClip` (`livestream.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `livestreamclip-minimal-${uniqueId}`
- **Source Log:** `_http.log` (30 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:baffb70036050752`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `StorageBucket` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/clips/`<br>`livestreamclip-minimal-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/`<br>`clips`<br>`?clipId=livestreamclip-minimal-${uniqueId}` | LRO: create -> done (#6)<br>Created resource |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/clips/`<br>`livestreamclip-minimal-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-east1/channels/kcc-e2e-clip-channel/clips/`<br>`livestreamclip-minimal-${uniqueId}` | LRO: delete -> done (#9)<br>Deleted resource |
| 12 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000003.m4s`<br>`?generation=1797444585703328` | Deleted resource |
| 13 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000006.m4s`<br>`?generation=1797444585712294` | Deleted resource |
| 14 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000004.m4s`<br>`?generation=1797444585706511` | Deleted resource |
| 15 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000005.m4s`<br>`?generation=1797444585706044` | Deleted resource |
| 16 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-initialization_segment_0000000000.m4s`<br>`?generation=1797444585717685` | Deleted resource |
| 17 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000003.m4s`<br>`?generation=1797444585714649` | Deleted resource |
| 18 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmanifest.m3u8`<br>`?generation=1797444585593525` | Deleted resource |
| 19 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2Findex-1.m3u8`<br>`?generation=1797444585615999` | Deleted resource |
| 20 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000007.m4s`<br>`?generation=1797444585737703` | Deleted resource |
| 21 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-audio%2F20261216T173930Z%2Fsegment-0000000008.m4s`<br>`?generation=1797444585699570` | Deleted resource |
| 22 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000004.m4s`<br>`?generation=1797444585689143` | Deleted resource |
| 23 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000005.m4s`<br>`?generation=1797444585697622` | Deleted resource |
| 24 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000006.m4s`<br>`?generation=1797444585689979` | Deleted resource |
| 25 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000007.m4s`<br>`?generation=1797444585698699` | Deleted resource |
| 26 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-initialization_segment_0000000000.m4s`<br>`?generation=1797444585701755` | Deleted resource |
| 27 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2F20261216T173930Z%2Fsegment-0000000008.m4s`<br>`?generation=1797444585709658` | Deleted resource |
| 28 | `DELETE` | `DELETE` `204` | `/storage/v1/b/livestreamclip-min-${uniqueId}/o/`<br>`clip-output%2Fmux-video%2Findex-1.m3u8`<br>`?generation=1797444585604482` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_livestreamclip-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
