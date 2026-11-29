### 2026-11-29 Triaging Judgement Queue for VMMigrationTargetProject
- **Context**: Triaged `apis/vmmigration/judgement_queue.yaml` and finalized KRM types for `VMMigrationTargetProject` in `apis/vmmigration/v1alpha1`.
- **Learnings**:
  - `parent.ProjectAndLocationRef`: Inlined `*parent.ProjectAndLocationRef` to represent the parent GCP project and location hierarchy for `projects/{project}/locations/{location}/targetProjects/{target_project}`.
  - `spec.project` reference resolution: Proto message `TargetProject` has a field `string project = 2;` ("The target project ID (number) or project name."). `spec.project` is preserved as `*string` rather than a `ProjectRef` to avoid naming collisions and mapper confusion with the parent's `spec.projectRef` from `ProjectAndLocationRef`.
  - Client-specified ID: `CreateTargetProjectRequest` defines `string target_project_id = 2 [(google.api.field_behavior) = REQUIRED]`, confirming the resource ID is client-specified rather than server-generated.
  - Docs link: Removed unverified `resource-docs` link which was redirecting to the product landing page rather than a dedicated REST resource documentation page.

### 2026-11-29 Direct Controller and E2E Fixtures for VMMigrationTargetProject
- **Context**: Implemented direct controller and recorded E2E fixtures for `VMMigrationTargetProject` in `pkg/controller/direct/vmmigration` and `pkg/test/resourcefixture/testdata/basic/vmmigration`.
- **Learnings**:
  - `location: global`: The GCP VM Migration API strictly enforces that `TargetProject` resources can only be created in the `global` location. Requests to create in regional locations (e.g. `us-central1`) fail with `failed precondition: can not create a TargetProject resource in any location but 'global'`.
  - `spec.project` format: The GCP API requires `project` to be the raw project ID matching `^[a-z][-a-z0-9]{4,28}[a-z0-9]$` and rejects `projects/<projectID>` format with a `BadRequest` error.
  - `UpdateTargetProject` body requirements: GCP requires the `project` field to be populated in the request body during `UpdateTargetProject` calls even when `updateMask` only targets `description`. `common.CompareGreenfieldSpec` generates the proto object with `project` preserved from the desired spec, allowing updates to succeed.

### 2026-11-29 MockGCP and Alignment for VMMigrationTargetProject
- **Context**: Implemented MockGCP CRUD operations and verified alignment for `VMMigrationTargetProject` in `mockgcp/mockvmmigration`.
- **Learnings**:
  - `VmMigrationServer` TargetProject methods: The GAPIC client and REST endpoints communicate with `GetTargetProject`, `CreateTargetProject`, `UpdateTargetProject`, and `DeleteTargetProject` on `VmMigrationServer`.
  - Operations metadata: `CreateTargetProject`, `UpdateTargetProject`, and `DeleteTargetProject` return LROs with `type.googleapis.com/google.cloud.vmmigration.v1.OperationMetadata`. `DeleteTargetProject` returns `type.googleapis.com/google.protobuf.Empty` as the response upon completion.
  - Harness support: Enabled `VMMigrationTargetProject` in `config/tests/samples/create/harness.go`. Both minimal and maximal fixtures pass `TestGoldenLogAlignment` and E2E mock runner cleanly.


