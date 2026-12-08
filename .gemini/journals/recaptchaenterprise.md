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
