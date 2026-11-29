### 2026-11-29 Triaging Judgement Queue for VMMigrationTargetProject
- **Context**: Triaged `apis/vmmigration/judgement_queue.yaml` and finalized KRM types for `VMMigrationTargetProject` in `apis/vmmigration/v1alpha1`.
- **Learnings**:
  - `parent.ProjectAndLocationRef`: Inlined `*parent.ProjectAndLocationRef` to represent the parent GCP project and location hierarchy for `projects/{project}/locations/{location}/targetProjects/{target_project}`.
  - `spec.project` reference resolution: Proto message `TargetProject` has a field `string project = 2;` ("The target project ID (number) or project name."). `spec.project` is preserved as `*string` rather than a `ProjectRef` to avoid naming collisions and mapper confusion with the parent's `spec.projectRef` from `ProjectAndLocationRef`.
  - Client-specified ID: `CreateTargetProjectRequest` defines `string target_project_id = 2 [(google.api.field_behavior) = REQUIRED]`, confirming the resource ID is client-specified rather than server-generated.
  - Docs link: Removed unverified `resource-docs` link which was redirecting to the product landing page rather than a dedicated REST resource documentation page.
