# HealthcareDataset MockGCP Learnings

## Overview
Aligned MockGCP behavior for `HealthcareDataset` (`healthcare.googleapis.com`) with real GCP APIs using test fixture `pkg/test/resourcefixture/testdata/basic/healthcare/v1alpha1/healthcaredataset/healthcaredatasetautogen`.

## Key Findings & Behaviors
1. **LRO Behavior on Dataset Creation**:
   - Real GCP returns an in-progress LRO on `POST .../datasets` with `name: "projects/${projectId}/locations/us-central1/datasets/healthcaredataset${uniqueId}/operations/${operationID}"` without `done: true` or `response` immediately populated.
   - Operations path `/v1/{prefix=**}/operations/{name}` was registered in `NewHTTPMux`.
   - `CreateProjectsLocationsDataset` was updated to generate operation name with `fqn` prefix and store it with `done: false`.

2. **Default Output Fields**:
   - Real GCP sets `satisfiesPzi: true` on created datasets.
   - MockGCP now sets `SatisfiesPzi: true` on dataset creation.

3. **Eventual Consistency / Initialization Delay**:
   - Real GCP returns a transient `404 Not Found` with message `"dataset not initialized"` on the first GET immediately following `POST /datasets`.
   - `MockService` tracks newly created datasets and returns this 404 on the initial GET to accurately emulate this real GCP behavior.
   - 404 responses for healthcare are formatted with `error.Errors = nil` to match real GCP ESF error payloads.

4. **Child Resource Alignment**:
   - Emulating real GCP's LRO and transient initialization delay on `HealthcareDataset` also perfectly aligned the dependency dataset creation in `HealthcareConsentStore` (`healthcareconsentstorebasic`), which had previously been using the old mock output.
