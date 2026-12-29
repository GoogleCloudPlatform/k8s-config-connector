// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package e2e

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture"
	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	crdSpecResourceIDOnce   sync.Once
	crdHasSpecResourceIDMap map[schema.GroupKind]bool
)

func initCRDSpecResourceIDMap() {
	crdHasSpecResourceIDMap = make(map[schema.GroupKind]bool)
	crds, err := crdloader.LoadCRDs()
	if err != nil {
		return
	}
	for _, crd := range crds {
		gk := schema.GroupKind{Group: crd.Spec.Group, Kind: crd.Spec.Names.Kind}
		for _, version := range crd.Spec.Versions {
			if version.Schema != nil && version.Schema.OpenAPIV3Schema != nil {
				if specProp, ok := version.Schema.OpenAPIV3Schema.Properties["spec"]; ok {
					if _, ok := specProp.Properties["resourceID"]; ok {
						crdHasSpecResourceIDMap[gk] = true
					}
				}
			}
		}
	}
}

func crdHasSpecResourceID(gvk schema.GroupVersionKind) bool {
	crdSpecResourceIDOnce.Do(initCRDSpecResourceIDMap)
	return crdHasSpecResourceIDMap[gvk.GroupKind()]
}

// acquireSingletonKinds lists resources that are singletons, parent-embedded settings, or lack
// an independent CRUD lifecycle, and cannot be abandoned and re-acquired like normal resources.
var acquireSingletonKinds = map[string]string{
	"APIHubStyleGuide":                       "singleton resource without independent lifecycle",
	"APIQuotaAdjusterSettings":               "singleton resource without independent lifecycle",
	"AdvisoryNotificationsSetting":           "singleton resource without independent lifecycle",
	"AppEngineServiceSplitTraffic":           "singleton / update-only resource",
	"ArtifactRegistryProjectSettings":        "singleton resource without independent lifecycle",
	"BigtableMemoryLayer":                    "singleton resource without independent lifecycle",
	"BinaryAuthorizationPolicy":              "singleton resource without independent lifecycle",
	"BillingProjectBillingInfo":              "singleton resource without independent lifecycle",
	"CCInsightsEncryptionSpec":               "singleton resource without independent lifecycle",
	"CCInsightsSetting":                      "singleton resource without independent lifecycle",
	"CloudTasksCMEKConfig":                   "singleton resource without independent lifecycle",
	"ComputeGlobalFrontendSetting":           "singleton resource without independent lifecycle",
	"ComputeInstanceSetting":                 "singleton resource without independent lifecycle",
	"ComputeInstanceSettings":                "singleton resource without independent lifecycle",
	"ComputePreviewFeature":                  "singleton / update-only resource",
	"ComputeProjectMetadata":                 "singleton resource without independent lifecycle",
	"ComputeSharedVPCHostProject":            "singleton resource without independent lifecycle",
	"ComputeSharedVPCServiceProject":         "singleton resource without independent lifecycle",
	"ComputeSnapshotSetting":                 "singleton resource without independent lifecycle",
	"ConfigAutoMigrationConfig":              "singleton resource without independent lifecycle",
	"ConfigDeploymentAutoMigrationConfig":    "singleton resource without independent lifecycle",
	"DataLineageConfig":                      "singleton resource without independent lifecycle",
	"DataplexContent":                        "singleton / update-only resource",
	"DataplexEnvironment":                    "singleton / update-only resource",
	"DialogflowCXAgentGenerativeSettings":    "singleton resource without independent lifecycle",
	"DialogflowCXGenerativeSetting":          "singleton resource without independent lifecycle",
	"EventarcGoogleChannelConfig":            "singleton resource without independent lifecycle",
	"IdentityPlatformConfig":                 "singleton resource without independent lifecycle",
	"KMSAutokeyConfig":                       "singleton resource without independent lifecycle",
	"LoggingCMEKSetting":                     "singleton resource without independent lifecycle",
	"LoggingSetting":                         "singleton resource without independent lifecycle",
	"ManagedKafkaConsumerGroup":              "singleton / update-only resource",
	"MigrationCenterSetting":                 "singleton resource without independent lifecycle",
	"MigrationCenterSettings":                "singleton resource without independent lifecycle",
	"ModelArmorFloorSetting":                 "singleton resource without independent lifecycle",
	"ObservabilitySetting":                   "singleton resource without independent lifecycle",
	"ReCAPTCHAEnterprisePolicy":              "singleton resource without independent lifecycle",
	"RetailAttributesConfig":                 "singleton resource without independent lifecycle",
	"RetailCompletionConfig":                 "singleton resource without independent lifecycle",
	"RetailGenerativeQuestionsFeatureConfig": "singleton resource without independent lifecycle",
	"SpeechConfig":                           "singleton resource without independent lifecycle",
	"StorageIntelligenceConfig":              "singleton resource without independent lifecycle",
	"VMwareEngineDNSBindPermission":          "singleton resource without independent lifecycle",
}

