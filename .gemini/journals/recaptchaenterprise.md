### [2026-12-08] ReCAPTCHAEnterprisePolicy Prepopulation
- **Context**: Prepopulating `ReCAPTCHAEnterprisePolicy` direct KRM types, IdentityV2, and judgement queue.
- **Problem**: 
  1. `google.cloud.recaptchaenterprise.v1.Policy` was introduced in googleapis commit `28ba5d15234eff44241492ca72b135e1171fc537`, which is newer than the global `apis/git.versions` commit.
  2. The vendored Go client library `cloud.google.com/go/recaptchaenterprise/v2` was on `v2.26.0`, which did not yet define `pb.ChallengeRule` and other Policy protobuf types.
  3. `google.cloud.recaptchaenterprise.v1.ChallengeRule.NoChallengeOutcome` is an empty proto message in a oneof, which triggers `TestCRDObjectTypes` failure ("missing properties, additionalProperties, or x-kubernetes-preserve-unknown-fields").
- **Solution**: 
  1. Configured `apis/recaptchaenterprise/generate.sh` to compile googleapis proto commit `28ba5d15234eff44241492ca72b135e1171fc537` to `.build/googleapis-${PROTO_SHA}.pb` and passed `--proto-source-path` to `controllerbuilder`.
  2. Upgraded `cloud.google.com/go/recaptchaenterprise/v2` to `v2.29.1` using `go get`.
  3. Registered `recaptchaenterprisepolicies.recaptchaenterprise.cnrm.cloud.google.com` in `knownInvalidCRDs` in `tests/apichecks/crds_test.go` with `// GCP known pattern: Empty oneof option (spec.challengeRuleGroups[].challengeRules[].noChallenge)`.
- **Impact**: Step 1b and subsequent controller implementation can proceed with the updated types and protobuf bindings in place.

### [2026-12-08] ReCAPTCHAEnterprisePolicy Judgement Queue Triage & Finalization
- **Context**: Triaging `apis/recaptchaenterprise/judgement_queue.yaml` and finalizing direct KRM types and identity for `ReCAPTCHAEnterprisePolicy`.
- **Decisions**:
  1. `ReCAPTCHAEnterprisePolicy` is a singleton child resource of `RecaptchaEnterpriseKey` with resource name pattern `projects/{project}/keys/{key}/policy`.
  2. In accordance with the single-parent hierarchy rule (Case B of `PARENT_AND_IDENTITY.md`), `spec.projectRef` was removed and replaced with a required, immutable `spec.parentRef` referencing `recaptchaenterprisev1beta1.RecaptchaEnterpriseKeyRef`.
  3. `spec.resourceID` was removed as `ReCAPTCHAEnterprisePolicy` is a singleton resource under its parent key without an independent resource ID.
  4. The proto contains no server-generated output-only fields, so `observedState` was omitted from Status.
  5. The resource documentation link was updated to `https://docs.cloud.google.com/recaptcha/docs/reference/rest/v1/projects.keys/getPolicy`.
  6. Generated identity conformance tests in `recaptchaenterprisepolicy_identity_generated_test.go` and verified all tests in `apis/recaptchaenterprise/...` and `tests/apichecks/...` pass.

### [2026-12-08] ReCAPTCHAEnterprisePolicy Controller, Fuzzer, and Fixtures
- **Context**: Implementing direct controller, round-trip fuzzer, and E2E fixtures for `ReCAPTCHAEnterprisePolicy`.
- **Learnings**:
  1. In GCP reCAPTCHA Enterprise, `Policy` is only supported on **Universal keys** (`universalSettings`). Web keys (Score, Checkbox, etc.) return `INVALID_ARGUMENT: Policy is not supported for this key.`.
  2. To support `Policy` in KCC, `UniversalSettings` (`*KeyUniversalSettings`) was exposed in `RecaptchaEnterpriseKeySpec` (`v1beta1`) and mapped to `PlatformSettings: &pb.Key_UniversalSettings{}` in the direct controller.
  3. `Policy` is a singleton resource under a key without a separate `DeletePolicy` RPC (it is implicitly managed and destroyed with the parent key). Thus `Delete` removes finalizers without deleting GCP resources, and `ReCAPTCHAEnterprisePolicy` was added to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.


