### [2026-06-29] Video Stitcher Proto Package Naming Difference
- **Context**: Implementing the initial direct types and IdentityV2 for `VideoStitcherCdnKey` (videostitcher.cnrm.cloud.google.com/v1alpha1).
- **Problem**: Passing `--service google.cloud.videostitcher.v1` to `generate-types` failed because the actual Google Cloud protobuf package is named `google.cloud.video.stitcher.v1` (with separate `.video.` and `.stitcher` package levels).
- **Solution**: Set the `--service` flag to `google.cloud.video.stitcher.v1` in `generate.sh` while keeping the service directory named `videostitcher` and group `videostitcher.cnrm.cloud.google.com`.
- **Impact**: Future developers/agents working on subsequent VideoStitcher resources can use the same `generate.sh` setup with `--service google.cloud.video.stitcher.v1` to successfully generate new resource types.

### [2026-11-29] VideoStitcherVODConfig Judgement Queue Triage
- **Context**: Triaged `judgement_queue.yaml` for `VideoStitcherVODConfig`.
- **Learnings**:
  - `VideoStitcherVODConfig` uses `CreateVodConfigRequest`, which explicitly specifies `vod_config_id` (`string vod_config_id = 2 [(google.api.field_behavior) = REQUIRED]`). Even though the proto resource definition marks `name` as `OUTPUT_ONLY`, the resource ID is client-specified rather than server-generated.
  - The resource uses regional project parent format `projects/{project}/locations/{location}/vodConfigs/{vod_config}`. Per `go/kcc-oneparent`, replaced `ProjectRef` and `Location` with inlined `*parent.ProjectAndLocationRef`.
  - Added REST reference and service docs URLs (`https://cloud.google.com/video-stitcher/docs/reference/rest/v1/projects.locations.vodConfigs` and `https://cloud.google.com/video-stitcher/docs/reference/rest`).

### [2026-11-29] VideoStitcherSlate Judgement Queue Triage
- **Context**: Greenfield Step 1b triage for `VideoStitcherSlate` (`videostitcher.cnrm.cloud.google.com/v1alpha1`).
- **Hierarchy & Parent**: `VideoStitcherSlate` follows the regional project pattern `projects/{project}/locations/{location}/slates/{slate}`. Replaced separate `projectRef` and `location` fields on `VideoStitcherSlateSpec` with inlined `*parent.ProjectAndLocationRef`.
- **Identity**: `CreateSlateRequest` requires `slate_id` as the client-specified identifier; `VideoStitcherSlateIdentity` implements `identity.IdentityV2` using `gcpurls.Template`.
- **Documentation**: Service docs set to `https://cloud.google.com/video-stitcher/docs` and resource REST docs set to `https://cloud.google.com/video-stitcher/docs/reference/rest/v1/projects.locations.slates`.
- **Fields & Structs**: `Slate_GamSlate` contains `networkCode` (required) and observed `gamSlateID`. `uri` is the media source URI. No other references or omittable fields required modification.

### [2026-11-29] VideoStitcherLiveConfig Controller & Fixtures Implementation
- **Context**: Greenfield Step 2 implementation for `VideoStitcherLiveConfig` (direct controller, fuzzer, and minimal/maximal fixtures).
- **Learnings**:
  - `VideoStitcherLiveConfig` uses gRPC only (`NewVideoStitcherClient` with `m.config.GRPCClientOptions()`) because the Google Cloud Go client library `cloud.google.com/go/video/stitcher/apiv1` does not export a REST client.
  - In `AdapterForObject`, reference normalization (`common.NormalizeGreenfieldReferences`) must be performed before resolving identity (`obj.GetIdentity`).
  - VideoStitcher API is not enabled by default in test projects (`cnrm-barni-4`) and the test service account does not possess `servicemanagement.services.bind` / `serviceusage.services.enable` permissions to enable it dynamically. Live recording against real GCP produces `SERVICE_DISABLED` (permission denied), matching `VideoStitcherCDNKey` where MockGCP implementation in Step 3 provides the mock layer and golden files.

