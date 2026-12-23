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

// acquireExceptions contains kinds that fail TestAcquire, mapped to a linked tracking issue
// or explanation, following the ratcheting.go pattern.
// When those issues are resolved, kinds should be removed from this map.
var acquireExceptions = map[string]string{
	"AIPlatformModelDeploymentMonitoringJob": "status.externalRef returns project number instead of project ID",
	"DataflowJob":                            "cannot be acquired without status.jobId; controller launches a new job from template",
	"IAMServiceAccountKey":                   "cannot be acquired; private key only returned on creation and import is not supported",

	// Issue #18833: Create() skips setting externalRef or returns before setting it (#19108)
	"NetworkConnectivityRegionalEndpoint":        "missing status.externalRef in Create() (#18833 / #19108)",
	"NetworkConnectivityServiceConnectionPolicy": "missing status.externalRef in Create() (#18833 / #19108)",
	"NetworkSecurityFirewallEndpointAssociation": "missing status.externalRef in Create() (#18833 / #19108)",
	"RedisClusterEndpoint":                       "missing status.externalRef in Create() (#18833 / #19108)",

	// Issue #18834: Update() never sets status.ExternalRef (legacy scaffolding bug) (#19108)
	"APIGatewayAPI":                     "missing status.externalRef in Update() (#18834 / #19108)",
	"ApigeeEndpointAttachment":          "missing status.externalRef in Update() (#18834 / #19108)",
	"ApigeeEnvgroup":                    "missing status.externalRef in Update() (#18834 / #19108)",
	"ApigeeEnvgroupAttachment":          "missing status.externalRef in Update() (#18834 / #19108)",
	"ApigeeInstance":                    "missing status.externalRef in Update() (#18834 / #19108)",
	"ApigeeInstanceAttachment":          "missing status.externalRef in Update() (#18834 / #19108)",
	"AppHubApplication":                 "missing status.externalRef in Update() (#18834 / #19108)",
	"AssetFeed":                         "missing status.externalRef in Update() (#18834 / #19108)",
	"BigLakeTable":                      "missing status.externalRef in Update() (#18834 / #19108)",
	"BigQueryAnalyticsHubDataExchange":  "missing status.externalRef in Update() (#18834 / #19108)",
	"BigQueryAnalyticsHubListing":       "missing status.externalRef in Update() (#18834 / #19108)",
	"BigQueryConnectionConnection":      "missing status.externalRef in Update() (#18834 / #19108)",
	"BigQueryDataTransferConfig":        "missing status.externalRef in Update() (#18834 / #19108)",
	"BigtableAppProfile":                "missing status.externalRef in Update() (#18834 / #19108)",
	"CloudBuildWorkerPool":              "missing status.externalRef in Update() (#18834 / #19108)",
	"CloudDeployDeliveryPipeline":       "missing status.externalRef in Update() (#18834 / #19108)",
	"CloudIdentityGroup":                "missing status.externalRef in Update() (#18834 / #19108)",
	"CloudIdentityMembership":           "missing status.externalRef in Update() (#18834 / #19108)",
	"ComputeFirewallPolicyRule":         "missing status.externalRef in Update() (#18834 / #19108)",
	"ComputeTargetTCPProxy":             "missing status.externalRef in Update() (#18834 / #19108)",
	"KMSImportJob":                      "missing status.externalRef in Update() (#18834 / #19108)",
	"OrgPolicyCustomConstraint":         "missing status.externalRef in Update() (#18834 / #19108)",
	"SecretManagerSecretVersion":        "missing status.externalRef in Update() (#18834 / #19108)",
	"SecureSourceManagerRepository":     "missing status.externalRef in Update() (#18834 / #19108)",
	"SpannerBackupSchedule":             "missing status.externalRef in Update() (#18834 / #19108)",
	"SpannerInstance":                   "missing status.externalRef in Update() (#18834 / #19108)",
	"StorageAnywhereCache":              "missing status.externalRef in Update() (#18834 / #19108)",
	"VertexAIMetadataStore":             "missing status.externalRef in Update() (#18834 / #19108)",
	"Workstation":                       "missing status.externalRef in Update() (#18834 / #19108)",
	"WorkstationCluster":                "missing status.externalRef in Update() (#18834 / #19108)",
	"WorkstationConfig":                 "missing status.externalRef in Update() (#18834 / #19108)",
	"APIKeysKey":                        "missing status.externalRef in Update() (#18834 / #19108)",
	"BatchJob":                          "missing status.externalRef in Update() (#18834 / #19108)",
	"BigLakeDatabase":                   "missing status.externalRef in Update() (#18834 / #19108)",
	"DataCatalogEntry":                  "missing status.externalRef in Update() (#18834 / #19108)",
	"DataCatalogEntryGroup":             "missing status.externalRef in Update() (#18834 / #19108)",
	"DataCatalogTag":                    "missing status.externalRef in Update() (#18834 / #19108)",
	"DataCatalogTagTemplate":            "missing status.externalRef in Update() (#18834 / #19108)",
	"DataplexEntryGroup":                "missing status.externalRef in Update() (#18834 / #19108)",
	"DataplexEntryType":                 "missing status.externalRef in Update() (#18834 / #19108)",
	"DataplexLake":                      "missing status.externalRef in Update() (#18834 / #19108)",
	"DataplexTask":                      "missing status.externalRef in Update() (#18834 / #19108)",
	"DataplexZone":                      "missing status.externalRef in Update() (#18834 / #19108)",
	"DataprocBatch":                     "missing status.externalRef in Update() (#18834 / #19108)",
	"DiscoveryEngineDataStore":          "missing status.externalRef in Update() (#18834 / #19108)",
	"DocumentAIProcessor":               "missing status.externalRef in Update() (#18834 / #19108)",
	"NetAppBackupPolicy":                "missing status.externalRef in Update() (#18834 / #19108)",
	"NetworkServicesServiceBinding":     "missing status.externalRef in Update() (#18834 / #19108)",
	"ReCAPTCHAEnterpriseFirewallPolicy": "missing status.externalRef in Update() (#18834 / #19108)",
	"SecurityCenterManagementEventThreatDetectionCustomModule": "missing status.externalRef in Update() (#18834 / #19108)",
	"ServiceNetworkingPeeredDNSDomain":                         "missing status.externalRef in Update() (#18834 / #19108)",
	"SpannerInstanceConfig":                                    "missing status.externalRef in Update() (#18834 / #19108)",
	"StorageFolder":                                            "missing status.externalRef in Update() (#18834 / #19108)",
	"TasksQueue":                                               "missing status.externalRef in Update() (#18834 / #19108)",
	"VertexAIFeaturestore":                                     "missing status.externalRef in Update() (#18834 / #19108)",
	"WorkflowsExecution":                                       "missing status.externalRef in Update() (#18834 / #19108)",
	"WorkflowsWorkflow":                                        "missing status.externalRef in Update() (#18834 / #19108)",

	// Issue #18835: Update() sets externalRef, but early returns (no-diff) skip it (#19108)
	"ComposerEnvironment":                   "missing status.externalRef in Update() (#18835 / #19108)",
	"IAPSettings":                           "missing status.externalRef in Update() (#18835 / #19108)",
	"ManagedKafkaCluster":                   "missing status.externalRef in Update() (#18835 / #19108)",
	"ManagedKafkaTopic":                     "missing status.externalRef in Update() (#18835 / #19108)",
	"SecretManagerSecret":                   "missing status.externalRef in Update() (#18835 / #19108)",
	"APIHubAPI":                             "missing status.externalRef in Update() (#18835 / #19108)",
	"APIHubDeployment":                      "missing status.externalRef in Update() (#18835 / #19108)",
	"BigtableBackup":                        "missing status.externalRef in Update() (#18835 / #19108)",
	"BigtableLogicalView":                   "missing status.externalRef in Update() (#18835 / #19108)",
	"CCInsightsView":                        "missing status.externalRef in Update() (#18835 / #19108)",
	"CloudSecurityComplianceCloudControl":   "missing status.externalRef in Update() (#18835 / #19108)",
	"CloudSecurityComplianceFramework":      "missing status.externalRef in Update() (#18835 / #19108)",
	"ComputeNetworkEdgeSecurityService":     "missing status.externalRef in Update() (#18835 / #19108)",
	"ConfigDeploymentGroup":                 "missing status.externalRef in Update() (#18835 / #19108)",
	"DeviceStreamingSession":                "missing status.externalRef in Update() (#18835 / #19108)",
	"DiscoveryEngineLicenseConfig":          "missing status.externalRef in Update() (#18835 / #19108)",
	"DiscoveryEngineSampleQuerySet":         "missing status.externalRef in Update() (#18835 / #19108)",
	"EventarcChannel":                       "missing status.externalRef in Update() (#18835 / #19108)",
	"EventarcGoogleAPISource":               "missing status.externalRef in Update() (#18835 / #19108)",
	"IAMDenyPolicy":                         "missing status.externalRef in Update() (#18835 / #19108)",
	"MigrationCenterGroup":                  "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecurityAuthzPolicy":            "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecurityDNSThreatDetector":      "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecurityFirewallEndpoint":       "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecurityInterceptEndpointGroup": "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecurityMirroringEndpointGroup": "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecuritySecurityProfile":        "missing status.externalRef in Update() (#18835 / #19108)",
	"NetworkSecuritySecurityProfileGroup":   "missing status.externalRef in Update() (#18835 / #19108)",
	"SecurityCenterBigQueryExport":          "missing status.externalRef in Update() (#18835 / #19108)",
	"VertexAIExampleStore":                  "missing status.externalRef in Update() (#18835 / #19108)",
	"VertexAIFeatureOnlineStore":            "missing status.externalRef in Update() (#18835 / #19108)",

	// Additional legacy direct controllers with missing externalRef in Update/Create (#19108)
	"GKEHubScopeRBACRoleBinding": "missing status.externalRef in Update() / Create() (#19108)",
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
			strings.HasPrefix(lastSegment, "search") {
			return false
		}
		return true
	}

	return false
}

