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
	"strings"
	"sync"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/kccstate"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourceconfig"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	crdHasExternalRefOnce sync.Once
	crdHasExternalRefMap  map[schema.GroupVersionKind]bool
)

func initCRDExternalRefMap() {
	crdHasExternalRefMap = make(map[schema.GroupVersionKind]bool)
	crds, err := crdloader.LoadCRDs()
	if err != nil {
		return
	}
	for _, crd := range crds {
		for _, version := range crd.Spec.Versions {
			gvk := schema.GroupVersionKind{
				Group:   crd.Spec.Group,
				Version: version.Name,
				Kind:    crd.Spec.Names.Kind,
			}
			if version.Schema != nil && version.Schema.OpenAPIV3Schema != nil {
				if statusProp, ok := version.Schema.OpenAPIV3Schema.Properties["status"]; ok {
					if _, ok := statusProp.Properties["externalRef"]; ok {
						crdHasExternalRefMap[gvk] = true
					}
				}
			}
		}
	}
}

func crdHasStatusExternalRef(gvk schema.GroupVersionKind) bool {
	crdHasExternalRefOnce.Do(initCRDExternalRefMap)
	return crdHasExternalRefMap[gvk]
}

// knownMissingExternalRefKinds contains direct-managed resource kinds that have existing open
// issues where status.externalRef is missing after Create or Update (#18833, #18834, #18835).
// When those issues are resolved, kinds should be removed from this map.
var knownMissingExternalRefKinds = map[string]bool{
	// Issue #18833: Create() skips setting externalRef or returns before setting it
	"BigQueryDataset":                            true,
	"NetworkConnectivityRegionalEndpoint":        true,
	"NetworkConnectivityServiceConnectionPolicy": true,
	"NetworkSecurityFirewallEndpointAssociation": true,
	"RedisClusterEndpoint":                       true,

	// Issue #18834: Update() never sets status.ExternalRef (legacy scaffolding bug)
	"APIGatewayAPI":                     true,
	"ApigeeEndpointAttachment":          true,
	"ApigeeEnvgroup":                    true,
	"ApigeeEnvgroupAttachment":          true,
	"ApigeeInstance":                    true,
	"ApigeeInstanceAttachment":          true,
	"AppHubApplication":                 true,
	"AssetFeed":                         true,
	"BigLakeTable":                      true,
	"BigQueryAnalyticsHubDataExchange":  true,
	"BigQueryAnalyticsHubListing":       true,
	"BigQueryConnectionConnection":      true,
	"BigQueryDataTransferConfig":        true,
	"BigtableAppProfile":                true,
	"CloudBuildWorkerPool":              true,
	"CloudDeployDeliveryPipeline":       true,
	"CloudIdentityGroup":                true,
	"CloudIdentityMembership":           true,
	"ComputeFirewallPolicyRule":         true,
	"ComputeManagedSSLCertificate":      true,
	"ComputeTargetTCPProxy":             true,
	"KMSImportJob":                      true,
	"OrgPolicyCustomConstraint":         true,
	"SecretManagerSecretVersion":        true,
	"SecureSourceManagerRepository":     true,
	"SpannerBackupSchedule":             true,
	"SpannerInstance":                   true,
	"StorageAnywhereCache":              true,
	"VertexAIMetadataStore":             true,
	"Workstation":                       true,
	"WorkstationCluster":                true,
	"WorkstationConfig":                 true,
	"APIKeysKey":                        true,
	"BatchJob":                          true,
	"BigLakeDatabase":                   true,
	"DataCatalogEntry":                  true,
	"DataCatalogEntryGroup":             true,
	"DataCatalogTag":                    true,
	"DataCatalogTagTemplate":            true,
	"DataplexEntryGroup":                true,
	"DataplexEntryType":                 true,
	"DataplexLake":                      true,
	"DataplexTask":                      true,
	"DataplexZone":                      true,
	"DataprocBatch":                     true,
	"DiscoveryEngineDataStore":          true,
	"DocumentAIProcessor":               true,
	"NetAppBackupPolicy":                true,
	"NetworkServicesServiceBinding":     true,
	"ReCAPTCHAEnterpriseFirewallPolicy": true,
	"SecurityCenterManagementEventThreatDetectionCustomModule": true,
	"ServiceNetworkingPeeredDNSDomain":                         true,
	"SpannerInstanceConfig":                                    true,
	"StorageFolder":                                            true,
	"TasksQueue":                                               true,
	"VertexAIFeaturestore":                                     true,
	"WorkflowsExecution":                                       true,
	"WorkflowsWorkflow":                                        true,

	// Issue #18835: Update() sets externalRef, but early returns (no-diff) skip it
	"ComposerEnvironment":                        true,
	"IAPSettings":                                true,
	"ManagedKafkaCluster":                        true,
	"ManagedKafkaTopic":                          true,
	"SecretManagerSecret":                        true,
	"APIHubAPI":                                  true,
	"APIHubDeployment":                           true,
	"BigtableBackup":                             true,
	"BigtableLogicalView":                        true,
	"BigtableMaterializedView":                   true,
	"BigtableMemoryLayer":                        true,
	"BigtableSchemaBundle":                       true,
	"CCInsightsView":                             true,
	"ChronicleWatchlist":                         true,
	"CloudSecurityComplianceCloudControl":        true,
	"CloudSecurityComplianceFramework":           true,
	"CloudSecurityComplianceFrameworkDeployment": true,
	"CloudTalentSolutionCompany":                 true,
	"CloudTalentSolutionTenant":                  true,
	"ComputeNetworkEdgeSecurityService":          true,
	"ConfigDeploymentGroup":                      true,
	"DataplexDataScan":                           true,
	"DataplexMetadataJob":                        true,
	"DataplexPartition":                          true,
	"DeviceStreamingSession":                     true,
	"DialogflowCXAgent":                          true,
	"DialogflowCXEntityType":                     true,
	"DialogflowCXEnvironment":                    true,
	"DialogflowCXFlow":                           true,
	"DialogflowCXGenerativeSetting":              true,
	"DialogflowCXGenerator":                      true,
	"DialogflowCXPage":                           true,
	"DialogflowCXPlaybook":                       true,
	"DialogflowCXSecuritySetting":                true,
	"DialogflowCXTransitionRouteGroup":           true,
	"DialogflowCXWebhook":                        true,
	"DiscoveryEngineEngine":                      true,
	"DiscoveryEngineLicenseConfig":               true,
	"DiscoveryEngineSampleQuerySet":              true,
	"EventarcChannel":                            true,
	"EventarcGoogleAPISource":                    true,
	"FirestoreField":                             true,
	"GSuiteAddOnsDeployment":                     true,
	"IAMDenyPolicy":                              true,
	"MigrationCenterGroup":                       true,
	"NetAppVolume":                               true,
	"NetworkSecurityAuthzPolicy":                 true,
	"NetworkSecurityDNSThreatDetector":           true,
	"NetworkSecurityFirewallEndpoint":            true,
	"NetworkSecurityInterceptEndpointGroup":      true,
	"NetworkSecurityMirroringEndpointGroup":      true,
	"NetworkSecuritySecurityProfile":             true,
	"NetworkSecuritySecurityProfileGroup":        true,
	"PrivilegedAccessManagerEntitlement":         true,
	"RunWorkerPool":                              true,
	"SecureSourceManagerInstance":                true,
	"SecurityCenterBigQueryExport":               true,
	"SecurityCenterMuteConfig":                   true,
	"SecurityCenterResourceValueConfig":          true,
	"ServiceUsageConsumerQuotaMetric":            true,
	"VertexAIExampleStore":                       true,
	"VertexAIFeatureOnlineStore":                 true,

	// Additional legacy direct controllers with missing externalRef in Update/Create
	"GKEHubScopeRBACRoleBinding": true,

	// Singletons or update-only / acquire-only direct controllers without Create() support
	"AppEngineServiceSplitTraffic":  true,
	"APIQuotaAdjusterSettings":      true,
	"ComputePreviewFeature":         true,
	"ComputeSnapshotSetting":        true,
	"DataplexContent":               true,
	"DataplexEnvironment":           true,
	"EventarcGoogleChannelConfig":   true,
	"KMSAutokeyConfig":              true,
	"ManagedKafkaConsumerGroup":     true,
	"ModelArmorFloorSetting":        true,
	"VMwareEngineDNSBindPermission": true,
}

