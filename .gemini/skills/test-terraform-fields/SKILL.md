---
name: test-terraform-fields
description: Guides through validating, testing, generating golden files (HTTP logs and KRM objects), running tests against mockgcp or real GCP, and aligning mock behavior.
---

# KCC Test Terraform Fields (Agentic-Friendly Guide)

This skill guides an automated agent or developer through testing, validating, and generating golden test assets (HTTP logs and KRM object configurations) when adding or modifying fields on Config Connector resources. It covers running tests against real GCP, recording the baseline behavior, running against MockGCP, and resolving mock discrepancies.

---

## 1. Structure of Resource Fixture Tests

KCC uses a golden file testing strategy for end-to-end (E2E) validation. The tests are defined under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/<testname>/`.

A complete test fixture directory contains:
- **`create.yaml`**: The primary KRM resource definition (what gets created first). Ensure the resource has unique labels/names.
- **`dependencies.yaml` (optional)**: Supporting resources (e.g. IAM policies, networks, service accounts) that the primary resource depends on.
- **`update.yaml` (strongly recommended)**: The KRM resource definition with updates applied after initial creation. While structurally optional, it is **highly recommended** (and mandatory for new mutable fields) to include an `update.yaml` to ensure the controller can successfully reconcile in-place updates.
- **`_http.log`**: Golden HTTP/gRPC request/response traffic log generated during E2E reconciliation.
- **`_generated_object_[testname].golden.yaml`**: Golden file representing the final KRM object status/spec in the Kube API server.
- **`_exported.yaml` (optional)**: Golden exported KRM representation.

---

## 2. Setting Up Test Cases

1. **Create or Extend Directory**: Create a dedicated test directory `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/<testname>/` (or extend an existing feature fixture when appropriate without breaking unrelated coverage).
2. **Mandatory New Field Coverage**:
   - **`create.yaml` (MANDATORY)**: Every newly added `spec` field **must** be explicitly set in `create.yaml` so creation and live-state flattening are exercised end-to-end.
   - **`update.yaml` (MANDATORY for mutable fields, optional for immutable-only fields)**: Modify the newly added mutable field(s) in `update.yaml` to verify in-place updates. If all newly added fields are immutable (`ForceNew: true`), state that explicitly in the PR description.
   - **`dependencies.yaml` (if needed)**: Include any supporting KCC resources referenced by the primary resource.
3. **Omitted / Unset Field Contract**:
   - Under KCC's default contract, omitting or removing an optional field from `spec` leaves it unmanaged (preserving the live GCP value is expected, **not** a bug or "silent no-op").
   - Do **not** add custom unset/clearing tests or hacks unless the issue explicitly requests unset/clearing semantics (which should be flagged for separate human design).
   - If you mention unset behavior in the PR description, make sure it accurately reflects the actual code and GCP API (e.g., `ForceNew`).
4. **Verify Yaml Validation**: Ensure YAML files are valid Kubernetes manifests. Avoid any hardcoded project IDs or dynamic IDs (use placeholders like `${uniqueId}`, `${projectId}`, `${projectNumber}`).

---

## Remove from Ratcheting Exclusions (MANDATORY)

Before running the test cases against real or mock GCP, you **MUST** remove the target resource from the ratcheting exclusion list in `tests/e2e/ratcheting.go`. This ensures that re-reconciliation testing (which touches the primary object after E2E creation to verify zero-write operations) is enabled and validated, which is a fundamental use case KCC resources must support.

1. Open `tests/e2e/ratcheting.go`.
2. Locate the function `ShouldTestRereconiliation`.
3. Locate the `switch` statement that checks `primaryResource.GroupVersionKind()`.
4. If there is a `case` block for your target resource's `GroupKind` (e.g., `schema.GroupKind{Group: "dns.cnrm.cloud.google.com", Kind: "DNSRecordSet"}`), remove that `case` line from the switch statement.

---

## 3. Recording Ground Truth against Real GCP (CRITICAL MANDATORY STEP)

> [!IMPORTANT]
> **YOU MUST NEVER SKIP OR BYPASS THIS STEP.** 
> Generating mock-only golden logs via `compare-mock` or `go test` without first recording live traffic against real GCP is strictly prohibited.
> If the environment does not have a pre-configured GCP project ID, or if running `hack/record-gcp` fails due to authentication/project ID errors, you **MUST STOP IMMEDIATELY** and ask the user to provide a valid GCP Project ID. Do not try to bypass this requirement.
>
> **WHENEVER A TEST CASE IS UPDATED, WE MUST RECORD REAL GCP LOGS AGAIN.**
> If you make any modifications to a test case configuration or manifest files (such as `create.yaml`, `update.yaml`, or `dependencies.yaml`), or modify the controller's GCP request structures, you **MUST** run the test case against real GCP (`hack/record-gcp`) to regenerate the authentic `_http.log` baseline before comparing or committing any mock log changes. Do not attempt to manually edit the logs or bypass recording live traffic.
>
> **Do NOT re-run real GCP for log normalization or mock alignment**: Run-to-run variations in HTTP logs (such as LRO polling counts, dynamic timestamps, tokens, or cookies) should be normalized in normalizers (`tests/e2e/normalize.go`, `mockgcp/mock<service>/normalize.go`) rather than re-recording against real GCP. Mock alignment is performed exclusively using `hack/compare-mock`.

> [!WARNING]
> **Do not run `go test` directly**: When running or recording E2E tests, always prefer using `./dev/tasks/run-e2e` (or scripts like `hack/record-gcp` and `hack/compare-mock` that wrap it) instead of running `go test` directly in the shell or IDE. Running `go test` directly may bypass `KUBEBUILDER_ASSETS` configuration and fall back to an older global version of `kube-apiserver` (such as a legacy `/usr/local/kubebuilder/bin/` copy), leading to incorrect fields like `metadata.selfLink` being generated in the golden files.

To establish a baseline or update golden logs, you must run the tests against a real GCP project. This records actual HTTP/gRPC API interactions into the `_http.log` file.

### A. Authentication and Credentials
1. **Application Default Credentials (ADC)**:
   Ensure your local environment is authenticated with Google Cloud:
   ```bash
   gcloud auth application-default login
   ```
2. **IAM Privileges**:
   The active credentials must have sufficient privileges in the target GCP project. Depending on the resource type, permissions like `Project Owner`, `Storage Admin`, `DNS Administrator`, or custom resource-specific roles are required.
3. **Resource Quotas**:
   Verify that your target project has sufficient quota remaining for the resources you intend to create (e.g., compute CPUs, IP addresses, database instances).

### B. Environment Variables Configuration
Configure the following environment variables to control project routing, billing, and resource scopes:

| Environment Variable | Description | Default / Fallback |
| :--- | :--- | :--- |
| `GCP_PROJECT_ID` | The target GCP project to provision resources in. | Output of `gcloud config get-value project` |
| `TEST_BILLING_ACCOUNT_ID` | The billing account to associate with billing resources or projects created during E2E. | Dynamically queried from `GCP_PROJECT_ID` billing config |
| `TEST_FOLDER_ID` | The folder ID under which to run folder-level resource tests. | Parent folder ID of `GCP_PROJECT_ID` |
| `TEST_ORG_ID` | The organization ID under which organization-level tests run. | Ancestor organization of `GCP_PROJECT_ID` |

> [!NOTE]
> KCC tests dynamically substitute namespace project references with the actual target GCP project specified by these variables during execution.

### C. Running E2E Fixture Test Recordings (WITH `RECORD_AUDIT_PROBE=1`)
For standard E2E fixture tests under `pkg/test/resourcefixture/testdata/basic/`, use the `hack/record-gcp` script with **`RECORD_AUDIT_PROBE=1`** so the harness writes `_audit_probe.log` and emits the `kcc-e2e-actuation-audit` Cloud Logging marker required for automated PR assessment.

1.  **Discover All Test Fixtures for Resource**:
    Before running any recordings, locate all test subdirectories under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/` (e.g., `containernodepool`, `containernodepool-update`, `containernodepoolremovetaint`, etc.).

