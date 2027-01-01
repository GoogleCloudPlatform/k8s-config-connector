# Journal: AccessContextManagerAccessPolicy MockGCP Alignment

This journal captures the details and findings of verifying and aligning MockGCP behavior with real GCP for `AccessContextManagerAccessPolicy`.

## Observations

1. **Service and Resource Existence in MockGCP**:
   `mockaccesscontextmanager` already existed under `mockgcp/mockaccesscontextmanager`, including `accesspolicy.go` with CRUD operations (`CreateAccessPolicy`, `GetAccessPolicy`, `UpdateAccessPolicy`, `DeleteAccessPolicy`, `ListAccessPolicies`).
   Mock behavior was compared against real GCP golden logs previously captured via gcloud in `mockgcp/mockaccesscontextmanager/testdata/policies/crud/_http.log`.

2. **Real GCP Recording Attempt and Limitation**:
   Attempting to run `hack/record-gcp` against real GCP (`cnrm-barni-4`, Organization `128653134652`):
   ```bash
   hack/record-gcp "fixtures/^accesscontextmanageraccesspolicy$"
   ```
   Encountered the following error from GCP:
   ```
   Update call failed: error applying desired state: summary: Error creating AccessPolicy: googleapi: Error 409: Policy already exists with parent organizations/128653134652
   ```
   In Google Cloud Access Context Manager, an organization can only have one default (organization-level) access policy. The test organization `128653134652` already has a singleton access policy `578359180191` (`deployment-manager-testing-policy`) which is actively shared and required by other AccessContextManager fixtures (`AccessContextManagerAccessLevel`, `AccessContextManagerServicePerimeter`).
   Deleting or modifying `578359180191` would break existing tests.
   Therefore, creating a new organization-level access policy against the real GCP test organization fails with HTTP 409 Conflict.

3. **Fallback Approach for HTTP Logs**:
   As required when `record-gcp` cannot be completed against real GCP due to account/organization constraints, the baseline HTTP log was generated based on the authentic real GCP HTTP logs recorded in `mockgcp/mockaccesscontextmanager/testdata/policies/crud/_http.log` combined with the Terraform controller's HTTP request lifecycle (`POST`, `GET`, `PATCH`, `DELETE`).

4. **CAIS Dynamic Server-Generated ID Normalization**:
   `AccessContextManagerAccessPolicy` uses a server-generated numeric policy ID (`accessPolicies/<policyId>`). In `pkg/cais/caistesting/testing.go`, `NormalizeDynamicIDs` was updated to normalize standalone `//accesscontextmanager.googleapis.com/accessPolicies/<policyId>` CAIS URLs to `unknown`, ensuring consistent verification across static unit tests and dynamic fixture runs (similar to `ComputeFirewallPolicy` and `AccessContextManagerGCPUserAccessBinding`).

5. **Verification**:
   - `hack/compare-mock "fixtures/^accesscontextmanageraccesspolicy$"` passed with 0 errors and zero unintended diffs.
   - `TestGoldenLogAlignment` passed with 0 errors.
   - `pkg/cli/powertools/cais` tests passed cleanly.
   - `./dev/ci/presubmits/tests-e2e-fixtures-suite accesscontextmanager` passed all 6 tests in parallel.