type acquireResultRecord struct {
	Kind    string
	Fixture string
	Status  string // PASS, FAIL, SKIP
	Message string
}

var (
	acquireResultsLock sync.Mutex
	acquireResults     []acquireResultRecord
)

func recordAcquireResult(kind, fixture, status, msg string) {
	acquireResultsLock.Lock()
	defer acquireResultsLock.Unlock()
	acquireResults = append(acquireResults, acquireResultRecord{
		Kind:    kind,
		Fixture: fixture,
		Status:  status,
		Message: msg,
	})
}

func printAcquireSummary(t *testing.T) {
	acquireResultsLock.Lock()
	defer acquireResultsLock.Unlock()

	var passed, failed, skipped int
	var failDetails []string

	for _, r := range acquireResults {
		switch r.Status {
		case "PASS":
			passed++
		case "FAIL":
			failed++
			failDetails = append(failDetails, fmt.Sprintf("  - %s (%s): %s", r.Kind, r.Fixture, r.Message))
		case "SKIP":
			skipped++
		}
	}

	t.Logf("\n========================================\n        TestAcquire Results Summary     \n========================================")
	t.Logf("Total: %d, Passed: %d, Failed: %d, Skipped: %d", passed+failed+skipped, passed, failed, skipped)
	if len(failDetails) > 0 {
		t.Logf("Failures by kind:\n%s", strings.Join(failDetails, "\n"))
	}
	t.Logf("========================================")
}