2.  **Record UTC Start/End Time & Fast vs. Slow Resource Execution Strategy**:
    Note the UTC timestamp (`date -u +%Y-%m-%dT%H:%M:%SZ`) before and after recording, along with `$GCP_PROJECT_ID`, and include them in the PR description.
    Determine whether your target resource is fast or slow to reconcile against real GCP. Resources like `ContainerNodePool`, `ContainerCluster`, `SQLInstance`, and `ComposerEnvironment` are slow resources (>10 minutes per test), whereas most others are fast (<10 min per test).
    - **Fast resources (<10 min per test)**:
      - Run and record all fixtures for the resource in a single command:
        ```bash
        RECORD_AUDIT_PROBE=1 hack/record-gcp "fixtures/<kind_lowercase>"
        ```
    - **Slow resources (>10 min per test)**:
      - Do NOT run all test fixtures sequentially in a single command.
      - Execute each individual test fixture in parallel (e.g., triggering parallel background processes or subagents with `RECORD_AUDIT_PROBE=1 hack/record-gcp "fixtures/^<testname>$"`).
      - **Parallel Directory Collisions**: `hack/record-gcp` cleans and writes to `artifactz/realgcp` by default. When running multiple invocations in parallel, you **MUST** provide a unique `ARTIFACTS` path for each invocation (e.g., `RECORD_AUDIT_PROBE=1 ARTIFACTS=artifactz/realgcp-<testname> hack/record-gcp "fixtures/^<testname>$"`) to prevent folder collision/cleanup issues.

    - **Alternative Using Package Path (Fast resources)**:
      ```bash
      RECORD_AUDIT_PROBE=1 hack/record-gcp pkg/test/resourcefixture/testdata/basic/dns/v1beta1/<kind_lowercase>
      ```