// acquireExceptions contains kinds that fail TestAcquire for reasons other than externalRef,
// mapped to an explanation, following the ratcheting.go pattern.
var acquireExceptions = map[string]string{
	"AIPlatformAgentAnomalyDetectionScope":  "status.observedState.state populated after acquire",
	"AIPlatformBatchPredictionJob":          "asynchronous job; status.observedState populated after execution completes",
	"AIPlatformHyperparameterTuningJob":     "asynchronous job; status.observedState.startTime populated after start",
	"AIPlatformModel":                       "status.observedState version fields populated after acquire",
	"AIPlatformModelMonitor":                "status.observedState populated after acquire",
	"AIPlatformNasJob":                      "asynchronous job; status.observedState populated after execution completes",
	"AIPlatformRAGCorpus":                   "status.observedState populated after acquire",
	"APIGatewayAPIConfig":                   "status.name uses project ID on create vs project number on acquire",
	"APIHubAPI":                             "direct controller does not populate status on Update without diffs",
	"APIHubDeployment":                      "direct controller does not populate status on Update without diffs",
	"AlloyDBUser":                           "POST users endpoint used for user update/creation in Terraform controller",
	"BatchJob":                              "direct controller does not populate status on Update without diffs",
	"BigLakeDatabase":                       "direct controller does not populate status on Update without diffs",
	"BigLakeHiveCatalog":                    "status.observedState.replicas populated on acquire",
	"BigLakeIcebergCatalog":                 "status.observedState options and replicas populated on acquire",
	"BigQueryAnalyticsHubSubscription":      "status.observedState.linkedDatasetMap populated after acquire",
	"BigQueryConnectionConnection":          "status.observedState.aws.accessRole.identity populated on create but not on acquire",
	"BigQueryModel":                         "status.observedState.location returned by Get but not Patch; status differs after acquire",
	"BigQueryReservationBIReservation":      "status.observedState.updateTime populated after acquire",
	"BillingBudgetsBudget":                  "POST budgets endpoint used on acquire in DCL controller",
	"CCInsightsIssueModel":                  "background model training updates status.observedState.issueCount",
	"CCInsightsView":                        "direct controller does not populate status on Update without diffs",
	"CESDeployment":                         "status.observedState.etag populated on create but not on acquire",
	"CloudDeployRelease":                    "asynchronous rendering populates status.observedState.targetArtifacts",
	"CloudSecurityComplianceCloudControl":   "direct controller does not populate status on Update without diffs",
	"CloudSecurityComplianceFramework":      "direct controller does not populate status on Update without diffs",
	"ColabRuntime":                          "status.observedState fields populated after acquire",
	"ColabRuntimeTemplate":                  "status.observedState timestamps populated on acquire",
	"ComposerEnvironment":                   "Terraform controller generates dynamic environment config URIs",
	"ComputeImage":                          "direct controller computes diff on sourceDisk and storageLocations during acquire (#16243)",
	"ComputeInstance":                       "direct controller computes diff on metadata and scheduling during acquire (#17309)",
	"ConfigDeploymentGroup":                 "direct controller does not populate status on Update without diffs",
	"DataCatalogTag":                        "status.observedState.templateDisplayName populated on create but not on acquire",
	"DataflowFlexTemplateJob":               "cannot be acquired without status.jobId; controller launches a new job from template",
	"DataflowJob":                           "cannot be acquired without status.jobId; controller launches a new job from template",
	"DataplexEncryptionConfig":              "asynchronous KMS encryption updates status.observedState.failureDetails",
	"DataprocBatch":                         "direct controller does not populate status on Update without diffs",
	"DataprocJob":                           "cannot be acquired without status.jobId; controller fails with 409 already exists",
	"DeviceStreamingSession":                "direct controller does not populate status on Update without diffs",
	"DialogflowConversationProfile":         "status.observedState.createTime populated after acquire",
	"DiscoveryEngineDataStore":              "direct controller does not populate status on Update without diffs",
	"DiscoveryEngineDataStoreTargetSite":    "server-generated ID cannot be specified for acquisition",
	"DiscoveryEngineLicenseConfig":          "direct controller does not populate status on Update without diffs",
	"DiscoveryEngineSampleQuerySet":         "direct controller does not populate status on Update without diffs",
	"DiscoveryEngineSitemap":                "status.observedState.createTime populated on create but not on acquire",
	"DiscoveryEngineWidgetConfig":           "status.observedState.collectionComponents populated after acquire",
	"EventarcChannel":                       "direct controller does not populate status on Update without diffs",
	"EventarcGoogleAPISource":               "direct controller does not populate status on Update without diffs",
	"FirestoreField":                        "status.observedState.indexConfig ancestorField path normalization differs",
	"IAMServiceAccountKey":                  "cannot be acquired; private key only returned on creation and import is not supported",
	"KMSImportJob":                          "resource created asynchronously as PENDING_GENERATION; status.observedState populated with attestation only after ACTIVE",
	"LiveStreamDVRSession":                  "status.observedState.dvrManifests populated after acquire",
	"MigrationCenterGroup":                  "direct controller does not populate status on Update without diffs",
	"NetAppBackupPolicy":                    "direct controller does not populate status on Update without diffs",
	"NetworkConnectivityGroup":              "status.observedState.routeTable uses project ID vs project number",
	"NetworkSecurityAuthzPolicy":            "direct controller does not populate status on Update without diffs",
	"NetworkSecurityDNSThreatDetector":      "direct controller does not populate status on Update without diffs",
	"NetworkSecurityFirewallEndpoint":       "direct controller does not populate status on Update without diffs",
	"NetworkSecurityInterceptEndpointGroup": "direct controller does not populate status on Update without diffs",
	"NetworkSecurityMirroringEndpointGroup": "direct controller does not populate status on Update without diffs",
	"NetworkSecuritySecurityProfile":        "direct controller does not populate status on Update without diffs",
	"NetworkSecuritySecurityProfileGroup":   "direct controller does not populate status on Update without diffs",
	"NetworkServicesServiceBinding":         "direct controller does not populate status on Update without diffs",
	"NotebookInstance":                      "direct controller computes diff on metadata during acquire",
	"OSLoginSSHPublicKey":                   "server-generated fingerprint in ID; cannot be acquired without status.externalRef (#18831)",
	"RecaptchaEnterpriseKey":                "direct controller does not populate status on Update without diffs",
	"RunInstance":                           "status.observedState.terminalCondition populated after acquire",
	"SaaSServiceMgmtRollout":                "status.observedState timestamps populated on acquire",
	"SaaSServiceMgmtSaaS":                   "status.observedState timestamps populated on acquire",
	"SaaSServiceMgmtTenant":                 "status.observedState timestamps populated on acquire",
	"SaaSServiceMgmtUnitKind":               "status.observedState timestamps populated on acquire",
	"SaasServiceMgmtRelease":                "status.observedState timestamps populated on acquire",
	"SecretManagerSecret":                   "direct controller does not populate status on Update without diffs",
	"SecurityCenterBigQueryExport":          "direct controller does not populate status on Update without diffs",
	"ServiceIdentity":                       "GCP Service Usage API only provides generateServiceIdentity mutation endpoint and no GET/read endpoint (#18988)",
	"ServiceManagementService":              "status.observedState.sourceInfo populated after acquire",
	"SpannerInstance":                       "direct controller does not populate status on Update without diffs",
	"SpannerInstanceConfig":                 "direct controller does not populate status on Update without diffs",
	"StorageBucket":                         "Terraform controller does not clear status.observedState.softDeletePolicy.effectiveTime on update",
	"TasksQueue":                            "direct controller does not populate status on Update without diffs",
	"TestingTestMatrix":                     "status.observedState.extendedInvalidMatrixDetails populated after acquire",
	"VertexAIExampleStore":                  "direct controller does not populate status on Update without diffs",
	"VertexAIFeatureOnlineStore":            "direct controller does not populate status on Update without diffs",
	"VertexAIFeaturestore":                  "status.observedState fields populated after acquire",
	"VertexAIMetadataStore":                 "direct controller does not populate status on Update without diffs",
	"WorkflowsWorkflow":                     "direct controller does not populate status on Update without diffs",
	"WorkstationCluster":                    "direct controller does not populate status on Update without diffs",
}

