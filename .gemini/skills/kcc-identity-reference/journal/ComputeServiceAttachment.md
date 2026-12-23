# ComputeServiceAttachment Identity and Reference Journal

## Observations & Learnings

- **Regional Resource URL Pattern:** `ComputeServiceAttachment` is a regional resource under Compute Engine. Its URL pattern follows `projects/{project}/regions/{region}/serviceAttachments/{serviceAttachment}`, matching CAI and Discovery metadata.
- **Spec Location Field:** The CRD defines `spec.location` as the region string (e.g. `us-west1`), which maps to `{region}` in the identity URL template.
- **SelfLink & Ready Cross-Check:** For backward compatibility with the legacy DCL controller where `status.externalRef` is absent, `Normalize` uses `refs.NormalizeWithFallback`. It checks readiness via `isResourceReady` and extracts identity from `status.selfLink` (trimmed via `apirefs.TrimComputeURIPrefix`), falling back to spec-based identity when ready. `GetIdentity` cross-checks against `status.selfLink` to detect drift.
- **DeepCopy Generation:** Generated deepcopy methods for `ComputeServiceAttachmentRef` via controller-gen in `apis/compute/v1beta1/zz_generated.deepcopy.go`.
- **Golden Identity Fixtures:** Updated `_identities.yaml` in `computeserviceattachment` and dependent fixtures (`apigeeendpointattachment-basic`, `regionalcomputeforwardingrulepsc-direct`, `privateserviceconnectioncomputeregionnetworkendpointgroup`) to replace `caisURL: unknown` with the canonical CAIS URL.
