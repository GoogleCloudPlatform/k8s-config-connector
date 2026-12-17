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

package cais

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	storageBucketGK = schema.GroupKind{Group: "storage.cnrm.cloud.google.com", Kind: "StorageBucket"}
	pubSubSchemaGK  = schema.GroupKind{Group: "pubsub.cnrm.cloud.google.com", Kind: "PubSubSchema"}
)

// nonCAIKinds lists KCC kinds that have no Cloud Asset Inventory asset type
// (see https://cloud.google.com/asset-inventory/docs/asset-types).
//
// Note: PrivilegedAccessManagerEntitlement is intentionally NOT excluded here.
// Cloud Asset Inventory added support for privilegedaccessmanager.googleapis.com/Entitlement
// on October 19, 2026 (https://cloud.google.com/asset-inventory/docs/release-notes),
// using asset names under projects/, folders/, and organizations/ that match
// KCC's PrivilegedAccessManagerEntitlementIdentity verbatim.
var nonCAIKinds = map[schema.GroupKind]bool{
	{Group: "alloydb.cnrm.cloud.google.com", Kind: "AlloyDBUser"}:                             true,
	{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryDatasetAccess"}:                  true,
	{Group: "bigqueryconnection.cnrm.cloud.google.com", Kind: "BigQueryConnectionConnection"}: true,
	{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableGCPolicy"}:                       true,
	{Group: "billingbudgets.cnrm.cloud.google.com", Kind: "BillingBudgetsBudget"}:             true,
	{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRouterInterface"}:                  true,
	{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRouterNAT"}:                        true,
	{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreBackupSchedule"}:               true,
	{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreIndex"}:                        true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingCMEKSetting"}:                      true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogExclusion"}:                     true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogScope"}:                         true,
	{Group: "resourcemanager.cnrm.cloud.google.com", Kind: "ResourceManagerTagHold"}:          true,
	{Group: "serviceusage.cnrm.cloud.google.com", Kind: "ServiceIdentity"}:                    true,
	{Group: "sql.cnrm.cloud.google.com", Kind: "SQLSSLCert"}:                                  true,
	{Group: "workflowexecutions.cnrm.cloud.google.com", Kind: "WorkflowsExecution"}:           true,
}

// projectNumberRequiredKinds lists KCC kinds whose project-scoped Cloud Asset
// Inventory asset names use numeric <PROJECT_NUMBER> instead of <PROJECT_ID>
// (see https://cloud.google.com/asset-inventory/docs/asset-names).
//
// For multi-scope kinds (such as LoggingLogSink, LoggingLogBucket, LoggingLink,
// and LoggingLogView), ONLY leading "projects/<project>" segments are rewritten;
// non-project parents ("folders/", "organizations/", "billingAccounts/",
// "accessPolicies/") are preserved verbatim without project-number lookups.
var projectNumberRequiredKinds = map[schema.GroupKind]bool{
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformBatchPredictionJob"}:                   true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformCachedContent"}:                        true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformCustomJob"}:                            true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformHyperparameterTuningJob"}:              true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformModel"}:                                true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformModelDeploymentMonitoringJob"}:         true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformNasJob"}:                               true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformNotebookExecutionJob"}:                 true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformNotebookRuntimeTemplate"}:              true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformReasoningEngine"}:                      true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformSpecialistPool"}:                       true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "VertexAIFeatureOnlineStore"}:                     true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "VertexAITuningJob"}:                              true,
	{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryRule"}:                     true,
	{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationBIReservation"}:      true,
	{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationCapacityCommitment"}: true,
	{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationReservationGroup"}:   true,
	{Group: "binaryauthorization.cnrm.cloud.google.com", Kind: "BinaryAuthorizationPlatformPolicy"}:     true,
	{Group: "cloudbuild.cnrm.cloud.google.com", Kind: "CloudBuildBuild"}:                                true,
	{Group: "cloudbuild.cnrm.cloud.google.com", Kind: "CloudBuildTrigger"}:                              true,
	{Group: "cloudtasks.cnrm.cloud.google.com", Kind: "TasksQueue"}:                                     true,
	{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsView"}:                      true,
	{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineAssistant"}:                  true,
	{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineCollection"}:                 true,
	{Group: "dns.cnrm.cloud.google.com", Kind: "DNSResponsePolicy"}:                                     true,
	{Group: "dns.cnrm.cloud.google.com", Kind: "DNSResponsePolicyRule"}:                                 true,
	{Group: "gkemulticloud.cnrm.cloud.google.com", Kind: "GKEMultiCloudAWSNodePool"}:                    true,
	{Group: "gkemulticloud.cnrm.cloud.google.com", Kind: "GKEMultiCloudAzureClient"}:                    true,
	{Group: "gkemulticloud.cnrm.cloud.google.com", Kind: "GKEMultiCloudAzureNodePool"}:                  true,
	{Group: "healthcare.cnrm.cloud.google.com", Kind: "HealthcareConsentStore"}:                         true,
	{Group: "healthcare.cnrm.cloud.google.com", Kind: "HealthcareDICOMStore"}:                           true,
	{Group: "healthcare.cnrm.cloud.google.com", Kind: "HealthcareHL7V2Store"}:                           true,
	{Group: "iap.cnrm.cloud.google.com", Kind: "IAPTunnelDestGroup"}:                                    true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLink"}:                                       true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogBucket"}:                                  true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogMetric"}:                                  true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogSink"}:                                    true,
	{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogView"}:                                    true,
	{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringAlertPolicy"}:                          true,
	{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringDashboard"}:                            true,
	{Group: "recaptchaenterprise.cnrm.cloud.google.com", Kind: "RecaptchaEnterpriseKey"}:                true,
	{Group: "resourcemanager.cnrm.cloud.google.com", Kind: "Project"}:                                   true,
	{Group: "servicedirectory.cnrm.cloud.google.com", Kind: "ServiceDirectoryNamespace"}:                true,
	{Group: "serviceusage.cnrm.cloud.google.com", Kind: "Service"}:                                      true,
	{Group: "speech.cnrm.cloud.google.com", Kind: "SpeechCustomClass"}:                                  true,
	{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIDeploymentResourcePool"}:                   true,
	{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIFeatureGroup"}:                             true,
	{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAITensorboard"}:                              true,
}

func nonCAIError(gk schema.GroupKind) string {
	return fmt.Sprintf("%s has no Cloud Asset Inventory asset type", gk.Kind)
}

func (m *Mapper) formatCAIURLFromIdentity(ctx context.Context, gk schema.GroupKind, u *unstructured.Unstructured, idV2 identity.IdentityV2) (string, error) {
	switch {
	case gk == storageBucketGK:
		return formatStorageBucketCAIURL(idV2)
	case gk == pubSubSchemaGK:
		return m.formatPubSubSchemaCAIURL(ctx, u, idV2)
	case projectNumberRequiredKinds[gk]:
		return m.formatProjectNumberPrefixedCAIURL(ctx, gk, u, idV2)
	default:
		return fmt.Sprintf("//%s/%s", idV2.Host(), idV2.String()), nil
	}
}

func formatStorageBucketCAIURL(idV2 identity.IdentityV2) (string, error) {
	rel := idV2.String()
	parts := strings.SplitN(rel, "/", 4)
	if len(parts) != 4 || parts[0] != "projects" || parts[1] == "" || parts[2] != "buckets" {
		return "", fmt.Errorf("unexpected StorageBucket identity format %q", rel)
	}
	bucket := parts[3]
	if bucket == "" {
		return "", fmt.Errorf("missing StorageBucket name in identity %q", rel)
	}
	if !isValidSingleSegment(bucket) {
		return "", fmt.Errorf("invalid StorageBucket name %q", bucket)
	}
	return fmt.Sprintf("//%s/%s", idV2.Host(), bucket), nil
}

func formatStorageBucketFallbackCAIURL(u *unstructured.Unstructured) (string, error) {
	if u == nil {
		return "", fmt.Errorf("missing StorageBucket object")
	}
	bucket, _, err := unstructured.NestedString(u.Object, "spec", "resourceID")
	if err != nil {
		return "", fmt.Errorf("reading spec.resourceID for StorageBucket: %w", err)
	}
	if bucket == "" {
		bucket = u.GetName()
	}
	if bucket == "" {
		return "", fmt.Errorf("missing StorageBucket name: neither spec.resourceID nor metadata.name is set")
	}
	if !isValidSingleSegment(bucket) {
		return "", fmt.Errorf("invalid StorageBucket name %q", bucket)
	}
	return fmt.Sprintf("//storage.googleapis.com/%s", bucket), nil
}

func isValidSingleSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '/' || r == '?' || r == '#'
	}) == -1
}

func isValidPubSubSchemaRevision(rev string) bool {
	return isValidSingleSegment(rev) && !strings.Contains(rev, "@")
}

func (m *Mapper) formatProjectNumberPrefixedCAIURL(ctx context.Context, gk schema.GroupKind, u *unstructured.Unstructured, idV2 identity.IdentityV2) (string, error) {
	host := idV2.Host()
	rel := idV2.String()

	if !strings.HasPrefix(rel, "projects/") {
		// Non-project parent scopes (folders/, organizations/, billingAccounts/,
		// accessPolicies/) do not require project-number resolution.
		return fmt.Sprintf("//%s/%s", host, rel), nil
	}

	afterPrefix := strings.TrimPrefix(rel, "projects/")
	project, rest, hasRest := strings.Cut(afterPrefix, "/")
	if project == "" {
		return "", fmt.Errorf("unexpected empty project segment in %s identity %q", gk.Kind, rel)
	}

	projectNumber, err := m.resolveProjectNumber(ctx, u, project)
	if err != nil {
		return "", fmt.Errorf("cannot build CAI URL for %s: resolving project number for project %q: %w", gk.Kind, project, err)
	}
	if projectNumber == "" {
		return "", fmt.Errorf("cannot build CAI URL for %s: project number required for project %q (provide a Project resource with status.number, --project-number %s=<number>, or --resolve-gcp)", gk.Kind, project, project)
	}

	if hasRest {
		return fmt.Sprintf("//%s/projects/%s/%s", host, projectNumber, rest), nil
	}
	return fmt.Sprintf("//%s/projects/%s", host, projectNumber), nil
}

func (m *Mapper) formatPubSubSchemaCAIURL(ctx context.Context, u *unstructured.Unstructured, idV2 identity.IdentityV2) (string, error) {
	host := idV2.Host()
	rel := idV2.String()

	parts := strings.SplitN(rel, "/", 4)
	if len(parts) != 4 || parts[0] != "projects" || !isValidSingleSegment(parts[1]) || parts[2] != "schemas" || parts[3] == "" {
		return "", fmt.Errorf("unexpected PubSubSchema identity format %q", rel)
	}
	project := parts[1]
	schemaPart := parts[3]

	baseSchema, rev, hasAt := strings.Cut(schemaPart, "@")
	if !isValidSingleSegment(baseSchema) {
		return "", fmt.Errorf("invalid PubSubSchema name %q in %q", baseSchema, rel)
	}

	// 1. Already revision-qualified (for example, spec.resourceID includes @<revision>).
	// When '@' is present, never fall through to status or online resolution;
	// reject empty or malformed revision suffixes explicitly.
	if hasAt {
		if !isValidPubSubSchemaRevision(rev) {
			return "", fmt.Errorf("invalid PubSubSchema revision suffix %q in %q", rev, rel)
		}
		return fmt.Sprintf("//%s/projects/%s/schemas/%s@%s", host, project, baseSchema, rev), nil
	}

	// 2. Defensively inspect unstructured status fields.
	if statusRev := ExtractPubSubSchemaRevision(u); statusRev != "" {
		if !isValidPubSubSchemaRevision(statusRev) {
			return "", fmt.Errorf("invalid PubSubSchema status revision ID %q for %q", statusRev, rel)
		}
		return fmt.Sprintf("//%s/projects/%s/schemas/%s@%s", host, project, baseSchema, statusRev), nil
	}

	// 3. Opt-in online Pub/Sub schema revision lookup.
	if m.schemaRevisionResolver != nil {
		resolvedRev, err := m.resolveSchemaRevision(ctx, project, baseSchema)
		if err != nil {
			return "", fmt.Errorf("cannot build CAI URL for PubSubSchema %q: resolving revision ID: %w", rel, err)
		}
		if resolvedRev != "" {
			if !isValidPubSubSchemaRevision(resolvedRev) {
				return "", fmt.Errorf("cannot build CAI URL for PubSubSchema %q: invalid resolved revision ID %q", rel, resolvedRev)
			}
			return fmt.Sprintf("//%s/projects/%s/schemas/%s@%s", host, project, baseSchema, resolvedRev), nil
		}
	}

	return "", fmt.Errorf("cannot build CAI URL for PubSubSchema %q: Cloud Asset Inventory names pubsub.googleapis.com/Schema assets per revision (@<revision>), which is unavailable in offline KRM manifests (use --resolve-gcp to query the Pub/Sub API)", rel)
}
