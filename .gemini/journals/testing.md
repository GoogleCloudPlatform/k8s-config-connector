### [2026-06-15] TestingDeviceSession Greenfield Implementation
- **Context**: Implementing the initial direct KRM types, CRD, and IdentityV2 for `TestingDeviceSession` in Config Connector (KCC) (Issue #10305).
- **Problem**: The GCP service `DeviceSession` proto is located under the protobuf package `google.devtools.testing.v1` in `google/devtools/testing/v1/`, but this proto path was not compiled by `generate-proto.sh` as of the current master, causing generation tool failure. Additionally, the URI template `projects/{project}/deviceSessions/{session}` does not contain a location, meaning this is a global resource rather than a regional/zonal resource.
- **Solution**: 
  1. Updated `dev/tools/controllerbuilder/generate-proto.sh` to compile `google/devtools/testing/*/*.proto`.
  2. Implemented the spec, observed state, and inner `AndroidDevice` types manually in `testingdevicesession_types.go`.
  3. Created `testingdevicesession_identity.go` using the `projects/{project}/deviceSessions/{session}` template with standard `gcpurls.Template`.
  4. Regenerated CRDs and clients, which successfully generated GVK resources and Go clients for the new `testing.cnrm.cloud.google.com` group.
- **Impact**: TestingDeviceSession types and Identity are now completely scaffolded and verified, with full presubmits and periodic workflows integrated into KCC.

### [2026-12-09] TestingTestMatrix Greenfield Step 1a Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `TestingTestMatrix` (`testing.cnrm.cloud.google.com/v1alpha1`) backing proto `google.devtools.testing.v1.TestMatrix` (Issue #17425).
- **Problem**:
  1. `generate-identity` initially emitted an unused `"testing"` standard library import in `testingtestmatrix_identity.generated.go` because the host `"testing.googleapis.com"` matched the import token `"testing."`.
  2. `TestMatrix` contains empty oneof option `RoboStartingIntent.launcher_activity` (`LauncherActivityIntent`), triggering `TestCRDObjectTypes` failure for missing properties.
  3. The `google.golang.org/genproto/googleapis/devtools/testing/v1` Go package in `go.mod` is frozen/historical and lacks modern protobuf messages/fields present in `.build/googleapis.pb`, and there is no direct controller for `testing` yet, so `generate-mapper` is omitted from `generate.sh` as done for other proto-only/legacy services (`blockchainnodeengine`, `bigqueryanalyticshub`).
- **Solution**:
  1. Configured `apis/testing/generate.sh` to run `go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w apis/testing/v1alpha1/` to automatically prune the unused `"testing"` import from `testingtestmatrix_identity.generated.go`.
  2. Added `"testingtestmatrices.testing.cnrm.cloud.google.com"` to `knownInvalidCRDs` in `tests/apichecks/crds_test.go` with comment `// GCP known pattern: Empty oneof option (spec.testExecutions[].testSpecification.androidRoboTest.startingIntents[].launcherActivity)`.
  3. Added `TestingTestMatrix` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated `tests/apichecks` golden exceptions via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
- **Impact**: Step 1a prepopulation succeeds idempotently and passes all presubmits and apichecks, ready for Step 1b types-judgement triage.

### [2026-12-10] TestingTestMatrix Greenfield Step 1b Types Judgement & Identity Finalization
- **Context**: Triaging `apis/testing/judgement_queue.yaml` and finalizing direct KRM types, identity, and reference fields for `TestingTestMatrix` (`testing.cnrm.cloud.google.com/v1alpha1`) (Issue #17558).
- **Problem**:
  1. `TestMatrix` has no `google.api.resource` annotation, resulting in an initial unknown parent guess with `Location` and `ProjectRef`. The REST/RPC methods (`/v1/projects/{projectId}/testMatrices/{testMatrixId}`) show it is global and project-parented.
  2. `CreateTestMatrixRequest` takes only `project_id`, `test_matrix`, and `request_id`; the service generates `test_matrix_id` on creation.
  3. Prepopulation included server-populated output-only fields (`testMatrixID`, `state`, `timestamp`, `invalidMatrixDetails`, `extendedInvalidMatrixDetails`, `outcomeSummary`, `testExecutions`) in `Spec`. Moreover, `TestExecution` fields lacked protobuf field_behavior annotations, causing `generate-types` to omit them from `TestExecutionObservedState` unless explicitly defined.
  4. Nested struct `ResultStorage` contained output-only fields (`toolResultsExecution`, `resultsURL`), and was shared only with `TestingTestMatrix`.
- **Solution**:
  1. Removed `Location` and `ProjectID` from `TestingTestMatrixSpec`, leaving `spec.projectRef` as the single parent reference.
  2. Documented `ResourceID` in `TestingTestMatrixSpec` as server-generated, allowing `generate-identity` to generate `TestingTestMatrixIdentity` implementing `identity.ServerGeneratedIdentity`.
  3. Moved output-only fields (`testMatrixID`, `state`, `timestamp`, `invalidMatrixDetails`, `extendedInvalidMatrixDetails`, `outcomeSummary`, `testExecutions`) from `Spec` to `ObservedState`, explicitly defining `TestExecutionObservedState` in `testingtestmatrix_types.go` to retain all output-only execution fields.
  4. Moved `ResultStorage` to `testingtestmatrix_types.go` without output-only fields and added `ResultStorageObservedState` under `TestingTestMatrixObservedState`.
  5. Moved `AndroidRoboTest` and `TestSetup` to `testingtestmatrix_types.go`, omitting deprecated proto fields (`AndroidRoboTest.maxDepth`, `maxSteps`, and `TestSetup.systrace`).
  6. Added REST resource documentation link `https://firebase.google.com/docs/test-lab/reference/rest/v1/projects.testMatrices`.
  7. Triaged and resolved all 126 entries for `TestingTestMatrix` in `apis/testing/judgement_queue.yaml`.
  8. Regenerated code, CRDs, and golden exceptions via `./apis/testing/generate.sh` and `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
- **Impact**: `TestingTestMatrix` direct KRM types, IdentityV2, and CRD are fully finalized and verified, ready for direct controller generation in Step 2.

### [2026-12-10] TestingTestMatrix Greenfield Step 2 Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing direct controller, round-trip fuzzer, and recording authentic E2E golden HTTP logs against real GCP for `TestingTestMatrix` (`testing.cnrm.cloud.google.com/v1alpha1`) (Issue #17606).
- **Problem**:
  1. `google.devtools.testing.v1` has no GAPIC client in `cloud.google.com/go`, and `google.golang.org/genproto/googleapis/devtools/testing/v1` in `go.mod` lacks modern messages present in `googleapis.pb` (`IosRoboTest`, `MatrixErrorDetail`, `NoActivityIntent`, `SmartSharding`).
  2. `TestMatrix` has no `Delete` or `Update` RPCs in GCP API (it is immutable and non-deletable once submitted).
  3. `TestMatrix` uses service-generated IDs (`matrix-<id>`), with `GetTestMatrixRequest` taking `ProjectId` and `TestMatrixId`.
  4. HTTP lifecycle report validator flagged `MISSING DELETE RPC` during teardown because `TestingTestMatrix` has no `DELETE` method in GCP.
- **Solution**:
  1. Compiled `.build/third_party/googleapis/google/devtools/testing/v1/*.proto` to local Go package `pkg/controller/direct/testing/pb` and configured `controllerbuilder`'s `GoPackageForProto` in `mappergenerator.go` to route `google.golang.org/genproto/googleapis/devtools/testing/v1` to the local `pb` package.
  2. Implemented direct controller connecting via gRPC `pb.NewTestExecutionServiceClient(conn)` with `config.GRPCClientOptions()`.
  3. Adhered to service-generated ID standards: `Find` returns `false, nil` if `Testmatrixid` is unset; `Create` updates `a.id.Testmatrixid = created.TestMatrixId` and assigns `status.externalRef`; `Update` compares specs with `common.CompareGreenfieldSpec` and rejects mutable updates while refreshing status.
  4. Added `TestingTestMatrix` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
  5. Created minimal and maximal test fixtures with `StorageBucket` dependency and sample AndroidRoboTest (`MediumPhone.arm` on Android 30 with public sample APK `gs://cloud-test-lab-sample-apps/android/notepad/app-debug.apk`), recorded authentic HTTP golden logs against real GCP, and verified `TestFocusedMappers`, `TestCRDFieldPresenceInTestsForAlpha`, and `pkg/crd/template`.
- **Impact**: `TestingTestMatrix` direct controller, round-trip fuzzer, and E2E fixtures are fully implemented and verified against real GCP with clean validation (7/7 checks passed).

### [2026-12-10] TestingTestMatrix Greenfield Step 3 MockGCP and Alignment
- **Context**: Implementing MockGCP service and aligning logs with authentic real GCP golden logs for `TestingTestMatrix` (`testing.cnrm.cloud.google.com/v1alpha1`) (Issue #17644).
- **Problem**:
  1. No mock service existed for `testing.googleapis.com` or `google.devtools.testing.v1.TestExecutionService`.
  2. `TestingTestMatrix` is gRPC-based and uses server-generated IDs (`matrix-<id>`), initial state `VALIDATING`, and in real GCP transitions to `INVALID` with details (`INVALID_INPUT_APK`) after creation.
- **Solution**:
  1. Implemented `mockgcp/mocktesting` with `TestExecutionServiceServer` handling `CreateTestMatrix`, `GetTestMatrix`, and `CancelTestMatrix`.
  2. Handled defaulting on `Create`: `ClientInfo` defaults to `Unknown Client` when omitted, and `AndroidRoboTest.RoboMode` defaults to `ROBO_VERSION_1`.
  3. Stored state transitions for subsequent `GetTestMatrix` to match authentic real GCP responses (`INVALID` state with `INVALID_INPUT_APK`).
  4. Registered `mocktesting` in `mockgcp/register.go` and `config/tests/samples/create/harness.go`.
  5. Scoped normalizer `Previsit` in `mocktesting/normalize.go` to `testing.googleapis.com` and `google.devtools.testing.v1`.
  6. Generated `_http_mock.log` for both `testingtestmatrix-minimal` and `testingtestmatrix-maximal` fixtures.
  7. Verified `TestGoldenLogAlignment` (0 errors) and `./dev/ci/presubmits/tests-e2e-fixtures-suite testing` (2/2 passed). Real GCP golden logs and objects remained 100% untouched.
- **Impact**: `TestingTestMatrix` is fully supported in MockGCP with clean golden log alignment and verified CI presubmits.