3.  **Verification Criteria for Real GCP Recording (MANDATORY)**:
    Checking `git status` or top-level `PASS`/`FAIL` exit codes can be misleading (e.g. 0-diff is valid for unaffected fixtures, unmatched regex gives a false `PASS`).
    Instead, verify that each discovered fixture completed its full lifecycle by checking stdout for:
    1. `=== RUN   TestAllInSeries/fixtures/<testname>` (confirms the subtest matched and started).
    2. Resource reached `Ready` (`status.condition.status: True`) for create (and update, if present).
    3. Out-of-band audit probe ran and wrote `_audit_probe.log` (and emitted the `kcc-e2e-actuation-audit` marker).
    4. Deletion completed (`Done waiting for resource to delete`).
    5. `wrote updated golden output to .../_http.log` was logged (or `_http.log` was updated/written on disk).
    6. No fatal errors (`t.Fatalf` / timeout / permission errors) aborted the test before cleanup.

    > **Note**: Once these 6 criteria are verified, recording is complete. Any remaining diffs or run-to-run variations in subsequent test passes should be resolved via normalizers (`tests/e2e/normalize.go`, etc.), NOT by re-running `hack/record-gcp`.

4. The script executes the tests with `E2E_GCP_TARGET=real`, `WRITE_GOLDEN_OUTPUT=1`, `RECORD_AUDIT_PROBE=1`, and records the traffic to `_http.log` and `_audit_probe.log`.
5. **If the script fails** (e.g. due to permissions or an invalid/missing default project ID), you **MUST** not skip this step. Ask the user for a valid GCP project ID to test against, and then run:
   ```bash
   RECORD_AUDIT_PROBE=1 GCP_PROJECT_ID=<project-id> hack/record-gcp <test_name>
   ```