// acquireFixtureOverrides maps a resource kind to a specific fixture name or TestKey,
// overriding the automatic fixture selection algorithm when needed.
var acquireFixtureOverrides = map[string]string{
	// Kind -> fixture name or testKey
}

// getAcquireSkipReason returns true and the reason if a resource kind should be skipped in TestAcquire.
func getAcquireSkipReason(kind string) (bool, string) {
	if reason, ok := acquireSingletonKinds[kind]; ok {
		return true, fmt.Sprintf("singleton: %s", reason)
	}
	if reason, ok := acquireExceptions[kind]; ok {
		return true, fmt.Sprintf("exception: %s", reason)
	}
	return false, ""
}

// fixtureNameTier returns the ranking tier for a fixture name relative to the kind.
// Tier 1: fixture named after the kind (case-insensitive exact match)
// Tier 2: fixture name contains "basic"
// Tier 3: fixture name contains "minimal"
// Tier 4: other names
func fixtureNameTier(fixtureName, kind string) int {
	cleanName := strings.ToLower(fixtureName)
	cleanKind := strings.ToLower(kind)
	if cleanName == cleanKind {
		return 1
	}
	if strings.Contains(cleanName, "basic") {
		return 2
	}
	if strings.Contains(cleanName, "minimal") {
		return 3
	}
	return 4
}

