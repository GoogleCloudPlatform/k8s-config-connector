### [2026-12-11] CommerceProducer Service-Generated ID and Producer Portal Onboarding
- **Context**: Implementing Greenfield direct controller and fuzzer for `CommerceProducerPrivateOffer` (Issue #17887).
- **Problem**: 
  1. `CommerceProducerPrivateOffer` IDs are server-assigned UUIDs (GCP returns 400 if `GetPrivateOffer` is requested with a non-UUID name like `commerceproducerprivateoffer-${uniqueId}`).
  2. The proto fields `amended_private_offer` and `amended_standard_offer` (as well as `sku`) are references located inside protobuf `oneof` fields (`amended_offer` and `target`). The mapper generator previously generated `out.AmendedPrivateOffer = ...` rather than wrapping the assigned reference in the oneof interface struct `out.AmendedOffer = &pb.PrivateOffer_SingleProductOffer_AmendedPrivateOffer{...}`.
  3. Real GCP API calls to create private offers require the GCP project to have completed Producer Portal onboarding and have published marketplace products; otherwise GCP returns 400 `PRIVATE_OFFER_ONBOARDING_INCOMPLETE`.
- **Solution**:
  1. Updated `CommerceProducerPrivateOfferIdentity` and controller to follow the service-generated ID pattern (`HasIdentitySpecified()` guard in `Find()`, avoid falling back to `metadata.name` in spec identity, and omitting `resource.Name` in `Create()` per Rule 3).
  2. Enhanced `dev/tools/controllerbuilder/pkg/codegen/mappergenerator.go` to wrap reference fields in their corresponding oneof struct when the target proto field belongs to a oneof.
  3. Created minimal and maximal fixtures and verified round-trip mappers with `TestFocusedMappers`.
- **Impact**: Enables smooth controller reconciliation and round-trip fuzzing for `CommerceProducerPrivateOffer`.