// runAcquirePhase executes the Abandon and Acquire phases on the primary resource only,
// after Create and Update have finished and before deletion.
func runAcquirePhase(ctx context.Context, t *testing.T, h *create.Harness, opt *create.CreateDeleteTestOptions, fixture resourcefixture.ResourceFixture, options ScenarioOptions) {
	primaryResource := opt.PrimaryResource
	if primaryResource == nil {
		t.Fatalf("FAIL: opt.PrimaryResource is nil")
	}

	kind := primaryResource.GetKind()
	fixtureName := fixture.Name
	if options.FallbackToOldController {
		fixtureName += " (fallback)"
	}

	// 1. Snapshot the primary object from the kube apiserver
	snapshot := &unstructured.Unstructured{}
	snapshot.SetGroupVersionKind(primaryResource.GroupVersionKind())
	id := types.NamespacedName{Namespace: primaryResource.GetNamespace(), Name: primaryResource.GetName()}
	if err := h.GetClient().Get(ctx, id, snapshot); err != nil {
		msg := fmt.Sprintf("failed to get primary resource before abandon: %v", err)
		recordAcquireResult(kind, fixtureName, "FAIL", msg)
		t.Fatalf("FAIL: %s", msg)
	}

	// 2. Before abandoning, check that the snapshot has a non-empty status.externalRef (when the CRD has the field);
	// if not, report it as a Create()-path failure (#18833).
	// Gate on direct reconciler because TF/DCL controllers do not populate status.externalRef.
	isDirect := !options.FallbackToOldController && isDirectReconciler(snapshot, h.GetClient())
	hasCRDExternalRef := isDirect && crdHasStatusExternalRef(primaryResource.GroupVersionKind())
	snapshotExternalRef, _, _ := unstructured.NestedString(snapshot.Object, "status", "externalRef")
	snapshotExternalRef = strings.TrimSpace(snapshotExternalRef)
	if hasCRDExternalRef && snapshotExternalRef == "" {
		msg := fmt.Sprintf("[Create()-path failure (#18833)] %s/%s (%v) CRD has status.externalRef, but status.externalRef is empty after Create/Update",
			snapshot.GetNamespace(), snapshot.GetName(), snapshot.GroupVersionKind())
		recordAcquireResult(kind, fixtureName, "FAIL", msg)
		t.Errorf("FAIL: %s", msg)
	}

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
		msg := fmt.Sprintf("setting abandon annotation on %s/%s: %v", primaryResource.GetNamespace(), primaryResource.GetName(), err)
		recordAcquireResult(kind, fixtureName, "FAIL", msg)
		t.Fatalf("FAIL: %s", msg)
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
		if externalRef == "" {
			externalRef, _, _ = unstructured.NestedString(snapshot.Object, "status", "name")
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
		}
	}

	var eventsBeforeAcquire int
	if h.Events != nil {
		h.Events.SetPhase("ACQUIRE")
		eventsBeforeAcquire = len(h.Events.GetHTTPEvents())
	}

	if opt.DoNotUseServerSideApplyForCreate {
		if err := h.GetClient().Create(ctx, acquireObj); err != nil {
			msg := fmt.Sprintf("error creating acquire resource %s/%s: %v", acquireObj.GetNamespace(), acquireObj.GetName(), err)
			recordAcquireResult(kind, fixtureName, "FAIL", msg)
			t.Fatalf("FAIL: %s", msg)
		}
	} else {
		if err := h.GetClient().Patch(ctx, acquireObj, client.Apply, client.FieldOwner("kcc-tests")); err != nil {
			msg := fmt.Sprintf("error applying acquire resource %s/%s: %v", acquireObj.GetNamespace(), acquireObj.GetName(), err)
			recordAcquireResult(kind, fixtureName, "FAIL", msg)
			t.Fatalf("FAIL: %s", msg)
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
		msg := fmt.Sprintf("failed to get acquired resource %s/%s from apiserver: %v", acquireObj.GetNamespace(), acquireObj.GetName(), err)
		recordAcquireResult(kind, fixtureName, "FAIL", msg)
		t.Fatalf("FAIL: %s", msg)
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
		msg := fmt.Sprintf("acquired resource %s/%s (%v) is not Ready; conditions: %v",
			acquired.GetNamespace(), acquired.GetName(), acquired.GroupVersionKind(), conditions)
		recordAcquireResult(kind, fixtureName, "FAIL", msg)
		t.Errorf("FAIL: %s", msg)
	}

	generation := acquired.GetGeneration()
	observedGen, found, _ := unstructured.NestedInt64(acquired.Object, "status", "observedGeneration")
	if !found || observedGen != generation {
		msg := fmt.Sprintf("acquired resource %s/%s (%v) observedGeneration (%v) does not match generation (%v)",
			acquired.GetNamespace(), acquired.GetName(), acquired.GroupVersionKind(), observedGen, generation)
		recordAcquireResult(kind, fixtureName, "FAIL", msg)
		t.Errorf("FAIL: %s", msg)
	}

	// 5b. No Create request while acquiring; report-only for non-read-only requests
	if h.Events != nil {
		acquireEvents := h.Events.GetHTTPEvents()[eventsBeforeAcquire:]
		for _, event := range acquireEvents {
			if isCreateRequest(event) {
				msg := fmt.Sprintf("unexpected Create request to GCP while acquiring %s/%s: %s %s",
					acquired.GetNamespace(), acquired.GetName(), event.Request.Method, event.Request.URL)
				recordAcquireResult(kind, fixtureName, "FAIL", msg)
				t.Errorf("FAIL: %s", msg)
			}
		}

		for _, event := range acquireEvents {
			if !isReadOnlyRequest(event) {
				t.Logf("[REPORT ONLY] non-read-only request during acquire of %s/%s: %s %s",
					acquired.GetNamespace(), acquired.GetName(), event.Request.Method, event.Request.URL)
			}
		}
	}

	// 5c. status.externalRef equals the snapshot
	if hasCRDExternalRef {
		acquiredExternalRef, _, _ := unstructured.NestedString(acquired.Object, "status", "externalRef")
		acquiredExternalRef = strings.TrimSpace(acquiredExternalRef)
		if snapshotExternalRef != "" && acquiredExternalRef == "" {
			msg := fmt.Sprintf("[Update()-path failure (#18834 / #18835)] %s/%s (%v) status.externalRef was %q before abandon, but is missing after acquire",
				acquired.GetNamespace(), acquired.GetName(), acquired.GroupVersionKind(), snapshotExternalRef)
			recordAcquireResult(kind, fixtureName, "FAIL", msg)
			t.Errorf("FAIL: %s", msg)
		} else if snapshotExternalRef != "" && acquiredExternalRef != snapshotExternalRef {
			msg := fmt.Sprintf("acquired resource %s/%s (%v) status.externalRef = %q, want %q",
				acquired.GetNamespace(), acquired.GetName(), acquired.GroupVersionKind(), acquiredExternalRef, snapshotExternalRef)
			recordAcquireResult(kind, fixtureName, "FAIL", msg)
			t.Errorf("FAIL: %s", msg)
		}
	}

	// 5d. Status diff (report only)
	diff := cmp.Diff(snapshot.Object["status"], acquired.Object["status"])
	if diff != "" {
		t.Logf("[REPORT ONLY] status diff for %s/%s before abandon vs after acquire (-before +after):\n%s",
			acquired.GetNamespace(), acquired.GetName(), diff)
	}

	if !t.Failed() {
		recordAcquireResult(kind, fixtureName, "PASS", "")
	}
}
