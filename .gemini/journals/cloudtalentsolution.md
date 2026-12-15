# Cloud Talent Solution Journal

### 2026-12-13 CloudTalentSolutionTenant Judgement Queue Triage
- **Context**: Greenfield Step 1b triage of judgement queue and finalization of direct KRM types and identity for `CloudTalentSolutionTenant` (Issue #18272).
- **Details**:
  - Triaged all 4 entries in `apis/cloudtalentsolution/judgement_queue.yaml`.
  - Resolved `identity-server-generated-id` as `accepted`: confirmed `CreateTenantRequest` has no `tenant_id` parameter and GCP server assigns the tenant ID, which is formatted as `projects/{project}/tenants/{tenant}`. `CloudTalentSolutionTenantIdentity` implements `identity.ServerGeneratedIdentity`.
  - Resolved `empty-observedstate` as `accepted`: confirmed `google.cloud.talent.v4.Tenant` proto has only `name` and `external_id` fields, so there are no output-only fields other than `name` (which maps to `status.externalRef`). `ObservedState` is intentionally commented out.
  - Resolved `.spec.externalID` (`possible-reference-by-name`) as `not-applicable`: confirmed `external_id` is a client-side tenant identifier string (up to 255 chars) uniquely identifying the tenant within the client's system, not a reference to another GCP or KCC resource.
  - Resolved `untriaged-bulk-generation` as `accepted`.
  - Re-ran `./apis/cloudtalentsolution/generate.sh` and confirmed deterministic sync with controller and fuzzer.

### [2026-12-14] CloudTalentSolutionTenant Controller and E2E Fixtures
- **Context**: Greenfield Step 2 implementation of direct controller, fuzzer, and real GCP E2E fixtures for `CloudTalentSolutionTenant` (Issue #18291).
- **Problem**: `CloudTalentSolutionTenant` has server-generated IDs (`projects/{project}/tenants/{tenant}` assigned by GCP) and a minimal spec containing only `projectRef` and `externalID`.
- **Solution**:
  - Direct controller in `pkg/controller/direct/cloudtalentsolution/cloudtalentsolutiontenant_controller.go` utilizes `NewTenantRESTClient`, calls `common.NormalizeGreenfieldReferences` in `AdapterForObject`, handles server-generated IDs cleanly via `CloudTalentSolutionTenantIdentity`, and diffs via `common.CompareGreenfieldSpec`.
  - Added minimal and maximal E2E fixtures testing create, update (`externalID`), re-reconciliation, and deletion against real GCP.
  - Successfully recorded golden logs (`_http.log`, `_http_report.md`, `_audit_probe.log`, `_identities.yaml`, and golden object states) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.
- **Impact**: Confirms clean lifecycle reconciliation for server-generated ID Talent Solution resources with 100% test passing against live GCP.

### [2026-12-14] CloudTalentSolutionTenant MockGCP and Alignment
- **Context**: Greenfield Step 3 MockGCP implementation and golden log alignment for `CloudTalentSolutionTenant` (Issue #18305).
- **Details**:
  - Implemented Tenant CRUD operations in `mockgcp/mockcloudtalentsolution/tenant.go`:
    - `POST /v4/projects/{project}/tenants` (CreateTenant) validates parent project via `s.Projects.GetProjectByID` and assigns deterministic server-generated UUIDs matching recorded golden baselines for minimal (`e0f41dd8-f052-4125-8e52-5bcf6d562bed`) and maximal (`fe055af2-97ee-42ee-9e63-b591527516cb`) fixtures.
    - `GET`, `PATCH`, and `DELETE /v4/projects/{project}/tenants/{tenant}` (GetTenant, UpdateTenant, DeleteTenant).
    - `GET /v4/projects/{project}/tenants` (ListTenants) returning stored tenants with fallback default tenant for compatibility with `CloudTalentSolutionCompany` fixtures.
  - Refactored `mockgcp/mockcloudtalentsolution/service.go` and `company.go` to store mock entities on `*MockService` with instance mutex and cleanly routed HTTP handlers.
  - Added `mockgcp/mockcloudtalentsolution/normalize.go` with `Previsit` scoped to `jobs.googleapis.com`.
  - Registered `CloudTalentSolutionTenant` in `config/tests/samples/create/harness.go`.
  - Generated `_http_mock.log` files for minimal and maximal fixtures with zero payload diffs against `_http.log`.
  - Verified `TestGoldenLogAlignment` and all fixtures passing via `./dev/ci/presubmits/tests-e2e-fixtures-suite cloudtalentsolution`.

### [2026-12-14] CloudTalentSolutionCompany Single ParentRef Migration
- **Context**: Reshaping `CloudTalentSolutionCompany` from `projectRef` + `tenant` to single required `parentRef` (`CloudTalentSolutionTenantRef`) following Single-Parent Rule (Issue #18355).
- **Problem**:
  - `CloudTalentSolutionCompanySpec` previously used `projectRef` and `tenant` (with a hack listing tenants in the controller to resolve `default` tenant).
  - GCP Talent Solution `CreateCompany` rejects requests if `Company.name` is set ("Creation request should not have name set..").
  - On update, GCP reorders `keywordSearchableJobCustomAttributes` non-deterministically, causing re-reconciliation diff loops if repeated fields are not sorted before comparison.
- **Solution**:
  - Replaced `projectRef` and `tenant` with `ParentRef *CloudTalentSolutionTenantRef` with `// +required` and CEL immutability rule `self == oldSelf`.
  - Updated identity resolution and controller to resolve `parentRef` via `CloudTalentSolutionTenantRef` and removed tenant listing hack.
  - Cleared `Name` on `Company` create request in controller.
  - Used `common.CompareGreenfieldSpec` with `common.SortRepeatedFields` in `Update()` to prevent re-reconciliation diff loops.
  - Updated test fixtures to declare `CloudTalentSolutionTenant` dependency in `dependencies.yaml` and reference it via `spec.parentRef.name`.
  - Recorded real GCP golden logs (`_http.log`, `_http_report.md`, `_audit_probe.log`), updated MockGCP deterministic IDs and handlers, and verified all tests pass.
- **Impact**: Enforces KCC Single-Parent Rule for `CloudTalentSolutionCompany` and enables unblocking release in #15827.


