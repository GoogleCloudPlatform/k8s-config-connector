### [2026-07-02] Correct service name mapping for TranscoderJob
- **Context**: Implementing `TranscoderJob` types, CRD, and IdentityV2 under `apis/transcoder/v1alpha1`.
- **Problem**: The issue specified the service as `google.cloud.transcoder.v1`, which did not match the actual package definition `google.cloud.video.transcoder.v1` in the Google APIs proto files. This caused the generator to fail to find the `Job` proto message with `failed to find the proto message google.cloud.transcoder.v1.Job: proto: not found`.
- **Solution**: Changed the `--service` parameter in `generate.sh` to `google.cloud.video.transcoder.v1`.
- **Impact**: The type generator successfully generated all KCC Go structures and CRDs, ensuring subsequent mapper and controller generation steps will use the correct GCP proto import paths.

### [2026-11-28] Finalize types, parent, and SecretManager reference for TranscoderJobTemplate
- **Context**: Triaging judgement queue and finalizing direct KRM types and identity for `TranscoderJobTemplate`.
- **Parent & Identity**: `TranscoderJobTemplate` is parented by project and location (`projects/{project}/locations/{location}/jobTemplates/{jobTemplate}`). Replaced `projectRef` and `location` with inlined `*parent.ProjectAndLocationRef`.
- **Labels Field**: Preserved `Labels` in `TranscoderJobTemplateSpec` per greenfield direct resource standards.
- **Reference Handling**: `spec.config.encryptions[].secretManagerKeySource.secretVersion` references a Secret Manager secret version (`projects/{project}/secrets/{secret_id}/versions/{version_number}`). Converted to `SecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef` with `+required`.
- **Deep Nesting & Shared Struct Isolation**: Because `TranscoderJob` uses `JobConfig` leniently while `TranscoderJobTemplate` uses `// +kcc:required-from-proto`, `JobConfigWithRequired`, `EncryptionWithRequired`, and `Encryption_SecretManagerSourceWithRequired` are maintained in `transcoderjobtemplate_types.go` to provide the customized reference chain without triggering planner collisions in `controllerbuilder`'s `splitMessages` or breaking CRD backward compatibility for `TranscoderJob`.