### D. Running MockGCP Script Test Recordings
For MockGCP-specific script tests (located under `mockgcp/mockgcptests/`), use the python recording task:
1. Run the task specifying the mock test path:
   ```bash
   mockgcp/dev/tasks/record-gcp mocksql/testdata/instance/dr-replica
   ```
2. This runs the mock tests targeting real GCP to refresh golden script logs.

### E. Committing E2E Baseline (MANDATORY BEFORE MOCK RUN)
To prevent `_http.log` and golden files from introducing undue/mixed changes between real GCP and MockGCP runs, you **MUST** commit the real GCP baseline **after the real GCP run and before running against MockGCP**:

1. Stage and commit the generated `_http.log`, `_audit_probe.log`, `_http_report.md`, and `_generated_object_*.golden.yaml` files:
   ```bash
   git add pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/<testname>/
   git commit -m "Establish clean GCP golden logs for <testname>"
   ```

---

## 4. Running against MockGCP and Checking Diffs

> [!WARNING]
> **Do not run `go test` directly**: Ensure you run tests via `hack/compare-mock` or `./dev/tasks/run-e2e` to guarantee the test uses the correct modern `envtest` control plane version (v1.36+). Direct execution of `go test` can result in false test failures due to `selfLink` or other deprecated metadata field mismatches.

To verify the mock implementation matches real GCP behavior:

> [!IMPORTANT]
> **Prerequisite**: You must have committed the real GCP baseline (from Section 3.E) before starting this section. Running against MockGCP without committing the real GCP baseline first can mix up different modifications in the `_http.log` files and make diff analysis impossible.

1. **Run Mock Test with `compare-mock`**:
   - Run the mock comparison tests for all fixtures of the resource in a single command (MockGCP runs in-memory and completes in seconds, so no parallel execution split or Fast/Slow execution strategy is needed for mock tests):
     ```bash
     hack/compare-mock "fixtures/<kind_lowercase>"
     ```
     Specifically, re-run `hack/compare-mock "fixtures/<kind_lowercase>"` (or `hack/compare-mock "fixtures/^<testname>$"`) to update `_http_mock.log` and the golden object files (`_generated_object_*.golden.yaml`), and verify log alignment against `_http.log`. Repeat until all discrepancies are resolved and the tests pass.
2. **Check for Differences**:
   - Check if the command fails or if `git diff` shows modifications to the golden files.
   - Run `git diff pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/`.
