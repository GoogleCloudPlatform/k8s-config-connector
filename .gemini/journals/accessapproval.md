### [2026-12-19] AccessApprovalSetting Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `AccessApprovalSetting` (Issue #19287).
- **Proto Source**: `google.cloud.accessapproval.v1.AccessApprovalSettings` from `google/cloud/accessapproval/v1/accessapproval.proto`.
- **Service Prefix**: Moved `accessapproval` from `service-prefix-pending.yaml` to `service-prefixes.yaml` with `servicePrefix: AccessApproval` and `protoPackages: - google.cloud.accessapproval.v1`.
- **Identity & Patterns**: The proto declares multi-resource patterns across `projects`, `folders`, and `organizations` (`projects/{project}/accessApprovalSettings`, `folders/{folder}/accessApprovalSettings`, `organizations/{organization}/accessApprovalSettings`). `generate-identity` automatically bound `projects/{project}/accessApprovalSettings` with `ProjectRef`. Open items captured in `apis/accessapproval/judgement_queue.yaml` for Step 1b triage.
