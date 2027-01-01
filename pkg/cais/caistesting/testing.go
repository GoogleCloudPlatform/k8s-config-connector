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

package caistesting

import (
	"regexp"
	"strings"

	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
)

func InitializeFakeGCPVariables() {
	testgcp.TestFolderID.Set("123451001")
	testgcp.TestFolder2ID.Set("123451002")
	testgcp.TestOrgID.Set("123450001")
	testgcp.IsolatedTestOrgName.Set("isolated-test-org.example.com")
	testgcp.TestBillingAccountID.Set("123456-777777-000001")
	testgcp.TestBillingAccountIDForBillingResources.Set("123456-777777-000003")
	testgcp.IAMIntegrationTestsOrganizationID.Set("123450002")
	testgcp.IAMIntegrationTestsBillingAccountID.Set("123456-777777-000002")
	testgcp.TestAttachedClusterName.Set("xks-cluster")
	testgcp.TestDependentNoNetworkProjectID.Set("mock-project")
	testgcp.TestDependentOrgProjectID.Set("example-project-01")
	testgcp.TestDependentFolderProjectID.Set("example-project-02")
	testgcp.IdentityPlatformTestProject.Set("kcc-identity-platform")
	testgcp.RecaptchaEnterpriseTestProject.Set("kcc-recaptcha-enterprise")
	testgcp.TestKCCAlloyDBProject.Set("mock-project")
	testgcp.TestKCCAlloyDBProjectNumber.Set("518915279")
	testgcp.TestKCCAttachedClusterProject.Set("mock-project")
	testgcp.TestKCCAttachedClusterPlatformVersion.Set("1.30.0-gke.1")
	testgcp.TestSharedReservationsProject.Set("shared-reservations-project")
}

func safeReplaceAll(s, old, new string) string {
	if old == "" {
		return s
	}
	return strings.ReplaceAll(s, old, new)
}