func isDirectReconciler(u *unstructured.Unstructured, c client.Client) bool {
	if !k8s.IsManagedByKCC(u.GroupVersionKind()) {
		return false
	}
	// Check for alpha annotation to opt in to direct reconciliation.
	if val, ok := u.GetAnnotations()[k8s.ReconcilerTypeAnnotation]; ok {
		return val == string(k8s.ReconcilerTypeDirect)
	}
	// Check for CCC setting
	if c != nil {
		_, ccc, err := kccstate.FetchLiveKCCState(context.Background(), c, types.NamespacedName{Namespace: u.GetNamespace(), Name: u.GetName()})
		if err == nil && ccc.Spec.Experiments != nil && ccc.Spec.Experiments.ControllerOverrides != nil {
			gk := u.GroupVersionKind().GroupKind()
			if v, ok := ccc.Spec.Experiments.ControllerOverrides[gk.String()]; ok {
				return v == k8s.ReconcilerTypeDirect
			}
			if v, ok := ccc.Spec.Experiments.ControllerOverrides[fmt.Sprintf("%s.%s", gk.Kind, gk.Group)]; ok {
				return v == k8s.ReconcilerTypeDirect
			}
		}
	}
	// Check static config to determine the reconciler type.
	resourcesControllerConfig := resourceconfig.LoadConfig()
	resourceControllerConfig, err := resourcesControllerConfig.GetControllersForGVK(u.GroupVersionKind())
	if err != nil {
		return false
	}
	return resourceControllerConfig.DefaultController == k8s.ReconcilerTypeDirect
}

// AssertDirectStatusExternalRef verifies that a direct-managed resource whose CRD defines
// status.externalRef has a non-empty status.externalRef populated after reconciliation.
func AssertDirectStatusExternalRef(t *testing.T, c client.Client, obj *unstructured.Unstructured) {
	t.Helper()
	if t == nil || c == nil || obj == nil {
		return
	}
	gvk := obj.GroupVersionKind()
	if !k8s.IsManagedByKCC(gvk) {
		return
	}
	if !crdHasStatusExternalRef(gvk) {
		return
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	id := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}
	if err := c.Get(context.Background(), id, u); err != nil {
		u = obj
	}
	if !isDirectReconciler(u, c) {
		return
	}
	if knownMissingExternalRefKinds[gvk.Kind] {
		return
	}
	// Only assert if the resource has reached Ready=True state.
	conditions, ok, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	if ok {
		isReady := false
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
		if !isReady {
			return
		}
	}
	externalRef, ok, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil || !ok || strings.TrimSpace(externalRef) == "" {
		t.Errorf("direct resource %s/%s (%v) CRD has status.externalRef, but status.externalRef is empty",
			u.GetNamespace(), u.GetName(), gvk)
	}
}
