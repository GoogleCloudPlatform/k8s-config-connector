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

### [2026-11-28] Direct controller and E2E recording for TranscoderJobTemplate
- **Context**: Implementing Greenfield Step 2 (direct controller, fuzzer, and minimal/maximal E2E fixtures) for `TranscoderJobTemplate`.
- **Immutability & Update Semantics**: Transcoder API v1 does not provide an `UpdateJobTemplate` RPC (`JobTemplate`s are immutable in GCP). Attempting to mutate spec fields triggers a diff error from `CompareGreenfieldSpec`. Consequently, `update.yaml` is omitted from both minimal and maximal E2E fixtures.
- **API Create Validation**: GCP Transcoder API requires at least one elementary stream and one mux stream in `config`. For elementary audio streams with multi-channel audio (e.g., stereo `channelCount: 2`), GCP requires explicit mapping entries covering all output channels (`outputChannel: 0` and `outputChannel: 1`).
- **Deferred Resource Validation**: GCP Transcoder API does not check Secret Manager secret version existence or Cloud Storage bucket/URI existence at template creation time; validation is deferred until an actual job is submitted using the template.
- **YAML 1.1 Parsing Gotcha**: In overlay animations, coordinate key `y` in `xy: { "x": 0.1, "y": 0.1 }` must be quoted (`"y": 0.1`) in KRM YAML manifests to avoid YAML 1.1 interpreting unquoted `y:` as boolean `true: 0.1`.