// compareAcquireCandidate compares two candidate fixtures for the same kind:
// 1. A fixture that has update.yaml comes first.
// 2. The fixture named after the kind, then basic / minimal.
// 3. The shortest name, then alphabetical.
func compareAcquireCandidate(a, b resourcefixture.ResourceFixture, kind string) bool {
	hasUpdateA := len(a.Update) > 0
	hasUpdateB := len(b.Update) > 0
	if hasUpdateA != hasUpdateB {
		return hasUpdateA
	}

	tierA := fixtureNameTier(a.Name, kind)
	tierB := fixtureNameTier(b.Name, kind)
	if tierA != tierB {
		return tierA < tierB
	}

	if len(a.Name) != len(b.Name) {
		return len(a.Name) < len(b.Name)
	}
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.TestKey < b.TestKey
}

// selectAcquireFixtures selects exactly one fixture per kind, picking only from
// pkg/test/resourcefixture/testdata/basic/, and honoring any entries in acquireFixtureOverrides.
func selectAcquireFixtures(fixtures []resourcefixture.ResourceFixture) []resourcefixture.ResourceFixture {
	// Filter to basic fixtures only
	basicFixturesByKind := make(map[string][]resourcefixture.ResourceFixture)
	for _, f := range fixtures {
		if f.Type != resourcefixture.Basic && !strings.HasPrefix(f.TestKey, "basic/") {
			continue
		}
		kind := f.GVK.Kind
		basicFixturesByKind[kind] = append(basicFixturesByKind[kind], f)
	}

	var selected []resourcefixture.ResourceFixture
	for kind, candidates := range basicFixturesByKind {
		if len(candidates) == 0 {
			continue
		}

		// Check for override
		if override, ok := acquireFixtureOverrides[kind]; ok {
			var match *resourcefixture.ResourceFixture
			for _, c := range candidates {
				if c.Name == override || c.TestKey == override || strings.HasSuffix(c.TestKey, "/"+override) {
					cCopy := c
					match = &cCopy
					break
				}
			}
			if match != nil {
				selected = append(selected, *match)
				continue
			}
		}

		// Sort candidates by selection criteria
		sort.Slice(candidates, func(i, j int) bool {
			return compareAcquireCandidate(candidates[i], candidates[j], kind)
		})

		selected = append(selected, candidates[0])
	}

	// Sort selected fixtures by TestKey for deterministic test order
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].TestKey < selected[j].TestKey
	})

	return selected
}