3. **Multi-Fixture Verification Requirement (MANDATORY)**:
   - You **MUST** verify and ensure that all test directories associated with your target resource are completely verified.
   1. Ensure that all discovered test subdirectories under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/` have their golden files (`_generated_object_*.golden.yaml`) and mock HTTP logs (`_http_mock.log`) successfully generated. Note that a 0-diff in `git status` is perfectly valid if the resource doesn't contain any service-generated, randomized values in the responses or our normalizers have overwritten those values.
   2. Commit and push all regenerated and matched log/golden files for every discovered fixture in your Pull Request.
4. **Commit the Baseline Updates**:
   - If there are any differences (such as `selfLink` removal or minor formatting alignment), stage and commit these updates:
     ```bash
     git add pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/
     git commit -m "Update golden logs for <kind_lowercase> after mock comparison"
     ```

---

## 5. Aligning MockGCP with Real GCP (Troubleshooting & Alignment)

If the mock test fails or produces a diff against the baseline golden logs, apply the following strategies:

### A. Enum Mismatch (e.g., Short vs. Proto Enum Names)
- **Problem**: GCP REST API returns short enum values (e.g., `"OS_2022"`), but MockGCP protobuf definition expects full enum values (e.g., `"OS_VERSION_LTSC2022"`).
- **Solution**: Intercept the request and response bodies in the mock HTTP Mux (`mockgcp/mock<service>/service.go`) to translate these names.
- **Example in `mockgcp/mockcontainer/service.go`**:
  ```go
  // Intercept Request Body: OS_2022 -> OS_VERSION_LTSC2022
  if r.Body != nil {
      bodyBytes, err := io.ReadAll(r.Body)
      if err == nil {
          bodyBytes = bytes.ReplaceAll(bodyBytes, []byte(`"OS_2022"`), []byte(`"OS_VERSION_LTSC2022"`))
          r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
          r.ContentLength = int64(len(bodyBytes))
      }
  }
  ```

### B. Output-Only or Server-Generated Fields
- **Problem**: Fields generated by real GCP (e.g. project numbers, server-assigned IDs, URLs) differ in the mock response.
- **Solution**: Implement default value generation in the mock service CRUD handlers (`mockgcp/mock<service>/<resource>.go`). Ensure values match patterns expected by KCC (e.g., `projects/<project-id>/locations/<location>/...`).

### C. Normalizing Volatile Fields (timestamps, UUIDs, IPs)
- **Problem**: Dynamic values change on every execution.
- **Solution**: Add normalization rules in `mockgcp/mock<service>/normalize.go`.
- **CRITICAL**: The `Previsit` normalizer runs globally. To prevent corrupting golden files of unrelated services, **always scope the normalization rule to the specific service domain**:
  ```go
  func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
      if !strings.Contains(event.URL(), "myservice.googleapis.com") {
          return
      }
      // Apply replacements here...
      // e.g. replacements.Replace(uuidRegex, "uuid-placeholder")
  }
  ```

### D. Duplicate Normalization Conflict (Zeros Placeholder Conflict)
- **Problem**: When running legacy E2E tests, the test runner applies a global normalizer that replaces server-generated identifiers in JSON response bodies with a string of zeros (e.g., `"000000000000000000000"`). If the per-service normalizer (`Previsit`) tries to match or replace this path, it can cause conflict errors or map multiple distinct resources to the same zeros placeholder.
- **Solution**:
  1. In the mock service's `normalize.go`, guard your `ReplaceStringValue` calls to ignore the placeholder:
     ```go
     if val == "000000000000000000000" {
         return
     }
     ```
  2. Extract resource IDs from the request URL path (e.g. matching `/changes/<id>`) instead of response bodies, as URL paths are not mutated by the legacy normalizer.

---

## 6. Pre-Submit Checks

Before finishing the task or proposing a PR, the agent must run formatting, generation, static analysis, and full CI validation checks locally to ensure zero CI/CD failures:

1. **Prepare PR and Regenerate Code**:
   - Run `make ready-pr` and `make resource-docs` to ensure all manifests, Go client types, documentation, and code formatting are up to date:
     ```bash
     make ready-pr
     make resource-docs
     ```
2. **Mandatory CI/CD Presubmit Verification (CRITICAL)**:
   - To guarantee generated PRs pass GitHub Actions CI/CD checks cleanly, execute the resource docs generation and the primary validation scripts locally:
     ```bash
     make resource-docs
     dev/ci/presubmits/validate-generated-files
     scripts/validate-prereqs.sh
     ```
   - *(Note: `validate-generated-files` runs GitHub Actions workflow codegen, static config generation, CRDs, mappers, and resource docs. `validate-prereqs.sh` validates formatting and generation).*
3. **Go Vet**:
   ```bash
   go vet ./...
   ```
4. **Verify Local Control Plane Webhooks**:
   - If envtest webhook startup fails with validation errors under new Kubernetes control plane versions, ensure `admissionReviewVersions` in `pkg/webhook/manifests.go` includes both `"v1"` and `"v1beta1"`.
5. **Verify CRD Field Coverage Checks**:
   - Run the API checks tests to ensure all new fields are either tested in the fixture tests. WARNING: New fields, in the vast majority of cases, should not be added to the  the exceptions list; this is verified by KCC testing as well. If a field needs to be added to the exceptions list you **must** provide a clear explanation as to why this is the case:
     - For **Beta** resources:
       ```bash
       WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTests
       ```
     - For **Alpha** resources:
       ```bash
       WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha
       ```
6. **Verify Acronym Casing Compliance**:
   - KCC enforces strict naming rules for acronyms in field names (e.g. using `IP` instead of `Ip`, `VPC` instead of `Vpc`). If the generated fields use non-standard casing (e.g. they were generated directly from Terraform's snake_case schema which maps `allow_cross_org_vpcs` -> `allowCrossOrgVpcs`), the API checks test `TestCRDsAcronyms` will fail.
   - Run this test locally before submitting:
     ```bash
     go test ./tests/apichecks/... -run TestCRDsAcronyms
     ```
   - If the test fails, you **MUST** add the reported non-standard casing exceptions in alphabetical order to the exceptions file:
     `tests/apichecks/testdata/exceptions/acronyms.txt`
7. **Run CI/CD Group Presubmit Tests Locally (MANDATORY)**:
   - > [!WARNING]
     > Modifying a resource type (e.g., adding fields to a CRD, or registering new fields under `observedFields` in mapping configs) will implicitly affect **ALL** existing test cases for that resource type. The controller will begin populating the new fields in the status or `observedState` of all existing instances, causing their golden object manifests (`_generated_object_*.golden.yaml`) to change.
   - To prevent PR/CI pipeline failures, you **MUST** run the full group presubmit test script under `dev/ci/presubmits/` (e.g. `dev/ci/presubmits/tests-e2e-fixtures-suite container` for `container.cnrm.cloud.google.com` resources) to ensure you capture and update the golden files of all related tests. Ensure that ALL test folders discovered for the kind under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/` have been run, updated, and validated successfully.
   - After the run, check `git status` for any modified golden files, verify they are correct, and commit them:
     ```bash
     dev/ci/presubmits/tests-e2e-fixtures-suite <service_name>
     ```
