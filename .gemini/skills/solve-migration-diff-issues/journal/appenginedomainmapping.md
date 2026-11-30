# Migration Journal: AppEngineDomainMapping

## Summary
Validation of the direct migration takeover for `AppEngineDomainMapping` (`appengine.cnrm.cloud.google.com/v1alpha1`) based on test fixture `pkg/test/resourcefixture/testdata/basic/appengine/v1alpha1/appenginedomainmapping/appenginedomainmappingautogen`.

## Real GCP Recording Attempt
- **Command Run:**
  ```bash
  ./hack/record-gcp "TestMigrationToDirect/fixtures/appenginedomainmappingautogen$"
  ```
- **GCP Project:** `cnrm-barni-4`
- **Result:** Failed during Phase 1 (Legacy Create) due to domain ownership verification requirements enforced by the App Engine Admin API on live GCP.
- **Error Encountered:**
  ```text
  Update call failed: error applying desired state: summary: Error waiting to create DomainMapping: Error waiting for Creating DomainMapping: Error code 3, message: com.google.net.rpc3.RpcException: Error checking ownership for domain appenginedomainmapping<uniqueId>: Invalid Link in request: go/debugonly   source { domain_name { hostname: "appenginedomainmapping<uniqueId>" } } target { gaia_id { id: ... } } intent: OWNERSHIP Reason:UpdateFailed Status:False Type:Ready
  ```
- **Root Cause:**
  Google Cloud App Engine Admin API (`DomainMappings.CreateDomainMapping`) enforces custom domain ownership verification via Webmaster Central / Search Console before a domain mapping can be created for an App Engine application. In automated E2E tests generating dynamic domain names (e.g. `appenginedomainmapping<uniqueId>`), domain verification (DNS TXT record / Search Console approval) cannot be completed automatically by the service account credentials (`overseer-kcc-tester@cnrm-barni-4.iam.gserviceaccount.com`).

## Fallback Approach & MockGCP Validation
Following the skill guidelines in `.gemini/skills/solve-migration-diff-issues/SKILL.md` (under *Note on Allowlist-Gated Services & Credential Restrictions*), because recording against live GCP is blocked by domain ownership verification constraints, migration validation was executed hermetically against MockGCP without committing mock-generated migration logs as real GCP golden logs.

- **Migration Test Command:**
  ```bash
  RUN_E2E=1 E2E_GCP_TARGET=mock E2E_KUBE_TARGET=envtest go test -v ./tests/e2e -run "TestMigrationToDirect/fixtures/appenginedomainmappingautogen$"
  ```
- **Series E2E Test Command:**
  ```bash
  RUN_E2E=1 E2E_GCP_TARGET=mock E2E_KUBE_TARGET=envtest go test -v ./tests/e2e -run "TestAllInSeries/fixtures/appenginedomainmappingautogen$"
  ```
- **Compare Mock Command:**
  ```bash
  ./hack/compare-mock "fixtures/^appenginedomainmappingautogen$"
  ```

### Verification Results
1. **Phase 1 (Legacy Create):** Successfully provisions the `AppEngineDomainMapping` resource using the legacy Terraform controller and transitions to `Ready: True`.
2. **Phase 2 (Legacy Re-reconcile):** Re-reconciles under the legacy Terraform controller. (Note: A PATCH request is sent during Phase 2 due to the legacy Terraform provider's default `override_strategy: STRICT` behavior).
3. **Phase 3 (Direct Takeover):** The Direct controller adopts the existing resource cleanly using read-only GET requests, achieving a clean **0-write no-op reconciliation** with zero takeover diffs.
4. **Phase 4 (Direct Re-reconcile):** The Direct controller re-reconciles cleanly with a no-op annotation, performing only read-only GET requests and 0 writes.
5. **Resource Deletion:** Resource deletion succeeds cleanly with deletion defender finalization and direct controller DELETE call.

## Ratcheting Exclusions
- `AppEngineDomainMapping` is retained in `tests/e2e/ratcheting.go` because its default controller is currently `ReconcilerTypeTerraform` in `pkg/controller/resourceconfig/static_config.go`. The legacy Terraform provider's `override_strategy` default causes a PATCH write during re-reconciliation when managed by Terraform. As verified in Phase 4 of `TestMigrationToDirect`, once promoted to default controller Direct, `AppEngineDomainMapping` performs a 0-write re-reconciliation.
