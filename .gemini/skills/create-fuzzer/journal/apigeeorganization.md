# Fuzzer Journal: ApigeeOrganization (NoProto KRM Fuzzer)

This journal captures learnings from implementing the round-trip KRM fuzzer for `ApigeeOrganization`.

## Observations and Learnings

### 1. OpenAPI / REST-based Service Client (`google.golang.org/api`)
`ApigeeOrganization` is managed via the REST client `google.golang.org/api/apigee/v1`. The API representation of an organization is `GoogleCloudApigeeV1Organization`.

### 2. Brownfield Top-Level Status vs ObservedState
- `ApigeeOrganization` is a brownfield resource migrated from DCL (`dcl2crd: "true"`).
- In DCL-migrated resources, status fields (`billingType`, `caCertificate`, `createdAt`, `environments`, `expiresAt`, `lastModifiedAt`, `projectId`, `state`, `subscriptionType`) are located directly on `ApigeeOrganizationStatus` rather than nested under `status.observedState`.
- Implemented `ApigeeOrganizationStatus_FromAPI` and `ApigeeOrganizationStatus_ToAPI` mapping to/from `krm.ApigeeOrganizationStatus`, registered via `NewKRMTypedFuzzer_NoProto`.

### 3. Parent Message Registration for Nested Spec Sub-structs
- `addonsConfig` is a nested message containing sub-configs (`advancedApiOpsConfig` and `monetizationConfig`).
- When registering subfields like `f.SpecField(".AddonsConfig.AdvancedApiOpsConfig")`, the parent struct `f.SpecField(".AddonsConfig")` must also be registered as a `SpecField`.
- Without registering `.AddonsConfig`, the Status round-trip fuzzer would instantiate an empty `AddonsConfig: &api.GoogleCloudApigeeV1AddonsConfig{}` in `p1` which gets stripped during `Status_ToAPI` (since status does not map `AddonsConfig`), causing a diff.

### 4. Normalization of Map-Like Repeated Properties (`FilterSpec`)
- In KRM, `properties` is modeled as `map[string]string`.
- In the Apigee REST API, properties are represented as `*api.GoogleCloudApigeeV1Properties` containing a slice `Property []*api.GoogleCloudApigeeV1Property`.
- Because map iteration is non-deterministic and the random filler can generate duplicate keys or unsorted order, `FilterSpec` deduplicates properties by name and sorts them lexicographically, matching `ApigeeOrganizationProperties_ToAPI`.

### 5. Reference Fields and Primitive Types
- `authorizedNetworkRef` (`*computerefs.ComputeNetworkRef`) maps to `AuthorizedNetwork` (string).
- `runtimeDatabaseEncryptionKeyRef` (`*kmsv1beta1.KMSCryptoKeyRef`) maps to `RuntimeDatabaseEncryptionKeyName` (string).
- `projectRef` (`*refs.ProjectRef`) represents the parent project in the creation URL (`parent=projects/{project}`), while `status.projectId` maps to output-only `.ProjectId`.
- Required primitive fields `AnalyticsRegion` and `RuntimeType` in KRM Spec use non-pointer `string` values, which roundtrip directly with the string fields on the API struct.
