# Securityposture Service Notes

- `SecurityposturePosture`:
  - Parent URL format is `organizations/{organization}/locations/{location}/postures/{posture}`. Kept `OrganizationRef` and `Location` in `SecurityposturePostureSpec` as no single shared parent reference covers organization+location.
  - Moved `Etag` from `SecurityposturePostureSpec` to `SecurityposturePostureObservedState`.
  - Moved `CustomConstraint` struct into `securitypostureposture_types.go` and converted `CustomConstraint.Name` (`*string`) to `CustomConstraintRef` (`*orgpolicyv1beta1.CustomConstraintRef`) referencing `OrgPolicyCustomConstraint`.
  - Confirmed `cannedConstraintID`, `policyID`, and `policySetID` are string identifiers/values rather than KCC resource references.
  - In direct controller, `UpdatePostureRequest` requires `RevisionId` (`revision_id`) which must be set from `a.actual.GetRevisionId()`.
  - `SecurityposturePosture` is an organization-level resource (`organizations/{organization}/locations/{location}/postures/{posture}`). Recording E2E fixtures against real GCP requires organization-level IAM permissions (`roles/securityposture.admin` or `securityposture.postures.*`) on the target organization; otherwise GCP returns 403 `IAM_PERMISSION_DENIED` (`securityposture.postures.get` / `securityposture.postures.create`).
  - Per GCP API specifications, state updates cannot be clubbed with updates to description or policySets. Maintaining `state: DRAFT` across `create.yaml` and `update.yaml` avoids this restriction during updates.
  - Live GCP Security Posture API `update_mask` only supports `[description, policy_sets, state]`; `annotations` is not supported in `update_mask` and is not returned in GET responses by the API, so `annotations` is excluded from test fixtures and retained in `alpha-missingfields.txt`.
  - Real GCP returns `categories`, `postureType`, and `findingCategory` in `Posture` payloads which are absent in the pinned googleapis proto descriptor; `google.cloud.securityposture.v1.Posture` is added to `discardUnknown` in `pkg/test/httplogreport/validator/protovalidate.go`.