// isCreateRequest returns true if an HTTP/gRPC request represents resource creation.
func isCreateRequest(event *test.LogEntry) bool {
	if isReadOnlyRequest(event) {
		return false
	}
	if event.Request.Method == "GRPC" {
		return strings.Contains(event.Request.URL, "/Create") ||
			strings.Contains(event.Request.URL, "/BatchCreate") ||
			strings.Contains(event.Request.URL, "/Subscribe")
	}

	rawURL := event.Request.URL
	var path string
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Path != "" {
		path = parsed.Path
	} else {
		path = rawURL
		if idx := strings.Index(path, "://"); idx != -1 {
			path = path[idx+3:]
			if slashIdx := strings.Index(path, "/"); slashIdx != -1 {
				path = path[slashIdx:]
			}
		}
		if qIdx := strings.Index(path, "?"); qIdx != -1 {
			path = path[:qIdx]
		}
	}

	// Custom methods containing ':' in the path
	if strings.Contains(path, ":") {
		// Custom actions that represent creation
		if strings.Contains(path, ":batchCreate") ||
			strings.Contains(path, ":subscribe") ||
			strings.Contains(path, ":setUpDataConnector") {
			return true
		}
		// Other custom actions (e.g. :setIamPolicy, :batchGet, :search) are not Create requests
		return false
	}

	if event.Request.Method == "PUT" {
		// Specific known PUT create endpoints
		if strings.Contains(path, "/topics/") ||
			strings.Contains(path, "/subscriptions/") ||
			strings.Contains(path, "/schemas/") ||
			(strings.Contains(path, "/config") && strings.Contains(rawURL, "managedkafka")) {
			return true
		}
		return false
	}

	if event.Request.Method == "POST" {
		// Non-create POST endpoints (reads, waits, updates, etc.)
		if strings.HasSuffix(path, "/wait") || (strings.Contains(path, "/operations/") && strings.HasSuffix(path, "/wait")) {
			return false
		}
		if strings.HasSuffix(path, "/agent") { // Dialogflow agent lookup
			return false
		}
		lastSegment := path
		if idx := strings.LastIndex(path, "/"); idx != -1 {
			lastSegment = path[idx+1:]
		}
		if strings.HasPrefix(lastSegment, "list") ||
			strings.HasPrefix(lastSegment, "update") ||
			strings.HasPrefix(lastSegment, "get") ||
			strings.HasPrefix(lastSegment, "query") ||
			strings.HasPrefix(lastSegment, "search") ||
			strings.HasPrefix(lastSegment, "set") {
			return false
		}
		return true
	}

	return false
}

