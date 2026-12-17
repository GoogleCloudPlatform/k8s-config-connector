### [2026-10-29] Greenfield Step 1b Judgement Triage for BigQueryAnalyticsHubQueryTemplate
- **Context**: Triaged judgement queue and finalized direct KRM types and identity for BigQueryAnalyticsHubQueryTemplate (issue #14666).
- **Problem**: QueryTemplate is a child resource of DataExchange with URL pattern `projects/{project}/locations/{location}/dataExchanges/{data_exchange}/queryTemplates/{query_template}`. The initial scaffolding had open entries for `identity-root-unknown`, guessed `dataExchangeRef`, and `location-or-parent-ref`. Additionally, `CreateQueryTemplateRequest` has `query_template_id` while `.name` was marked `OUTPUT_ONLY`.
- **Solution**: Replaced `ProjectRef`, `Location`, and guessed `DataExchangeRef` on `BigQueryAnalyticsHubQueryTemplateSpec` with a single immutable, required `ParentRef *BigQueryAnalyticsHubDataExchangeRef`. Confirmed `query_template_id` is client-specified so `BigQueryAnalyticsHubQueryTemplateIdentity` implements `identity.IdentityV2`. Regenerated types, identity, CRD, and verified fuzzer and controller tests.
- **Impact**: Clean single-parent hierarchy conforming to KCC direct conventions and ready for Step 2 controller reconciliation testing.

### [2026-10-30] Greenfield Step 2 Controller & Fixtures for BigQueryAnalyticsHubQueryTemplate
- **Context**: Greenfield direct controller, fuzzer, and real-GCP E2E fixtures for `BigQueryAnalyticsHubQueryTemplate` (#14699).
- **Problem**: During real-GCP recording:
  1. GCP rejected QueryTemplate creation under standard DataExchanges with "Query templates are only supported for data clean rooms." DataExchanges need `sharingEnvironmentConfig.dcrExchangeConfig` enabled to act as clean rooms.
  2. `routine` is mandatory on create, and GCP requires the routine name in `definitionBody` to match the QueryTemplate resource ID (e.g. `<resource_id>() AS (...)`).
  3. GCP requires `primaryContact` to equal the authenticated caller's email (`overseer-kcc-tester@${projectId}.iam.gserviceaccount.com`).
  4. GCP rejects updating `displayName`, `documentation`, and `proposer`. Furthermore, GCP drops `proposer` from read responses because it is deprecated in favor of `primaryContact`, causing `CompareGreenfieldSpec` to report a diff and try to update it.
- **Solution**:
  1. Exposed `sharingEnvironmentConfig.dcrExchangeConfig` on `BigQueryAnalyticsHubDataExchange` so test fixtures can create clean room exchanges.
  2. Crafted minimal and maximal fixtures with valid TVF routine definition bodies matching the template ID and authenticated primary contact.
  3. Relied on `CompareGreenfieldSpec`'s built-in `OUTPUT_ONLY` handling for `proposer` (marked output-only in protobuf), ensuring diff generation skips it without requiring a custom normalize hook.
- **Impact**: Clean real-GCP reconciliation and re-reconciliation without diffs or update failures. Future tests and controllers under Analytics Hub clean rooms can reference these requirements.

### [2026-12-11] Greenfield Step 1a Prepopulate for BigQueryAnalyticsHubSubscription
- **Context**: Prepopulated direct KRM types, identity, and judgement queue for BigQueryAnalyticsHubSubscription (issue #17808).
- **Details**:
  1. `Subscription` is defined in `google.cloud.bigquery.analyticshub.v1` with pattern `projects/{project}/locations/{location}/subscriptions/{subscription}`.
  2. The service defines `SubscribeListing` and `SubscribeDataExchange` rather than standard declarative `CreateSubscription`/`UpdateSubscription` RPCs, requiring `--allow-non-declarative` for `generate-types`.
  3. `LinkedDatasetMap` in `status.observedState` is mechanically generated as `map[string]Subscription_LinkedResource` and tracked in `apis/bigqueryanalyticshub/judgement_queue.yaml` with `reason: message-map-derived` for Step 1b triage. Allowlisted `bigqueryanalyticshubsubscriptions` in `knownInvalidCRDs` in `tests/apichecks/crds_test.go` due to empty object schema on `Subscription_LinkedResource`.
  4. Prepopulated `BigQueryAnalyticsHubSubscription` under `v1alpha1`, generated IdentityV2 and reference types, emitted open triage items in `judgement_queue.yaml`, and added `BigQueryAnalyticsHubSubscription` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.

### [2026-12-11] Greenfield Step 1b Judgement Triage for BigQueryAnalyticsHubSubscription
- **Context**: Triaged judgement queue and finalized direct KRM types and identity for BigQueryAnalyticsHubSubscription (issue #17845).
- **Details**:
  1. `Subscription` is a regional project-parented resource with pattern `projects/{project}/locations/{location}/subscriptions/{subscription}`. Replaced `ProjectRef` and `Location` in `BigQueryAnalyticsHubSubscriptionSpec` with inlined `*parent.ProjectAndLocationRef`.
  2. Added `ListingRef` (`*BigQueryAnalyticsHubListingRef`) and `DataExchangeRef` (`*BigQueryAnalyticsHubDataExchangeRef`) to `BigQueryAnalyticsHubSubscriptionSpec` to model the source resource being subscribed to. Implemented `identity.ServerGeneratedIdentity` (with acquire-only `spec.resourceID`) because `SubscribeListing` assigns a server-generated subscription ID while `SubscribeDataExchange` allows client-specified IDs.
  3. Evaluated `destinationDataset.datasetReference.datasetID` and `destinationDataset.datasetReference.projectID`: both are user-specified string parameters identifying the destination dataset to create for the subscriber, not references to existing GCP resources; marked `not-applicable`.
  4. Updated `LinkedDatasetMap` in `BigQueryAnalyticsHubSubscriptionObservedState` to use `Subscription_LinkedResourceObservedState`, properly exposing observed output fields (`linkedDataset`, `linkedPubsubSubscription`, `listing`) and resolving the empty object schema, allowing removal of `bigqueryanalyticshubsubscriptions` from `knownInvalidCRDs` in `tests/apichecks/crds_test.go`.

### [2026-12-11] Greenfield Step 2 Controller & Fixtures for BigQueryAnalyticsHubSubscription
- **Context**: Greenfield direct controller, fuzzer, and real-GCP E2E fixtures for `BigQueryAnalyticsHubSubscription` (#17886).
- **Details**:
  1. Handwrote mappers (`BigQueryAnalyticsHubSubscriptionSpec_FromProto`, `BigQueryAnalyticsHubSubscriptionSpec_ToProto`, `BigQueryAnalyticsHubSubscriptionObservedState_FromProto`, `BigQueryAnalyticsHubSubscriptionObservedState_ToProto`, `DestinationDataset_FromProto/ToProto`, `DestinationDatasetReference_FromProto/ToProto`, and `Subscription_LinkedResourceObservedState_FromProto/ToProto`) in `pkg/controller/direct/bigqueryanalyticshub/bigqueryanalyticshubsubscription_mapper.go`.
  2. Implemented `SubscribeListing` and `SubscribeDataExchange` in `Create()` using `analyticshubpb.SubscribeListingRequest` and `analyticshubpb.SubscribeDataExchangeRequest`. Server generates the subscription ID for `SubscribeListing`, which is extracted from the response and set on `a.id.Subscription`.
  3. Generated deterministic round-trip fuzzer with `generate-fuzzer --prepopulate-resource` and verified mapper round-tripping with `TestFocusedMappers`.
  4. Added minimal and maximal E2E fixtures with dependency hierarchy (`BigQueryDataset` -> `BigQueryAnalyticsHubDataExchange` -> `BigQueryAnalyticsHubListing` -> `BigQueryAnalyticsHubSubscription`).
  5. Enhanced `pkg/test/httplogreport/classifier/infer.go` to match primary mutations whose response body contains the server-generated subscription resource ID/externalRef, allowing `SubscribeListing` action requests to be classified as the primary creation mutation.
  6. Successfully recorded authentic HTTP logs and generated objects against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`.

### [2026-12-12] Greenfield Step 3 MockGCP & Alignment for BigQueryAnalyticsHubSubscription
- **Context**: Greenfield MockGCP implementation and golden HTTP log alignment for `BigQueryAnalyticsHubSubscription` (issue #17983).
- **Details**:
  1. Implemented CRUD methods for Subscription (`SubscribeListing`, `SubscribeDataExchange`, `GetSubscription`, `DeleteSubscription`) in `mockgcp/mockbigqueryanalyticshub/subscription.go`.
  2. Registered `mockbigqueryanalyticshub` with `mockgcpregistry` using `mockgcpregistry.Register(New)` and configured `/v1/{prefix=**}/operations/{name}` operations path in `NewHTTPMux`.
  3. Added `BigQueryAnalyticsHubSubscription` to the mock-supported GroupKinds in `config/tests/samples/create/harness.go`.
  4. Handled server-generated subscription IDs, canonicalized project number formatting on GET responses, and normalized volatile timestamps and operation names in `mockgcp/mockbigqueryanalyticshub/normalize.go`.
  5. Updated `NormalizeDynamicIDs` in `pkg/cais/caistesting/testing.go` to normalize server-generated subscription IDs in `_identities.yaml` consistently.
  6. Generated and aligned `_http_mock.log` for both minimal and maximal fixtures with zero golden diffs and verified clean passes across all bigqueryanalyticshub fixtures.