8. **Commit All Updated Artifacts and Generated Changes**:
   - Verify if any generated files (such as `mapper.generated.go`, GitHub Actions YAMLs, CRDs, Go clients, or exceptions) are modified using `git status` or `git diff`. Stage and commit them:
     ```bash
     git add -A
     git commit -m "chore: ensure pristine generated state and formatting to pass CI/CD presubmits"
     ```
8. **CI/CD & Golden File Traps (Gotchas)**:
   - **Accidental Binary Profile Artifacts (`heap.prof`)**: When running recorder or memory profile footprint tests (e.g., `TestProfileRecorderFootprint`), binary profile outputs like `heap.prof` may be written to the test directory (`cmd/recorder/pprof/.../heap.prof`). Always ensure these binary files are deleted and never committed to git.
   - **Selective Presubmit Harness & `WRITE_GOLDEN_OUTPUT=1` Trap**: Running specialized presubmit subsets (e.g., `test-pause`) with `WRITE_GOLDEN_OUTPUT=1` can inadvertently delete golden files belonging to skipped phases (e.g., `_exported.yaml`). Ensure you only regenerate golden files using the appropriate comprehensive test scope, or inspect git diffs to revert unintended deletions.
   - **Accidental Staging of Unrelated Logs**: When E2E fixture tests run locally (via `hack/record-gcp`, `hack/compare-mock`, or direct `go test`), other fixtures in the same compute/service package may produce local differences in their `_http_old_controller.log` or `_http.diff` logs. **Never commit changes or `.diff` files for unrelated fixtures.** Inspect `git diff` before staging and revert them.
   - **Missing `_identities.yaml`**: Newly created E2E fixtures dynamically generate a `_identities.yaml` identity registry file when run. Ensure this file is staged and committed along with your E2E fixture, or the CI presubmits will fail.