- `SecurityposturePostureDeployment`:
  - Parent URL format is `organizations/{organization}/locations/{location}/postureDeployments/{posture_deployment}`. Kept `OrganizationRef` and `Location` in `SecurityposturePostureDeploymentSpec` as no single shared parent reference covers organization+location.
  - User-specified resource ID (`posture_deployment_id`) is supported in `CreatePostureDeploymentRequest`; `IdentityV2` interface implemented.
  - Moved `Etag` from `SecurityposturePostureDeploymentSpec` to `SecurityposturePostureDeploymentObservedState`.
  - Replaced `postureID` (`*string`) with `postureRef` (`*SecurityposturePostureRef`) referencing `SecurityposturePosture`.
  - Confirmed `postureRevisionID` is an 8-character hex string identifying the posture revision, not a reference to a separate KCC resource.
  - Retained `targetResource` as `*string` because it accepts polymorphic targets (`projects/{projectNumber}`, `folders/{folderNumber}`, or `organizations/{organizationNumber}`) which cannot be represented as a single typed reference; deferred in `refs_deferred.txt`.
  - Implemented custom mapper functions in `pkg/controller/direct/securityposture/mapper.go` for `SecurityposturePostureDeploymentSpec_FromProto` and `SecurityposturePostureDeploymentSpec_ToProto` to map `PostureRef` to/from proto `posture_id`.
  - In direct controller, normalized references with `common.NormalizeGreenfieldReferences` before `obj.GetIdentity` in `AdapterForObject`.
  - Added optimistic concurrency control in `PostureDeploymentAdapter.Update` by setting `resource.Etag = a.actual.GetEtag()`.
  - Verified 100% roundtrip fidelity via `FOCUS=SecurityposturePostureDeployment go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`.
  - Created minimal and maximal test fixtures under `pkg/test/resourcefixture/testdata/basic/securityposture/v1alpha1/securitypostureposturedeployment/` covering all spec fields (`organizationRef`, `location`, `targetResource`, `postureRef`, `postureRevisionID`, `description`, `annotations`), referencing pre-existing posture `example-standard` with fixed revision `337f68a9` via `spec.postureRef.external`.
  - **Omission of `update.yaml`**:
    - `update.yaml` is intentionally omitted from both minimal and maximal fixtures. On real GCP, `UpdatePostureDeployment` triggers a multi-hour asynchronous rollout that locks the `PostureDeployment` into an undeletable state (`INVALID_ARGUMENT: is not in expected state: invalid argument`), causing E2E tests to time out during synchronous reconciliation and teardown.
    - `CreatePostureDeployment` and `DeletePostureDeployment` without an intervening update complete in seconds.
    - All spec fields (`organizationRef`, `location`, `targetResource`, `postureRef`, `postureRevisionID`, `description`, `annotations`) are fully exercised in `securitypostureposturedeployment-maximal/create.yaml`.
  - **Sequential Recording against `cnrm-barni-2`**:
    - Real-GCP recording is executed sequentially against `GCP_PROJECT_ID=cnrm-barni-2` (`RECORD_AUDIT_PROBE=1 GCP_PROJECT_ID=cnrm-barni-2 ./hack/record-gcp ...`).
    - GCP restricts each target resource (`projects/{projectNumber}`) to at most one active `PostureDeployment` at a time. Running sequentially against `cnrm-barni-2` avoids 409 concurrency conflicts.
  - **Prerequisite Posture Dependency (`example-standard` with revision `337f68a9`)**:
    - The minimal and maximal test fixtures reference an external hardcoded posture `organizations/${TEST_ORG_ID}/locations/global/postures/example-standard` with fixed revision `337f68a9`.
    - This dependency cannot be instantiated in `dependencies.yaml` because:
      1. Deploying a posture requires the target posture to be in `state: ACTIVE` (postures in `DRAFT` state cannot be deployed).
      2. When an active posture is created or revised, GCP generates a non-deterministic 8-character hex string for `revision_id` (e.g., `337f68a9`).
      3. `SecurityposturePostureDeploymentSpec.PostureRevisionID` is a required string in the KRM spec. The KCC E2E test harness does not support runtime output-to-input variable substitution to pass a server-generated status field from a resource in `dependencies.yaml` into `spec.postureRevisionID` of `create.yaml`.
    - Therefore, `example-standard` with revision `337f68a9` is an out-of-band environment prerequisite in the test organization.
    - To create or verify this prerequisite posture in any test organization:
      ```bash
      # Create posture in draft state
      gcloud security-postures postures create example-standard \
        --organization="${TEST_ORG_ID}" \
        --location="global" \
        --description="Standard baseline posture for testing"

      # Deploy / extract the active revision ID
      gcloud security-postures postures describe example-standard \
        --organization="${TEST_ORG_ID}" \
        --location="global"
      ```
  - Removed all `SecurityposturePostureDeployment` entries from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - **Live GCP API Behavior & Execution Notes**:
    - `roles/securityposture.postureDeployer` was provisioned for `overseer-kcc-tester@cnrm-barni-4.iam.gserviceaccount.com` on organization `128653134652`.
    - **Single Deployment per Target Constraint**: GCP restricts each target resource (e.g., `projects/{projectNumber}`) to at most one `PostureDeployment` at a time. Attempting to create a second deployment on the same project returns `409 PostureDeployment on the given resource exists: already exists`.
    - **Updatable Fields Constraint**: GCP API only supports `[description, posture_id, posture_revision_id]` in `update_mask` for `SECURITY_POSTURE` type deployments. Attempting to update `annotations` returns `400 update_mask contains unsupported fields`. Kept `annotations` unchanged in `securitypostureposturedeployment-maximal/update.yaml`.
    - **Long-Running Update Latency**: When updating a posture deployment (`UpdatePostureDeployment`), GCP begins an asynchronous rollout (`verb: update`) that remains in progress (`done: false`) for an extended duration (>1 hour) while policy sets are re-evaluated across the target resource. While this operation is in flight, the resource cannot be updated again or deleted (`400 PostureDeployment is not in expected state`), preventing test runs from completing the synchronous update wait and delete lifecycle within standard test timeouts.
    - **Protobuf Schema Extension**: Real GCP returns `categories: ["GCP"]` and `postureType: "SECURITY_POSTURE"` on `PostureDeployment` GET responses, which are not defined in the vendored protobuf descriptor. Added `google.cloud.securityposture.v1.PostureDeployment` to `pkg/test/httplogreport/validator/protovalidate.go` to discard unknown fields during validation (matching `Posture`).
  - **MockGCP Implementation & Alignment**:
    - Implemented `GetPostureDeployment`, `CreatePostureDeployment`, `UpdatePostureDeployment`, `DeletePostureDeployment`, and `ListPostureDeployments` in `mockgcp/mocksecurityposture/posturedeployment.go`.
    - Real GCP omits `annotations` in GET and operation responses on PostureDeployment resources; MockGCP aligns with this behavior by not storing or returning `annotations` in responses.
    - Added `SecurityposturePostureDeployment` to `config/tests/samples/create/harness.go` supported GroupKinds for MockGCP.
    - Generated `_http_mock.log` files and verified 100% golden log alignment (`TestGoldenLogAlignment`) across minimal and maximal fixtures.