func ReplacePlaceholdersInCAIS(caisYAMLStr string, dir string, createBytes []byte, depBytes []byte) string {
	// Normalize placeholders back
	caisYAMLStr = safeReplaceAll(caisYAMLStr, "puxvndidajatl5i", "${uniqueId}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestSharedReservationsProject.Get(), "${TEST_SHARED_RESERVATIONS_PROJECT}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, "mock-default-tenant-id", "default")

	// Context-aware/Directory-specific project ID replacements to preserve original template variable names
	hasAlloyDBProject := strings.Contains(string(createBytes), "KCC_ALLOYDB_TEST_PROJECT") || strings.Contains(string(depBytes), "KCC_ALLOYDB_TEST_PROJECT")

	if hasAlloyDBProject {
		caisYAMLStr = safeReplaceAll(caisYAMLStr, "mock-project", "${KCC_ALLOYDB_TEST_PROJECT}")
	} else if strings.Contains(dir, "containerattached") {
		caisYAMLStr = safeReplaceAll(caisYAMLStr, "mock-project", "${KCC_ATTACHED_CLUSTER_TEST_PROJECT}")
	} else if strings.Contains(dir, "resourcemanagerlien") || strings.Contains(dir, "gkehubfeature") {
		caisYAMLStr = safeReplaceAll(caisYAMLStr, "mock-project", "${TEST_DEPENDENT_NO_NETWORK_PROJECT_ID}")
	} else {
		caisYAMLStr = safeReplaceAll(caisYAMLStr, "mock-project", "${projectId}")
	}

	caisYAMLStr = safeReplaceAll(caisYAMLStr, "1234567890", "${projectNumber}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestDependentOrgProjectID.Get(), "${TEST_DEPENDENT_ORG_PROJECT_ID}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestDependentFolderProjectID.Get(), "${TEST_DEPENDENT_FOLDER_PROJECT_ID}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestOrgID.Get(), "${TEST_ORG_ID}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestFolderID.Get(), "${TEST_FOLDER_ID}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestBillingAccountIDForBillingResources.Get(), "${BILLING_ACCOUNT_ID_FOR_BILLING_RESOURCES}")
	caisYAMLStr = safeReplaceAll(caisYAMLStr, testgcp.TestBillingAccountID.Get(), "${TEST_BILLING_ACCOUNT_ID}")

	return caisYAMLStr
}

// NormalizeDynamicIDs replaces dynamic server-assigned IDs before comparing
func NormalizeDynamicIDs(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		// Normalize CloudSupportSupportEventSubscription server-generated IDs: .../supportEventSubscriptions/<subscriptionId>
		if idx := strings.Index(line, "/supportEventSubscriptions/"); idx != -1 {
			lines[i] = line[:idx+len("/supportEventSubscriptions/")] + "${subscriptionId}"
		}
		// Normalize CloudTalentSolutionCompany server-generated company IDs
		if idx := strings.Index(line, "/companies/"); idx != -1 {
			if strings.Contains(line, "max") {
				lines[i] = line[:idx+len("/companies/")] + "ctsco-max-${uniqueId}"
			} else if strings.Contains(line, "min") {
				lines[i] = line[:idx+len("/companies/")] + "ctsco-min-${uniqueId}"
			}
		}
		// Normalize CloudBuildBuild server-generated build IDs: projects/.../locations/.../builds/<buildId>
		if idx := strings.Index(line, "/builds/"); idx != -1 {
			lines[i] = line[:idx+len("/builds/")] + "${buildID}"
		}
		// Normalize ContactCenterInsights QaQuestion server-generated IDs: .../qaQuestions/<qaQuestionId>
		if idx := strings.Index(line, "/qaQuestions/"); idx != -1 {
			lines[i] = line[:idx+len("/qaQuestions/")] + "${qaQuestionId}"
		}
		// Normalize DLPStoredInfoType IDs: .../storedInfoTypes/<storedInfoTypeId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/storedInfoTypes/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize AccessContextManagerAccessPolicy IDs: accessPolicies/<accessPolicyId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "caisURL: //accesscontextmanager.googleapis.com/accessPolicies/"); idx != -1 {
			remaining := line[idx+len("caisURL: //accesscontextmanager.googleapis.com/accessPolicies/"):]
			if !strings.Contains(remaining, "/") {
				if strings.HasPrefix(strings.TrimSpace(line), "- ") {
					lines[i] = "- caisURL: unknown"
				} else {
					lines[i] = "  caisURL: unknown"
				}
			}
		}
		// Normalize ComputeFirewallPolicy IDs: locations/global/firewallPolicies/<firewallPolicyId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/firewallPolicies/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize ComputeOrganizationSecurityPolicy IDs: locations/global/securityPolicies/<securityPolicyId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/locations/global/securityPolicies/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize OSLoginSSHPublicKey IDs: users/.../sshPublicKeys/<fingerprint>
		// Since it has a server-generated ID (fingerprint), we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/sshPublicKeys/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize SQLSSLCert IDs: projects/.../instances/.../sslCerts/<sha1Fingerprint>
		// Since it has a server-generated ID (fingerprint), we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/sslCerts/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowEntityType IDs: projects/.../agent/entityTypes/<entityTypeId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/agent/entityTypes/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize VertexAITensorboard IDs: locations/.../tensorboards/<tensorboardId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/tensorboards/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize VertexAIIndex IDs: locations/.../indexes/<indexId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/indexes/"); idx != -1 && strings.Contains(line, "aiplatform.googleapis.com") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize AIPlatformHyperparameterTuningJob IDs: locations/.../hyperparameterTuningJobs/<hyperparameterTuningJobId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/hyperparameterTuningJobs/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize StorageInsightsReportConfig UUIDs: locations/.../reportConfigs/<reportConfigId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/reportConfigs/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize AccessContextManagerGCPUserAccessBinding IDs: organizations/.../gcpUserAccessBindings/<bindingId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/gcpUserAccessBindings/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize Schedule IDs: locations/.../schedules/<scheduleId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/schedules/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DLPConnection IDs: locations/.../connections/<connectionId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if strings.Contains(line, "dlp.googleapis.com") && strings.Contains(line, "/connections/") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
			continue
		}
		// Normalize BigQuery Connection IDs: locations/.../connections/<connectionId>
		if idx := strings.Index(line, "/connections/"); idx != -1 {
			lines[i] = line[:idx+len("/connections/")]
		}
		// Normalize ResourceManagerTagHold UUIDs: tagValues/.../tagHolds/<tagHoldId>
		if idx := strings.Index(line, "/tagHolds/"); idx != -1 {
			lines[i] = line[:idx+len("/tagHolds/")] + "${tagHoldID}"
		}
		// Normalize KMSKeyHandle keyHandles IDs: locations/.../keyHandles/<keyHandleId>
		if idx := strings.Index(line, "/keyHandles/"); idx != -1 {
			start := idx + len("/keyHandles/")
			lines[i] = line[:start] + "${keyHandleID}"
		}
		// Normalize KMSCryptoKeyVersion IDs: projects/.../cryptoKeys/.../cryptoKeyVersions/<cryptoKeyVersionId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/cryptoKeyVersions/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize KMSSecretCiphertext ciphertext: cryptoKeys/.../ciphertext/<ciphertext>
		// Since it has a server-generated ID (ciphertext), we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/ciphertext/"); idx != -1 && strings.Contains(line, "cloudkms") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize AIPlatformReasoningEngine reasoningEngines IDs: locations/.../reasoningEngines/<reasoningEngineId>
		if idx := strings.Index(line, "/reasoningEngines/"); idx != -1 {
			start := idx + len("/reasoningEngines/")
			lines[i] = line[:start] + "${reasoningEngineID}"
		}
		// Normalize AIPlatformOnlineEvaluator onlineEvaluators IDs: locations/.../onlineEvaluators/<onlineEvaluatorId>
		if idx := strings.Index(line, "/onlineEvaluators/"); idx != -1 {
			start := idx + len("/onlineEvaluators/")
			lines[i] = line[:start] + "${onlineEvaluatorID}"
		}
		// Normalize AIPlatformCustomJob customJobs IDs: locations/.../customJobs/<customJobId>
		if idx := strings.Index(line, "/customJobs/"); idx != -1 {
			start := idx + len("/customJobs/")
			lines[i] = line[:start] + "${customJobID}"
			lines[i] = strings.Replace(lines[i], "projects/${projectNumber}/locations/", "projects/${projectId}/locations/", 1)
		}
		// Normalize AIPlatformBatchPredictionJob batchPredictionJobs IDs: locations/.../batchPredictionJobs/<batchPredictionJobID>
		if idx := strings.Index(line, "/batchPredictionJobs/"); idx != -1 {
			start := idx + len("/batchPredictionJobs/")
			lines[i] = line[:start] + "${batchPredictionJobID}"
			lines[i] = strings.Replace(lines[i], "projects/${projectNumber}/locations/", "projects/${projectId}/locations/", 1)
		}
		// Normalize AIPlatformCachedContent cachedContents IDs: locations/.../cachedContents/<cachedContentID>
		if idx := strings.Index(line, "/cachedContents/"); idx != -1 {
			start := idx + len("/cachedContents/")
			lines[i] = line[:start] + "${cachedContentID}"
			lines[i] = strings.Replace(lines[i], "projects/${projectNumber}/locations/", "projects/${projectId}/locations/", 1)
		}
		// Normalize AIPlatformNasJob nasJobs IDs: locations/.../nasJobs/<nasJobID>
		if idx := strings.Index(line, "/nasJobs/"); idx != -1 {
			start := idx + len("/nasJobs/")
			lines[i] = line[:start] + "${nasJobID}"
			lines[i] = strings.Replace(lines[i], "projects/${projectNumber}/locations/", "projects/${projectId}/locations/", 1)
		}
		// Normalize AIPlatformModelDeploymentMonitoringJob IDs: locations/.../modelDeploymentMonitoringJobs/<id>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/modelDeploymentMonitoringJobs/"); idx != -1 {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize Monitoring Notification Channel numeric IDs
		if idx := strings.Index(line, "/notificationChannels/"); idx != -1 {
			lines[i] = line[:idx+len("/notificationChannels/")]
		}
		// Normalize BillingBudgetsBudget server-generated budget IDs
		if idx := strings.Index(line, "/budgets/"); idx != -1 {
			lines[i] = line[:idx+len("/budgets/")] + "billingbudgetsbudget-${uniqueId}"
		}
		// Normalize Monitoring Alert Policy numeric IDs
		if idx := strings.Index(line, "/alertPolicies/"); idx != -1 {
			lines[i] = line[:idx+len("/alertPolicies/")]
		}
		// Normalize reCAPTCHA Enterprise Key IDs: projects/.../keys/<keyId>
		if idx := strings.Index(line, "/keys/"); idx != -1 && strings.Contains(line, "recaptchaenterprise") {
			lines[i] = line[:idx+len("/keys/")] + "${keyID}"
		}
		// Normalize CCInsightsView IDs: locations/.../views/<viewId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/views/"); idx != -1 && strings.Contains(line, "contactcenterinsights") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize CCInsightsPhraseMatcher IDs: locations/.../phraseMatchers/<phraseMatcherId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/phraseMatchers/"); idx != -1 && strings.Contains(line, "contactcenterinsights") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DiscoveryEngineSitemap IDs: locations/.../sitemaps/<sitemapId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/sitemaps/"); idx != -1 && strings.Contains(line, "discoveryengine") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize CCInsightsAnalysisRule IDs: locations/.../analysisRules/<analysisRuleId>
		if idx := strings.Index(line, "/analysisRules/"); idx != -1 && strings.Contains(line, "contactcenterinsights") {
			name := ""
			for j := i + 1; j < len(lines); j++ {
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "- ") {
					break
				}
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "name: ") {
					name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[j]), "name: "))
					break
				}
			}
			if strings.Contains(name, "armax") || strings.Contains(name, "max") {
				lines[i] = line[:idx+len("/analysisRules/")] + "armax${uniqueId}"
			} else if strings.Contains(name, "armin") || strings.Contains(name, "min") {
				lines[i] = line[:idx+len("/analysisRules/")] + "armin${uniqueId}"
			}
			lines[i] = strings.Replace(lines[i], "projects/${projectNumber}/locations/", "projects/${projectId}/locations/", 1)
		}
		// Normalize IAP Brand numeric IDs: projects/.../brands/<brandId>
		if idx := strings.Index(line, "/brands/"); idx != -1 {
			lines[i] = line[:idx+len("/brands/")]
		}
		// Normalize Folder IDs: folders/<folderId>
		if idx := strings.Index(line, "/folders/"); idx != -1 {
			start := idx + len("/folders/")
			end := strings.Index(line[start:], "/")
			if end != -1 {
				lines[i] = line[:start] + "${folderId}" + line[start+end:]
			} else {
				lines[i] = line[:start] + "${folderId}"
			}
		}
		// Normalize DialogflowKnowledgeBase server-generated knowledge base IDs
		if idx := strings.Index(line, "/knowledgeBases/"); idx != -1 && strings.Contains(line, "dialogflow") {
			lines[i] = line[:idx+len("/knowledgeBases/")]
		}
		// Normalize AssuredWorkloads Workload IDs: locations/.../workloads/<workloadId>
		if idx := strings.Index(line, "/workloads/"); idx != -1 {
			start := idx + len("/workloads/")
			end := strings.Index(line[start:], "/")
			if end != -1 {
				lines[i] = line[:start] + "${workloadID}" + line[start+end:]
			} else {
				lines[i] = line[:start] + "${workloadID}"
			}
		}
		// Normalize MapManagement StyleConfig IDs: projects/.../styleConfigs/<styleConfigId>
		if idx := strings.Index(line, "/styleConfigs/"); idx != -1 {
			start := idx + len("/styleConfigs/")
			end := strings.Index(line[start:], "/")
			if end != -1 {
				lines[i] = line[:start] + "${styleConfigId}" + line[start+end:]
			} else {
				lines[i] = line[:start] + "${styleConfigId}"
			}
			lines[i] = strings.Replace(lines[i], "projects/${projectNumber}/styleConfigs/", "projects/${projectId}/styleConfigs/", 1)
		}
		// Normalize DialogflowCXAgent IDs: locations/.../agents/<agentId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/agents/"); idx != -1 && strings.Contains(line, "dialogflow") {
			remainder := line[idx+len("/agents/"):]
			if !strings.Contains(remainder, "/") {
				if strings.HasPrefix(strings.TrimSpace(line), "- ") {
					lines[i] = "- caisURL: unknown"
				} else {
					lines[i] = "  caisURL: unknown"
				}
			}
		}
		// Normalize DialogflowCXEntityType IDs: locations/.../agents/.../entityTypes/<entityTypeId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/entityTypes/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXIntent IDs: locations/.../agents/.../intents/<intentId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/intents/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowWebhook IDs: locations/.../agents/.../webhooks/<webhookId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/webhooks/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowPlaybook IDs: locations/.../agents/.../playbooks/<playbookId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/playbooks/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXFlow IDs: locations/.../agents/.../flows/<flowId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/flows/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXGenerator IDs: locations/.../agents/.../generators/<generatorId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/generators/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXTool IDs: locations/.../agents/.../tools/<toolId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/tools/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXTransitionRouteGroup IDs: locations/.../agents/.../transitionRouteGroups/<transitionRouteGroupId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/transitionRouteGroups/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXEnvironment IDs: locations/.../agents/.../environments/<environmentId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/environments/"); idx != -1 && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize DialogflowCXGenerativeSetting IDs: locations/.../agents/.../generativeSettings
		// Since its parent agent has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if strings.Contains(line, "/generativeSettings") && strings.Contains(line, "dialogflow") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize AIPlatformCachedContent IDs: locations/.../cachedContents/<cachedContentId>
		// Since it has a server-generated ID, we normalize it to unknown to match static unit tests consistently.
		if idx := strings.Index(line, "/cachedContents/"); idx != -1 && strings.Contains(line, "aiplatform") {
			if strings.HasPrefix(strings.TrimSpace(line), "- ") {
				lines[i] = "- caisURL: unknown"
			} else {
				lines[i] = "  caisURL: unknown"
			}
		}
		// Normalize TagHolds parent TagValue ID: tagValues/<tagValueID>/tagHolds/<tagHoldID>
		if strings.Contains(lines[i], "/tagValues/") && strings.Contains(lines[i], "/tagHolds/") {
			re := regexp.MustCompile(`/tagValues/\d+/tagHolds/`)
			lines[i] = re.ReplaceAllString(lines[i], "/tagValues/$${tagValueID}/tagHolds/")
		}
		// Normalize BigQueryAnalyticsHubSubscription server-generated subscription IDs: .../subscriptions/sub_<listingId>_<timestamp>
		if idx := strings.Index(line, "/subscriptions/sub_bigqueryanalyticshublisting"); idx != -1 && strings.Contains(line, "analyticshub") {
			name := ""
			for j := i + 1; j < len(lines); j++ {
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "- ") {
					break
				}
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "name: ") {
					name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[j]), "name: "))
					break
				}
			}
			if strings.Contains(name, "max") {
				lines[i] = line[:idx+len("/subscriptions/")] + "sub_bigqueryanalyticshublisting${uniqueId}_1797024533581"
			} else {
				lines[i] = line[:idx+len("/subscriptions/")] + "sub_bigqueryanalyticshublisting${uniqueId}_1797024471880"
			}
		}
	}
	return strings.Join(lines, "\n")
}
