# Cloud Tasks Journal

### 2026-06-01 MockGCP CreateQueue Custom Values Support
- **Context**: Implementing the direct controller E2E fixtures for `TasksQueue` (Issue #8911).
- **Problem**: When testing `tasksqueue-maximal` against MockGCP, the mock implementation of `CreateQueue` was completely overwriting any incoming `RateLimits` and `RetryConfig` with hardcoded default values, which caused immediate drift and reconciliation loops.
- **Solution**: Refactored `mockgcp/mockcloudtasks/queue.go`'s `CreateQueue` to check for the presence of individual subfields of `RateLimits` and `RetryConfig` (such as `MaxBurstSize`, `MaxAttempts`, etc.) and only apply the default values if those subfields are unconfigured/omitted (set to zero or nil).
- **Impact**: E2E test fixtures can now reliably configure custom values on creation of TasksQueue without incurring artificial drift against MockGCP, matches real GCP behavior where supplied parameters are respected.

### 2026-12-08 TasksCMEKConfig Prepopulation
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, identity, and judgement queue for `TasksCMEKConfig` (Issue #17315).
- **Details**: Cloud Tasks v2 CMEK configuration is defined in `google/cloud/tasks/v2/cmek_config.proto`. Overwrote `google/cloud/tasks/v2` protos via `mockgcp/apis` using `generate-proto.sh` and wired `kccProtoOverrides`. Added `TasksCMEKConfig` to `apis/cloudtasks/generate.sh`, `dev/tasks/build-release-bundle` (`BLOCKED_KINDS`), and registered URL template ignore in `pkg/gcpurls/registry_test.go`. Initialized `apis/cloudtasks/judgement_queue.yaml` for Step 1b triage.