// runAcquirePhase executes the Abandon and Acquire phases on the primary resource only,
// after Create and Update have finished and before deletion.
func runAcquirePhase(ctx context.Context, t *testing.T, h *create.Harness, opt *create.CreateDeleteTestOptions, fixture resourcefixture.ResourceFixture, options ScenarioOptions, uniqueID string) {
	primaryResource := opt.PrimaryResource
	if primaryResource == nil {
		t.Fatalf("FAIL: opt.PrimaryResource is nil")
	}

	// 1. Snapshot the primary object from the kube apiserver
	snapshot := &unstructured.Unstructured{}
	snapshot.SetGroupVersionKind(primaryResource.GroupVersionKind())
	id := types.NamespacedName{Namespace: primaryResource.GetNamespace(), Name: primaryResource.GetName()}
	if err := h.GetClient().Get(ctx, id, snapshot); err != nil {
		t.Fatalf("FAIL: failed to get primary resource before abandon: %v", err)
	}

	// 2. Snapshot status.externalRef for identity comparison and server-generated ID handling
	snapshotExternalRef, _, _ := unstructured.NestedString(snapshot.Object, "status", "externalRef")
	snapshotExternalRef = strings.TrimSpace(snapshotExternalRef)

	// 3. Abandon: set cnrm.cloud.google.com/deletion-policy: abandon, delete it, and wait until it's gone.
	if h.Events != nil {
		h.Events.SetPhase("ABANDON")
	}
	eventsBeforeAbandon := 0
	if h.Events != nil {
		eventsBeforeAbandon = len(h.Events.GetHTTPEvents())
	}

	patch := &unstructured.Unstructured{}
	patch.SetGroupVersionKind(primaryResource.GroupVersionKind())
	patch.SetNamespace(primaryResource.GetNamespace())
	patch.SetName(primaryResource.GetName())
	patch.SetAnnotations(map[string]string{
		k8s.DeletionPolicyAnnotation: k8s.DeletionPolicyAbandon,
	})
	if err := h.GetClient().Patch(ctx, patch, client.Apply, client.FieldOwner("kcc-test-abandon"), client.ForceOwnership); err != nil {
		t.Fatalf("FAIL: setting abandon annotation on %s/%s: %v", primaryResource.GetNamespace(), primaryResource.GetName(), err)
	}

	deleteOpts := create.CreateDeleteTestOptions{
		Create:        []*unstructured.Unstructured{primaryResource},
		DeleteInOrder: true,
	}
	create.DeleteResources(h, deleteOpts)

	if h.Events != nil {
		abandonEvents := h.Events.GetHTTPEvents()[eventsBeforeAbandon:]
		if len(abandonEvents) > 0 {
			t.Logf("warning: %d HTTP event(s) recorded during abandon of %s/%s", len(abandonEvents), primaryResource.GetNamespace(), primaryResource.GetName())
		}
	}

	// 4. Acquire: re-apply the last applied YAML (update.yaml, or create.yaml if there's no update).
	// Handle server-generated IDs by copying spec.resourceID or status.externalRef from the snapshot.
	var lastApplied *unstructured.Unstructured
	if len(opt.Updates) > 0 {
		lastApplied = opt.Updates[len(opt.Updates)-1]
	} else {
		lastApplied = primaryResource
	}

	acquireObj := lastApplied.DeepCopy()
	unstructured.RemoveNestedField(acquireObj.Object, "status")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "resourceVersion")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "uid")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "creationTimestamp")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "generation")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "managedFields")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "finalizers")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "deletionTimestamp")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "deletionGracePeriodSeconds")
	unstructured.RemoveNestedField(acquireObj.Object, "metadata", "selfLink")
	annotations := acquireObj.GetAnnotations()
	if annotations != nil {
		delete(annotations, k8s.DeletionPolicyAnnotation)
		acquireObj.SetAnnotations(annotations)
	}

	// Server-generated ID handling
	snapshotResourceID, _, _ := unstructured.NestedString(snapshot.Object, "spec", "resourceID")
	if snapshotResourceID != "" && crdHasSpecResourceID(acquireObj.GroupVersionKind()) {
		_ = unstructured.SetNestedField(acquireObj.Object, snapshotResourceID, "spec", "resourceID")
	} else {
		externalRef := snapshotExternalRef
		// Direct controllers should always expose and use status.externalRef.
		// Only legacy/Terraform controllers lack status.externalRef and need
		// fallbacks to status.name, status.selfLink, status.id, or status.policyId.
		if externalRef == "" {
			externalRef, _, _ = unstructured.NestedString(snapshot.Object, "status", "name")
		}
		if externalRef == "" {
			externalRef, _, _ = unstructured.NestedString(snapshot.Object, "status", "selfLink")
		}
		if externalRef == "" {
			externalRef, _, _ = unstructured.NestedString(snapshot.Object, "status", "id")
		}
		if externalRef == "" {
			externalRef, _, _ = unstructured.NestedString(snapshot.Object, "status", "policyId")
		}
		if externalRef != "" {
			tokens := strings.Split(externalRef, "/")
			lastSegment := tokens[len(tokens)-1]
			if lastSegment != acquireObj.GetName() && crdHasSpecResourceID(acquireObj.GroupVersionKind()) {
				_ = unstructured.SetNestedField(acquireObj.Object, lastSegment, "spec", "resourceID")
			}
		}
	}

	// Replace placeholders in spec.resourceID if any exist
	currentResourceID, _, _ := unstructured.NestedString(acquireObj.Object, "spec", "resourceID")
	if strings.Contains(currentResourceID, "${") {
		if snapshotResourceID != "" {
			_ = unstructured.SetNestedField(acquireObj.Object, snapshotResourceID, "spec", "resourceID")
		} else if snapshotExternalRef != "" {
			tokens := strings.Split(snapshotExternalRef, "/")
			_ = unstructured.SetNestedField(acquireObj.Object, tokens[len(tokens)-1], "spec", "resourceID")
		} else {
			// Direct controllers should always use externalRef.
			// Only legacy/Terraform controllers need fallbacks to status.selfLink, status.id, or status.policyId.
			selfLink, _, _ := unstructured.NestedString(snapshot.Object, "status", "selfLink")
			if selfLink != "" {
				tokens := strings.Split(selfLink, "/")
				_ = unstructured.SetNestedField(acquireObj.Object, tokens[len(tokens)-1], "spec", "resourceID")
			} else {
				id, _, _ := unstructured.NestedString(snapshot.Object, "status", "id")
				if id != "" {
					tokens := strings.Split(id, "/")
					_ = unstructured.SetNestedField(acquireObj.Object, tokens[len(tokens)-1], "spec", "resourceID")
				} else {
					policyId, _, _ := unstructured.NestedString(snapshot.Object, "status", "policyId")
					if policyId != "" {
						tokens := strings.Split(policyId, "/")
						_ = unstructured.SetNestedField(acquireObj.Object, tokens[len(tokens)-1], "spec", "resourceID")
					}
				}
			}
		}
	}

	var eventsBeforeAcquire int
	if h.Events != nil {
		h.Events.SetPhase("ACQUIRE")
		eventsBeforeAcquire = len(h.Events.GetHTTPEvents())
	}

	if opt.DoNotUseServerSideApplyForCreate {
		if err := h.GetClient().Create(ctx, acquireObj); err != nil {
			t.Fatalf("FAIL: error creating acquire resource %s/%s: %v", acquireObj.GetNamespace(), acquireObj.GetName(), err)
		}
	} else {
		if err := h.GetClient().Patch(ctx, acquireObj, client.Apply, client.FieldOwner("kcc-tests")); err != nil {
			t.Fatalf("FAIL: error applying acquire resource %s/%s: %v", acquireObj.GetNamespace(), acquireObj.GetName(), err)
		}
	}

	// Update opt so that final DeleteResources at the end of runScenario cleans up the acquired object
	for i, u := range opt.Create {
		if u.GroupVersionKind() == acquireObj.GroupVersionKind() && u.GetNamespace() == acquireObj.GetNamespace() && u.GetName() == acquireObj.GetName() {
			opt.Create[i] = acquireObj
		}
	}
	opt.PrimaryResource = acquireObj

	// Clear stale preGenerations so WaitForReady does not return early with generation match
	h.ClearPreGenerations()

	// Wait for Ready
	create.WaitForReady(h, create.DefaultWaitForReadyTimeout, acquireObj)

	// 5. Post-acquire checks
	acquired := &unstructured.Unstructured{}
	acquired.SetGroupVersionKind(acquireObj.GroupVersionKind())
	if err := h.GetClient().Get(ctx, id, acquired); err != nil {
		t.Fatalf("FAIL: failed to get acquired resource %s/%s from apiserver: %v", acquireObj.GetNamespace(), acquireObj.GetName(), err)
	}

	// 5a. Ready condition and observedGeneration
	conditions, ok, _ := unstructured.NestedSlice(acquired.Object, "status", "conditions")
	isReady := false
	if ok {
		for _, cond := range conditions {
			condMap, ok := cond.(map[string]any)
			if !ok {
				continue
			}
			if condMap["type"] == "Ready" && condMap["status"] == "True" {
				isReady = true
				break
			}
		}
	}
	if !isReady {
		t.Errorf("FAIL: acquired resource %s/%s (%v) is not Ready; conditions: %v",
			acquired.GetNamespace(), acquired.GetName(), acquired.GroupVersionKind(), conditions)
	}

	generation := acquired.GetGeneration()
	observedGen, found, _ := unstructured.NestedInt64(acquired.Object, "status", "observedGeneration")
	if !found || observedGen != generation {
		t.Errorf("FAIL: acquired resource %s/%s (%v) observedGeneration (%v) does not match generation (%v)",
			acquired.GetNamespace(), acquired.GetName(), acquired.GroupVersionKind(), observedGen, generation)
	}

	// 5b. No write requests while acquiring for direct controllers; report-only for TF/DCL
	if h.Events != nil {
		acquireEvents := h.Events.GetHTTPEvents()[eventsBeforeAcquire:]
		isDirect := !options.FallbackToOldController && (options.ForceDirectController || isDirectReconciler(acquired, h.GetClient()))
		if isDirect {
			for _, event := range acquireEvents {
				if !isReadOnlyRequest(event) {
					if isCreateRequest(event) {
						t.Errorf("FAIL: unexpected Create request to GCP while acquiring %s/%s: controller created a duplicate resource and left the original behind: %s %s",
							acquired.GetNamespace(), acquired.GetName(), event.Request.Method, event.Request.URL)
					} else {
						t.Errorf("FAIL: unexpected write request to GCP while acquiring %s/%s: %s %s",
							acquired.GetNamespace(), acquired.GetName(), event.Request.Method, event.Request.URL)
					}
				}
			}
		} else {
			for _, event := range acquireEvents {
				if !isReadOnlyRequest(event) {
					t.Logf("[REPORT ONLY] non-read-only request during acquire of %s/%s: %s %s",
						acquired.GetNamespace(), acquired.GetName(), event.Request.Method, event.Request.URL)
				}
			}
		}
	}

	// 5c. status.externalRef checks
	if !options.FallbackToOldController {
		AssertDirectStatusExternalRef(t, h.GetClient(), acquired)
	}

	// 5d. Status diff: fail when status after acquire differs from status before abandon,
	// ignoring fields that change on every run.
	snapshotCopy := snapshot.DeepCopy()
	acquiredCopy := acquired.DeepCopy()

	// Build service replacements from registered services and recorded events
	serviceReplacements := newObjectWalker(t)
	if services := h.RegisteredServices(); services != nil && h.Events != nil {
		allEvents := h.Events.GetHTTPEvents()
		for _, entry := range allEvents {
			services.ConfigureVisitor(entry.Request.URL, serviceReplacements)
		}
		for _, entry := range allEvents {
			services.Previsit(entry, serviceReplacements)
		}
	}

	folderID := h.FolderID()
	project := h.Project

	// Build KRM normalizer for each object before service replacements run
	// (matching runScenario and preserving any kind-specific pre-visit state)
	snapshotNormalizer := buildKRMNormalizer(t, snapshotCopy, project, folderID, uniqueID)
	if err := serviceReplacements.VisitUnstructured(snapshotCopy); err != nil {
		t.Fatalf("FAIL: error from service replacements on snapshot: %v", err)
	}
	if err := snapshotNormalizer.VisitUnstructured(snapshotCopy); err != nil {
		t.Fatalf("FAIL: error from normalizer on snapshot: %v", err)
	}

	acquiredNormalizer := buildKRMNormalizer(t, acquiredCopy, project, folderID, uniqueID)
	if err := serviceReplacements.VisitUnstructured(acquiredCopy); err != nil {
		t.Fatalf("FAIL: error from service replacements on acquired: %v", err)
	}
	if err := acquiredNormalizer.VisitUnstructured(acquiredCopy); err != nil {
		t.Fatalf("FAIL: error from normalizer on acquired: %v", err)
	}

	var snapshotStatus map[string]any
	if v, ok := snapshotCopy.Object["status"].(map[string]any); ok {
		snapshotStatus = v
	}
	var acquiredStatus map[string]any
	if v, ok := acquiredCopy.Object["status"].(map[string]any); ok {
		acquiredStatus = v
	}

	if snapshotStatus != nil {
		delete(snapshotStatus, "conditions")
		delete(snapshotStatus, "observedGeneration")
	}
	if acquiredStatus != nil {
		delete(acquiredStatus, "conditions")
		delete(acquiredStatus, "observedGeneration")
	}

	// Exclude fields that are only returned on creation by the GCP API and cannot be retrieved on acquire.
	if acquired.GetKind() == "SQLSSLCert" {
		if snapshotStatus != nil {
			delete(snapshotStatus, "privateKey")
			delete(snapshotStatus, "serverCaCert")
		}
		if acquiredStatus != nil {
			delete(acquiredStatus, "privateKey")
			delete(acquiredStatus, "serverCaCert")
		}
	}

	// TODO(#19701): Once #19701 is done, re-enable status.externalRef check unconditionally.
	// Leave out status.externalRef when the acquired value is empty.
	// A missing value is checked by AssertDirectStatusExternalRef (#19701).
	acquiredExternalRef, _, _ := unstructured.NestedString(acquired.Object, "status", "externalRef")
	if strings.TrimSpace(acquiredExternalRef) == "" {
		if snapshotStatus != nil {
			delete(snapshotStatus, "externalRef")
		}
		if acquiredStatus != nil {
			delete(acquiredStatus, "externalRef")
		}
	}

	if len(snapshotStatus) == 0 {
		snapshotStatus = nil
	}
	if len(acquiredStatus) == 0 {
		acquiredStatus = nil
	}

	diff := cmp.Diff(snapshotStatus, acquiredStatus)
	if diff != "" {
		t.Errorf("FAIL: status diff for %s/%s before abandon vs after acquire (-before +after):\n%s",
			acquired.GetNamespace(), acquired.GetName(), diff)
	}
}
