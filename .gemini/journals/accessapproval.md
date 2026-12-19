### [2026-12-19] AccessApprovalSetting Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `AccessApprovalSetting` (Issue #19287).
- **Proto Source**: `google.cloud.accessapproval.v1.AccessApprovalSettings` from `google/cloud/accessapproval/v1/accessapproval.proto`.
- **Service Prefix**: Moved `accessapproval` from `service-prefix-pending.yaml` to `service-prefixes.yaml` with `servicePrefix: AccessApproval` and `protoPackages: - google.cloud.accessapproval.v1`.
- **Identity & Patterns**: The proto declares multi-resource patterns across `projects`, `folders`, and `organizations` (`projects/{project}/accessApprovalSettings`, `folders/{folder}/accessApprovalSettings`, `organizations/{organization}/accessApprovalSettings`). `generate-identity` automatically bound `projects/{project}/accessApprovalSettings` with `ProjectRef`. Open items captured in `apis/accessapproval/judgement_queue.yaml` for Step 1b triage.

### [2026-12-19] AccessApprovalSetting Greenfield Step 1b (Judgement Queue Triage & Finalize Types)
- **Multi-Parent Hierarchy**: `AccessApprovalSetting` supports projects, folders, and organizations (`projects/{project}/accessApprovalSettings`, `folders/{folder}/accessApprovalSettings`, `organizations/{organization}/accessApprovalSettings`). Modeled `ProjectRef` (*refsv1beta1.ProjectRef), `FolderRef` (*refsv1beta1.FolderRef), and `OrganizationRef` (*refsv1beta1.OrganizationRef) as optional parent reference fields on `AccessApprovalSettingSpec` with CEL validation: `(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) <= 1`.
- **References**: `active_key_version` references a KMS CryptoKeyVersion resource; modeled as `ActiveKeyVersionRef` (*kmsrefs.KMSCryptoKeyVersionRef) on `AccessApprovalSettingSpec`.
- **Identity**: Regenerated `accessapprovalsetting_identity.generated.go` via `./generate.sh` to produce multi-parent identity supporting project, folder, and organization scopes.
- **Docs Link**: Updated `+kcc:source:resource-docs` to `https://cloud.google.com/access-approval/docs/reference/rest/v1/AccessApprovalSettings`.
- **Judgement Queue**: Triaged and resolved all three entries (`untriaged-bulk-generation`, `identity-multi-pattern`, `verify-resource-docs-link`) as `resolved`/`edited` in `apis/accessapproval/judgement_queue.yaml`.

