// Copyright 2024 Google LLC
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
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockiam"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockkms"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockprivateca"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mocksql"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/sets"
)

var sqlPscServiceAttachmentRegex = regexp.MustCompile(`^projects/[^/]+/regions/([^/]+)/serviceAttachments/[^/]+$`)

func normalizeKRMObject(t *testing.T, u *unstructured.Unstructured, project testgcp.GCPProject, folderID string, uniqueID string) {
	visitor := buildKRMNormalizer(t, u, project, folderID, uniqueID)
	if err := visitor.VisitUnstructured(u); err != nil {
		t.Fatalf("failed to normalize KRM object: %v", err)
	}
}

func buildKRMNormalizer(t *testing.T, u *unstructured.Unstructured, project testgcp.GCPProject, folderID string, uniqueID string) *objectWalker {
	// Note: Avoid adding service-specific normalization logic here if possible. Instead, prefer adding per-service normalization in e.g. mockcloudresourcemanager/normalize.go.
	replacements := NewReplacements()
	findLinksInKRMObject(t, replacements, u)

	if folderID != "" {
		replacements.PathIDs[folderID] = "${folderID}"
	}
	if testgcp.TestFolderID.Get() != "" {
		replacements.PathIDs[testgcp.TestFolderID.Get()] = "${folderID}"
	}

	annotations := u.GetAnnotations()
	if annotations["cnrm.cloud.google.com/observed-secret-versions"] != "" {
		// Includes resource versions, very volatile
		annotations["cnrm.cloud.google.com/observed-secret-versions"] = "(removed)"
	}
	if annotations["test.cnrm.cloud.google.com/reconcile-cookie"] != "" {
		// Deliberately volatile, ignore
		annotations["test.cnrm.cloud.google.com/reconcile-cookie"] = "(removed)"
	}
	if annotations["cnrm.cloud.google.com/last-changed-cookie"] != "" {
		annotations["cnrm.cloud.google.com/last-changed-cookie"] = "normalized-cookie"
	}
	for k, v := range annotations {
		annotations[k] = replacements.ApplyReplacements(v)
	}
	u.SetAnnotations(annotations)

	visitor := newObjectWalker(t)

	// Apply replacements
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		return replacements.ApplyReplacements(s)
	})

	revisionIDRegex := regexp.MustCompile(`\brunworkerpool-([a-zA-Z0-9_\-${}]+)-(\d+)-([a-z0-9]+)\b`)
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		return revisionIDRegex.ReplaceAllString(s, "runworkerpool-${uniqueId}-$2-abc")
	})

	visitor.removePaths.Insert(".metadata.creationTimestamp")
	visitor.removePaths.Insert(".metadata.managedFields")
	visitor.removePaths.Insert(".metadata.resourceVersion")
	visitor.removePaths.Insert(".metadata.uid")

	visitor.replacePaths[".metadata.deletionTimestamp"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.lastModifiedCookie"] = "normalized-cookie"
	visitor.replacePaths[".status.creationTimestamp"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.conditions[].lastTransitionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.conditions[].lastTransitionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.uniqueId"] = "12345678"
	visitor.replacePaths[".status.uid"] = "12345678"
	visitor.replacePaths[".status.observedState.uid"] = "0123456789abcdef"
	visitor.replacePaths[".status.observedState.gcpID"] = "000000000000000000000"
	visitor.replacePaths[".status.managedZoneId"] = "1234567890"
	visitor.replacePaths[".status.creationTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.creationTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.lastModifiedTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.lastModifiedTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.lastModifyTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.sourceSecretCreateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.completeTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.initialGenerator.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.initialGenerator.updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.dataConnector.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.dataConnector.updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.lastUsedTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.endTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.submitTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.properties.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.properties.dbHome.database.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.properties.updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.nextRunTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.nextScheduleTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.enqueuedTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.windowStartTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.pairingKey.expireTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.expireTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.versionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.oldestVersionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.maxExpireTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.lastModifiedTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.etag"] = "abcdef123456"
	visitor.replacePaths[".status.observedState.etag"] = "abcdef123456"
	visitor.replacePaths[".status.observedState.terminalCondition.lastTransitionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.creationTimestamp"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.updateTimestamp"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.startTimestamp"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.resourceStatus.consistencyMembershipResolutionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.oauth2ClientID"] = "888888888888888888888"
	visitor.replacePaths[".status.observedState.deleteLockExpireTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.resources[].resourceID"] = int64(12345678)
	visitor.replacePaths[".status.observedState.networkCookie"] = 12345678
	visitor.replacePaths[".status.observedState.scanResult.scanTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.latestCommitTime"] = mockgcpregistry.PlaceholderTime

	// BigQuery dataset replica timestamps
	visitor.replacePaths[".status.observedState.replicas[].creationTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.replicas[].backfillCompletionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.replicas[].primaryAssignmentTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.replicas[].primaryAssignmentCompletionTime"] = mockgcpregistry.PlaceholderTime

	// CloudDeployRelease snapshots
	visitor.replacePaths[".status.observedState.deliveryPipelineSnapshot.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.deliveryPipelineSnapshot.updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.deliveryPipelineSnapshot.uid"] = "0123456789abcdef"
	visitor.replacePaths[".status.observedState.deliveryPipelineSnapshot.etag"] = "abcdef123456"
	visitor.replacePaths[".status.observedState.targetSnapshots[].createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.targetSnapshots[].updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.targetSnapshots[].uid"] = "0123456789abcdef"
	visitor.replacePaths[".status.observedState.targetSnapshots[].etag"] = "abcdef123456"

	// NetworkConnectivity
	visitor.replacePaths[".status.observedState.generatedActivationKey"] = "eyJ2ZXJzaW9uIjoxLCJkZXN0aW5hdGlvbkVudmlyb25tZW50VXJpIjoiaHR0cHM6Ly9wYXJ0bmVyLWludGVyY29ubmVjdC51cy1lYXN0LTEuYXBpLmF3cy9wcm92aWRlcnMvZ2NwL2Vudmlyb25tZW50cy9pYWQtcHVibGljIiwic2hhcmVkQ29ubmVjdGlvblV1aWQiOiJiZjBiYWM5NS0wYmYyLTQ1N2QtYmU0NS1iM2ZiY2I0NmY4ZjkiLCJjb25uZWN0aW9uU2l6ZU1icHMiOjEwMDAsImRlc3RpbmF0aW9uQWNjb3VudElkIjoiMTIzNDU2Nzg5MDEyIn0="
	visitor.replacePaths[".status.observedState.peeringNetwork"] = "projects/123456789012/global/networks/transport-1234567890abcdef-vpc"
	visitor.replacePaths[".status.observedState.endpoints[].updateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.stateTimeline.states[].effectiveTime"] = mockgcpregistry.PlaceholderTime

	// LicenseManager
	visitor.replacePaths[".status.observedState.currentBillingInfo.startTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.nextBillingInfo.startTime"] = mockgcpregistry.PlaceholderTimestamp

	// Connectors
	visitor.replacePaths[".status.observedState.connectionRevision"] = int64(1234567890)

	// Apigee
	visitor.replacePaths[".status.expiresAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	visitor.replacePaths[".status.createdAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	visitor.replacePaths[".status.lastModifiedAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	visitor.replacePaths[".status.observedState.createdAt"] = time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix()
	visitor.replacePaths[".status.observedState.lastModifiedAt"] = time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix()

	// Specific to Memorystore
	if u.GetKind() == "MemorystoreAuthToken" {
		visitor.replacePaths[".status.observedState.token"] = "00000000-0000-0000-0000-000000000001"
	}

	// Specific to AlloyDB
	visitor.replacePaths[".status.continuousBackupInfo[].enabledTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.ipAddress"] = "10.1.2.3"
	visitor.replacePaths[".status.outboundPublicIpAddresses"] = []string{"6.6.6.6", "8.8.8.8"}
	visitor.replacePaths[".status.observedState.pscInstanceConfig.pscAutoConnections[].ipAddress"] = "10.0.0.2"
	alloydbPSCDNSRegex := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.([a-z0-9\-]+)\.alloydb-psc\.goog\.`)
	alloydbPSCAutoDNSRegex := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.([a-z0-9\-]+)\.alloydb\.goog\.`)
	alloydbServiceAttachmentRegex := regexp.MustCompile(`projects/[^/]+/regions/([^/]+)/serviceAttachments/[^/]+`)
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if path == ".status.observedState.pscInstanceConfig.pscDNSName" {
			s = alloydbPSCDNSRegex.ReplaceAllString(s, "00000000-0000-0000-0000-000000000001.00000000-0000-0000-0000-000000000001.$1.alloydb-psc.goog.")
		}
		if path == ".status.observedState.pscInstanceInfo.pscAutoDNSNames[]" {
			s = alloydbPSCAutoDNSRegex.ReplaceAllString(s, "00000000-0000-0000-0000-000000000001.00000000-0000-0000-0000-000000000001.$1.alloydb.goog.")
		}
		if path == ".status.observedState.pscInstanceConfig.serviceAttachmentLink" {
			s = alloydbServiceAttachmentRegex.ReplaceAllString(s, "projects/tenant-project/regions/$1/serviceAttachments/alloydb-psc-sa")
		}
		return s
	})

	// Specific to CloudKMS
	visitor.replacePaths[".primary.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".primary.generateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".nextRotationTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.nextRotationTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.expireTime"] = mockgcpregistry.PlaceholderTimestamp
	if u.GroupVersionKind().Group == "kms.cnrm.cloud.google.com" && u.GroupVersionKind().Kind == "KMSCryptoKeyVersion" {
		visitor.replacePaths[".status.generateTime"] = mockgcpregistry.PlaceholderTimestamp
	}

	// Specific to ArtifactRegistry
	if u.GroupVersionKind().Group == "artifactregistry.cnrm.cloud.google.com" {
		visitor.SortSliceBy(".spec.cleanupPolicies", "id")
	}

	// Specific to Design Center
	if u.GroupVersionKind().Group == "designcenter.cnrm.cloud.google.com" {
		visitor.sortSlices.Insert(".status.observedState.projectParameters[].roles")
		visitor.sortSlices.Insert(".status.observedState.rolesAPIsConfig[].roles")
	}

	// Specific to BigQuery
	visitor.replacePaths[".spec.access[].userByEmail"] = "user@google.com"

	// Specific to Dataflow
	visitor.sortAndDeduplicateSlices.Insert(".spec.additionalExperiments")

	// Specific to Dataproc
	if u.GroupVersionKind().Group == "dataproc.cnrm.cloud.google.com" {
		visitor.ReplacePath(".status.clusterUuid", "${dataStoreClusterUUID}")
		visitor.ReplacePath(".status.observedState.uuid", "00000000-0000-0000-0000-000000000001")
		visitor.ReplacePath(".status.status.stateStartTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".status.statusHistory[].stateStartTime", mockgcpregistry.PlaceholderTimestamp)

		visitor.ReplacePath(".status.metrics.hdfsMetrics.dfs-capacity-present", "56789")
		visitor.ReplacePath(".status.metrics.hdfsMetrics.dfs-capacity-remaining", "56789")
		visitor.ReplacePath(".status.metrics.hdfsMetrics.dfs-capacity-total", "56789")
		visitor.ReplacePath(".status.metrics.hdfsMetrics.dfs-capacity-used", "56789")

		visitor.replacePaths[".status.observedState.stateHistory[].stateStartTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.stateTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.statusHistory[].stateStartTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.status.stateStartTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.creator"] = "${creatorID}"
		visitor.replacePaths[".status.observedState.outputUri"] = "gs://dataproc-staging-us-central1-${projectNumber}-h/google-cloud-dataproc-metainfo/fffc/jobs/srvls-batch/driveroutput"
	}

	// Specific to Firestore
	visitor.replacePaths[".status.observedState.earliestVersionTime"] = mockgcpregistry.PlaceholderTime

	// Specific to Pubsub
	visitor.replacePaths[".snapshots[].expireTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to Sql
	visitor.replacePaths[".items[].etag"] = "abcdef0123A="
	visitor.replacePaths[".status.firstIpAddress"] = "10.1.2.3"
	visitor.replacePaths[".status.publicIpAddress"] = "10.1.2.3"
	visitor.replacePaths[".status.ipAddress"] = "10.1.2.3"
	visitor.replacePaths[".status.serverCaCert.cert"] = "-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n"
	visitor.replacePaths[".status.serverCaCert.commonName"] = "common-name"
	visitor.replacePaths[".status.serverCaCert.createTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.serverCaCert.expirationTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.serverCaCert.sha1Fingerprint"] = "12345678"
	visitor.replacePaths[".status.serviceAccountEmailAddress"] = "p${projectNumber}-abcdef@gcp-sa-cloud-sql.iam.gserviceaccount.com"
	if u.GroupVersionKind().Group == "sql.cnrm.cloud.google.com" && u.GroupVersionKind().Kind == "SQLSSLCert" {
		visitor.replacePaths[".status.certSerialNumber"] = "0"
		visitor.replacePaths[".status.sha1Fingerprint"] = mocksql.DummySha1Fingerprint
		visitor.replacePaths[".spec.resourceID"] = mocksql.DummySha1Fingerprint
		visitor.replacePaths[".status.privateKey"] = mocksql.DummyPrivateKey
		visitor.replacePaths[".status.serverCaCert"] = mocksql.DummyServerCaCert
		visitor.replacePaths[".status.expirationTime"] = mockgcpregistry.PlaceholderTime
	}
	if u.GroupVersionKind().Group == "sql.cnrm.cloud.google.com" && u.GroupVersionKind().Kind == "SQLInstance" {
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			if path == ".status.pscServiceAttachmentLink" {
				return sqlPscServiceAttachmentRegex.ReplaceAllString(s, "projects/tenanta-tp/regions/$1/serviceAttachments/a-abcdef-psc-service-attachment-0123456789abcdef")
			}
			return s
		})
	}

	// Specific to IAM
	if u.GroupVersionKind().Group == "iam.cnrm.cloud.google.com" && u.GroupVersionKind().Kind == "IAMServiceAccountKey" {
		visitor.replacePaths[".status.privateKey"] = mockiam.DummyPrivateKey
		visitor.replacePaths[".status.publicKey"] = mockiam.DummyPublicKeyData
	}

	// Specific to KMS
	if u.GroupVersionKind().Group == "kms.cnrm.cloud.google.com" && u.GroupVersionKind().Kind == "KMSSecretCiphertext" {
		visitor.replacePaths[".status.ciphertext"] = mockkms.DummyCiphertext
		visitor.replacePaths[".spec.resourceID"] = mockkms.DummyCiphertext
	}

	// Specific to PrivateCA
	if u.GroupVersionKind().Group == "privateca.cnrm.cloud.google.com" && u.GroupVersionKind().Kind == "PrivateCACertificateAuthority" {
		visitor.replacePaths[".status.caCertificateDescriptions[].authorityKeyId.keyId"] = mockprivateca.DummyKeyID
		visitor.replacePaths[".status.caCertificateDescriptions[].subjectKeyId.keyId"] = mockprivateca.DummyKeyID
		visitor.replacePaths[".status.caCertificateDescriptions[].certFingerprint.sha256Hash"] = mockprivateca.DummySHA256
		visitor.replacePaths[".status.caCertificateDescriptions[].tbsCertificateDigest"] = mockprivateca.DummySHA256
		visitor.replacePaths[".status.caCertificateDescriptions[].subjectDescription.hexSerialNumber"] = mockprivateca.DummyHexSerialNumber
		visitor.replacePaths[".status.pemCaCertificates[]"] = mockprivateca.DummyPEMCACertificates
	}

	// Specific to VertexAI
	visitor.replacePaths[".status.observedState.versionCreateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.observedState.versionUpdateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.blobStoragePathPrefix"] = "cloud-ai-platform-00000000-1111-2222-3333-444444444444"
	visitor.replacePaths[".status.observedState.blobStoragePathPrefix"] = "cloud-ai-platform-00000000-1111-2222-3333-444444444444"
	visitor.replacePaths[".status.state[].diskUtilizationBytes"] = "1"
	visitor.replacePaths[".creator"] = "${creatorID}"
	visitor.replacePaths[".status.observedState.state[].diskUtilizationBytes"] = "1"

	// Specific to Monitoring
	visitor.replacePaths[".status.creationRecord[].mutateTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.creationRecord[].mutatedBy"] = "user@google.com"
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if path == ".spec.conditions[].name" {
			tokens := strings.Split(s, "/")
			if len(tokens) == 6 && tokens[4] == "conditions" {
				tokens[5] = "${conditionId}"
			}
			s = strings.Join(tokens, "/")
		}
		return s
	})

	// Specific to GCS
	visitor.ReplacePath(".spec.softDeletePolicy.effectiveTime", mockgcpregistry.PlaceholderTime)
	visitor.ReplacePath(".status.observedState.softDeletePolicy.effectiveTime", mockgcpregistry.PlaceholderTime)

	// Specific to Redis
	visitor.replacePaths[".status.host"] = "10.20.30.40"
	visitor.replacePaths[".status.currentLocationId"] = "us-central1-a"
	visitor.replacePaths[".status.nodes[].zone"] = "us-central1-a"

	// Specific to Compute
	visitor.removePaths.Insert(".status.currentActions")
	visitor.replacePaths[".status.status.isStable"] = true
	visitor.replacePaths[".status.observedState.certificateID"] = 1111111111111111
	visitor.replacePaths[".status.instanceId"] = "1111111111111111"
	visitor.replacePaths[".status.gatewayId"] = 1111111111111111
	visitor.replacePaths[".status.proxyId"] = 1111111111111111
	visitor.replacePaths[".status.mapId"] = 1111111111111111
	visitor.replacePaths[".status.id"] = 1111111111111111
	visitor.replacePaths[".status.certificateId"] = 1111111111111111
	visitor.replacePaths[".status.labelFingerprint"] = "abcdef0123A="
	visitor.replacePaths[".status.fingerprint"] = "abcdef0123A="
	visitor.replacePaths[".status.observedState.id"] = 1111111111111111
	visitor.replacePaths[".status.generatedId"] = 1111111111111111

	// Specific to Container
	if u.GroupVersionKind().Group == "container.cnrm.cloud.google.com" {
		visitor.replacePaths[".status.endpoint"] = "1.23.456.78"
		visitor.replacePaths[".status.masterVersion"] = "1.30.5-gke.1014001"
		visitor.replacePaths[".status.observedState.version"] = "1.30.5-gke.1014001"
		visitor.replacePaths[".status.observedState.masterAuth.clusterCaCertificate"] = "1234567890abcdefghijklmn"
		visitor.replacePaths[".status.observedState.privateClusterConfig.privateEndpoint"] = "10.128.0.2"
		visitor.replacePaths[".status.observedState.privateClusterConfig.publicEndpoint"] = "8.8.8.8"

		endpoint, _, _ := unstructured.NestedString(u.Object, "status", "observedState", "controlPlaneEndpointsConfig", "dnsEndpointConfig", "endpoint")
		if endpoint != "" {
			tokens := strings.Split(endpoint, "-")
			if len(tokens) > 2 {
				endpoint = strings.Replace(endpoint, tokens[1], "12345trewq", 1)
				endpoint = strings.Replace(endpoint, fmt.Sprintf("%d", project.ProjectNumber), "${projectNumber}", -1)
			}
		} else {
			endpoint = "gke-12345trewq-${projectNumber}.us-central1.gke.goog"
		}
		visitor.replacePaths[".status.observedState.controlPlaneEndpointsConfig.dnsEndpointConfig.endpoint"] = endpoint

		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			// Replace GKE instance group manager names
			// format: gke-cluster-sample-<something>-nodepool-sample-<uniqueid>-grp
			// or gke-cluster-sample-<something>-default-pool-<something>-grp
			// Normalize to: gke-containercluster-abcdef-<nodepool-suffix>-grp
			reNodePoolIGM := regexp.MustCompile(`instanceGroupManagers/gke-[a-z0-9\-]+-nodepool-sample-([a-z0-9]+)-grp`)
			s = reNodePoolIGM.ReplaceAllStringFunc(s, func(match string) string {
				submatches := reNodePoolIGM.FindStringSubmatch(match)
				return "instanceGroupManagers/gke-containercluster-abcdef-nodepool-sample-" + submatches[1] + "-grp"
			})

			reNodePoolIG := regexp.MustCompile(`instanceGroups/gke-[a-z0-9\-]+-nodepool-sample-([a-z0-9]+)-grp`)
			s = reNodePoolIG.ReplaceAllStringFunc(s, func(match string) string {
				submatches := reNodePoolIG.FindStringSubmatch(match)
				return "instanceGroups/gke-containercluster-abcdef-nodepool-sample-" + submatches[1] + "-grp"
			})

			reDefaultPoolIGM := regexp.MustCompile(`instanceGroupManagers/gke-[a-z0-9\-]+-default-pool(-[a-z0-9]+)?-grp`)
			s = reDefaultPoolIGM.ReplaceAllString(s, "instanceGroupManagers/gke-containercluster-abcdef-default-pool-grp")

			reDefaultPoolIG := regexp.MustCompile(`instanceGroups/gke-[a-z0-9\-]+-default-pool(-[a-z0-9]+)?-grp`)
			s = reDefaultPoolIG.ReplaceAllString(s, "instanceGroups/gke-containercluster-abcdef-default-pool-grp")

			// Normalize GKE versions (e.g. 1.35.5-gke.1163012 -> 1.30.5-gke.1014001)
			reGKEVersion := regexp.MustCompile(`\b\d+\.\d+\.\d+-gke\.\d+\b`)
			s = reGKEVersion.ReplaceAllString(s, "1.30.5-gke.1014001")

			return s
		})
	}

	// Specific to Certificate Manager
	visitor.replacePaths[".status.dnsResourceRecord[].data"] = "${uniqueId}"

	// Specific to Secret Manager
	visitor.replacePaths[".spec.expireTime"] = "2025-10-03T15:01:23Z"

	// Specific to MonitoringDashboard
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".alertChart.alertPolicyRef.external") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 {
				switch tokens[len(tokens)-2] {
				case "alertPolicies":
					s = strings.ReplaceAll(s, tokens[len(tokens)-1], "${alertPolicyID}")
				}
			}
		}
		return s
	})
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".policyRefs[].external") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 {
				switch tokens[len(tokens)-2] {
				case "alertPolicies":
					s = strings.ReplaceAll(s, tokens[len(tokens)-1], "${alertPolicyID}")
				}
			}
		}
		return s
	})
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".notificationChannels[]") || strings.HasSuffix(path, ".notificationChannels[].external") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 {
				switch tokens[len(tokens)-2] {
				case "notificationChannels":
					s = strings.ReplaceAll(s, tokens[len(tokens)-1], "${notificationChannelID}")
				}
			}
		}
		return s
	})

	// Specific to EssentialContactContact
	visitor.replacePaths[".validateTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to DataFlow
	visitor.replacePaths[".status.jobId"] = "${jobID}"

	// Specific to DataPlex
	visitor.replacePaths[".status.observedState.status.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.importResult.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.metastoreStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.assetStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.resourceStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.securityStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.discoveryStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.discoveryStatus.lastRunTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.executionStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.executionStatus.latestJob.uid"] = "0123456789abcdef"
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".status.observedState.executionStatus.latestJob.name") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 {
				switch tokens[len(tokens)-2] {
				case "jobs":
					s = strings.ReplaceAll(s, tokens[len(tokens)-1], "0123456789abcdef")
				}
			}
		}
		return s
	})

	// Specific to SecretManager
	visitor.replacePaths[".expireTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to CloudIdentityMembership
	visitor.replacePaths[".membership.createTime"] = "2025-01-17T18:51:02.320337735Z"
	visitor.replacePaths[".membership.updateTime"] = "2025-01-17T18:51:02.320337735Z"

	// Specific to BigQueryConnectionConnection.
	visitor.replacePaths[".status.observedState.aws.accessRole.identity"] = "048077221682493034546"
	visitor.replacePaths[".status.observedState.azure.identity"] = "117243083562690747295"
	visitor.replacePaths[".status.observedState.cloudResource.serviceAccountID"] = "bqcx-${projectNumber}-abcd@gcp-sa-bigquery-condel.iam.gserviceaccount.com"
	visitor.replacePaths[".status.observedState.cloudSQL.serviceAccountID"] = "service-${projectNumber}@gcp-sa-bigqueryconnection.iam.gserviceaccount.com"
	visitor.replacePaths[".status.observedState.spark.serviceAccountID"] = "bqcx-${projectNumber}-abcd@gcp-sa-bigquery-condel.iam.gserviceaccount.com"

	// Specific to AssetSavedQuery
	visitor.replacePaths[".status.observedState.lastUpdateTime"] = "2025-04-14T20:19:35.325343Z"
	visitor.replacePaths[".lastUpdateTime"] = "2025-04-14T20:19:35.325343Z"

	// Specific to BigQueryMigrationMigrationWorkflow
	if u.GetKind() == "BigQueryMigrationMigrationWorkflow" {
		visitor.replacePaths[".status.observedState.createTime"] = mockgcpregistry.PlaceholderTime
		visitor.replacePaths[".status.observedState.lastUpdateTime"] = mockgcpregistry.PlaceholderTime
		visitor.replacePaths[".status.observedState.state"] = "RUNNING"
	}

	// Specific to NetappReplication
	if u.GetKind() == "NetappReplication" {
		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			if path == ".status.observedState.transferStats" {
				if strings.Contains(t.Name(), "netappreplication-minimal") {
					m["lagDuration"] = "5m49s"
					m["lastTransferEndTime"] = "2026-11-29T21:54:34Z"
					m["totalTransferDuration"] = "2s"
					m["transferBytes"] = int64(20336)
				} else if strings.Contains(t.Name(), "netappreplication-maximal") {
					m["lagDuration"] = "4m38s"
					m["lastTransferEndTime"] = "2026-11-29T22:07:33Z"
					m["totalTransferDuration"] = "3s"
					m["transferBytes"] = int64(20336)
				}
			}
		})
	}

	// Specific to RedisCluster
	visitor.replacePaths[".status.observedState.encryptionInfo.lastUpdateTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to BigQueryAnalyticsHubSubscription
	if u.GetKind() == "BigQueryAnalyticsHubSubscription" {
		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			if path == ".status.observedState.linkedDatasetMap" {
				for k, v := range m {
					normalizedKey := strings.ReplaceAll(k, project.ProjectID, "${projectId}")
					if project.ProjectNumber != 0 {
						normalizedKey = strings.ReplaceAll(normalizedKey, fmt.Sprintf("%d", project.ProjectNumber), "${projectNumber}")
					}
					normalizedKey = strings.ReplaceAll(normalizedKey, uniqueID, "${uniqueId}")
					if normalizedKey != k {
						delete(m, k)
						m[normalizedKey] = v
					}
				}
			}
		})
	}

	// Specific to ManagedKafkaConsumerGroup
	if u.GetKind() == "ManagedKafkaConsumerGroup" {
		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			if path == ".status.observedState.topics" {
				for k, v := range m {
					normalizedKey := strings.ReplaceAll(k, project.ProjectID, "${projectId}")
					if project.ProjectNumber != 0 {
						normalizedKey = strings.ReplaceAll(normalizedKey, fmt.Sprintf("%d", project.ProjectNumber), "${projectNumber}")
					}
					normalizedKey = strings.ReplaceAll(normalizedKey, uniqueID, "${uniqueId}")
					if normalizedKey != k {
						delete(m, k)
						m[normalizedKey] = v
					}
				}
			}
		})
	}

	// Specific to BigQueryDataTransferConfig
	if u.GetKind() == "BigQueryDataTransferConfig" {
		visitor.replacePaths[".status.observedState.nextRunTime"] = mockgcpregistry.PlaceholderTime
		visitor.replacePaths[".status.observedState.ownerInfo.email"] = "user@google.com"
		visitor.replacePaths[".status.observedState.userID"] = "0000000000000000000"
		visitor.removePaths.Insert(".status.observedState.state") // data transfer run state, which depends on timing
	}
	if u.GetKind() == "BigQueryJob" {
		visitor.replacePaths[".status.userEmail"] = "user@google.com"
	}
	if u.GetKind() == "DataformFolder" || u.GetKind() == "DataformTeamFolder" {
		visitor.removePaths.Insert(".status.observedState.internalMetadata")
	}
	// Specific to AIPlatformSchedule
	if u.GetKind() == "AIPlatformSchedule" {
		visitor.replacePaths[".spec.startTime"] = mockgcpregistry.PlaceholderTime
		visitor.replacePaths[".spec.endTime"] = mockgcpregistry.PlaceholderTime
	}
	if u.GetKind() == "DocumentAIProcessorVersion" {
		visitor.replacePaths[".status.observedState.create_time"] = mockgcpregistry.PlaceholderTime
	}
	if u.GetKind() == "ComputeGlobalVMExtensionPolicy" {
		// rolloutOperation contains dynamic rollout timestamps and timing-dependent async zone rollout states in real GCP.
		visitor.removePaths.Insert(".status.observedState.rolloutOperation")
	}
	if u.GetKind() == "DataprocBatch" {
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			if path == ".status.observedState.operation" {
				tokens := strings.Split(s, "/operations/")
				if len(tokens) == 2 {
					return tokens[0] + "/operations/00000000-0000-0000-0000-000000000001"
				}
			}
			return s
		})
	}
	if u.GetKind() == "CloudBuildBuild" {
		visitor.replacePaths[".status.observedState.startTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.finishTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.createTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.steps[].pullTiming.startTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.steps[].pullTiming.endTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.steps[].timing.startTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.steps[].timing.endTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.timing.BUILD.startTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.timing.BUILD.endTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.timing.FETCHSOURCE.startTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.timing.FETCHSOURCE.endTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.timing.PUSH.startTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.timing.PUSH.endTime"] = mockgcpregistry.PlaceholderTimestamp
	}

	// Specific to Metastore
	switch u.GetKind() {
	case "MetastoreBackup":
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			if strings.HasSuffix(path, ".hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir") {
				return normalizeMetastoreBucketURI(s)
			}
			return s
		})
	case "MetastoreFederation":
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			if path == ".status.observedState.endpointURI" {
				return normalizeMetastoreEndpointURI(s)
			}
			return s
		})
	case "MetastoreService":
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			if path == ".status.observedState.endpointURI" {
				return normalizeMetastoreEndpointURI(s)
			}
			if path == ".status.observedState.artifactGCSURI" {
				return normalizeMetastoreBucketURI(s)
			}
			return s
		})
	}

	// Specific to Datacatalog
	visitor.replacePaths[".dataCatalogTimestamps.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".dataCatalogTimestamps.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.dataCatalogTimestamps.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.dataCatalogTimestamps.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".sourceSystemTimestamps.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".sourceSystemTimestamps.updateTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to Eventarc
	visitor.replacePaths[".pubsubTopic"] = "projects/${projectId}/topics/eventarc-channel-us-central1-eventarcchannel-minimal-${uniqueId}-123"
	visitor.replacePaths[".response.pubsubTopic"] = "projects/${projectId}/topics/eventarc-channel-us-central1-eventarcchannel-minimal-${uniqueId}-123"
	visitor.replacePaths[".status.observedState.pubsubTopic"] = "projects/${projectId}/topics/eventarc-channel-us-central1-eventarcchannel-minimal-${uniqueId}-123"

	// Specific to IAPSettings
	// Works around mockgcp/mockcompute/normalize.go globally replacing the backend service name
	// with ${backendServiceID}. This relies on tests/e2e/unified_test.go calling buildKRMNormalizer
	// before serviceReplacements.VisitUnstructured(u), allowing expectedName to be captured
	// from spec before serviceReplacements clobbers it.
	if u.GetKind() == "IAPSettings" {
		serviceRefName, _, _ := unstructured.NestedString(u.Object, "spec", "computeServiceRef", "serviceRef", "name")
		if serviceRefName != "" {
			expectedName := serviceRefName
			if uniqueID != "" {
				expectedName = strings.ReplaceAll(serviceRefName, uniqueID, "${uniqueId}")
			}
			visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
				if path == ".spec.computeServiceRef.serviceRef.name" {
					return expectedName
				}
				if path == ".status.externalRef" && strings.Contains(s, "/services/${backendServiceID}") {
					return strings.ReplaceAll(s, "/services/${backendServiceID}", "/services/"+expectedName)
				}
				return s
			})
		}
	}

	// Specific to WorflowsWorkflow
	visitor.replacePaths[".status.observedState.revisionId"] = "revision-id-placeholder"
	visitor.replacePaths[".status.observedState.revisionCreateTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to CCInsightsPhraseMatcher
	visitor.replacePaths[".status.observedState.activationUpdateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.revisionID"] = "revision-id-placeholder"

	// Specific to DocumentAIProcessor
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".status.observedState.processorVersionAliases[].processorVersion") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 {
				switch tokens[len(tokens)-2] {
				case "processorVersions":
					s = strings.ReplaceAll(s, tokens[len(tokens)-1], "${processorVersionID}")
				}
			}
		}
		return s
	})
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".status.observedState.defaultProcessorVersion") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 && tokens[len(tokens)-2] == "processorVersions" {
				tokens[len(tokens)-1] = "${processorVersionID}"
				s = strings.Join(tokens, "/")
			}
		}
		return s
	})

	// Specific to VMwareEngineNetwork
	// normalize "observedState.vpcNetworks[].network"
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".observedState.vpcNetworks[].network") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 && tokens[len(tokens)-2] == "networks" {
				tokens[len(tokens)-1] = "${networkId}"
				s = strings.Join(tokens, "/")
			}
		}
		return s
	})

	// Specific to BackupPlanDR
	// normalize "status.observedState.dataSource"
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if strings.HasSuffix(path, ".status.observedState.dataSource") {
			tokens := strings.Split(s, "/")
			if len(tokens) >= 2 && tokens[len(tokens)-2] == "dataSources" {
				tokens[len(tokens)-1] = "${dataSourceID}"
				s = strings.Join(tokens, "/")
			}
		}
		return s
	})

	// Specific to NetworkManagement
	visitor.replacePaths[".status.observedState.reachabilityDetails.verifyTime"] = "2025-01-01T12:34:56.123456Z"
	visitor.replacePaths[".status.observedState.reachabilityDetails.traces[].endpointInfo.sourcePort"] = "12345"

	// Specific to OrgPolicy
	visitor.replacePaths[".status.observedState.spec.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.observedState.dryRunSpec.updateTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to RunJob
	visitor.replacePaths[".status.terminalCondition[].lastTransitionTime"] = mockgcpregistry.PlaceholderTime
	visitor.replacePaths[".status.creator"] = "test@google.com"
	visitor.replacePaths[".status.lastModifier"] = "test@google.com"

	// Specific to RunService
	visitor.replacePaths[".status.terminalCondition.lastTransitionTime"] = mockgcpregistry.PlaceholderTime

	// Specific to RunWorkerPool
	if u.GetKind() == "RunWorkerPool" {
		visitor.replacePaths[".status.observedState.deleteTime"] = mockgcpregistry.PlaceholderTimestamp
		visitor.replacePaths[".status.observedState.expireTime"] = mockgcpregistry.PlaceholderTimestamp
	}

	// Specific to Workflows
	visitor.replacePaths[".status.observedState.validateTime"] = mockgcpregistry.PlaceholderTime

	// Specific to IAMServiceAccountKey
	visitor.replacePaths[".status.validAfter"] = mockgcpregistry.PlaceholderTime

	// TODO: This should not be needed, we want to avoid churning the kube objects
	visitor.sortSlices.Insert(".spec.access")
	visitor.sortSlices.Insert(".spec.nodeConfig.oauthScopes")

	if u.GetKind() == "Project" {
		// For some tests that talk to the Mock Resource Manager, the Project object's ProjectID and ProjectNumber are dynamcially generated.
		// We do not want to overrride this with the default mocked Project "mock-project".
		visitor.replacePaths[".status.number"] = "${projectNumber}"
	}

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		return strings.ReplaceAll(s, project.ProjectID, "${projectId}")
	})

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		return strings.ReplaceAll(s, fmt.Sprintf("%d", project.ProjectNumber), "${projectNumber}")
	})

	if uniqueID != "" {
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			return strings.ReplaceAll(s, uniqueID, "${uniqueId}")
		})
	}

	// TODO: Only for some objects?
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		r := regexp.MustCompile(regexp.QuoteMeta(`deleted:serviceAccount:gsa-${uniqueId}@${projectId}.iam.gserviceaccount.com?uid=`) + `.*`)
		return r.ReplaceAllLiteralString(s, "deleted:serviceAccount:gsa-${uniqueId}@${projectId}.iam.gserviceaccount.com?uid=12345678")
	})

	// Try to extract resource IDs from links and replace them
	{
		name, _, _ := unstructured.NestedString(u.Object, "status", "observedState", "name")
		if name == "" {
			name, _, _ = unstructured.NestedString(u.Object, "status", "name")
		}
		tokens := strings.Split(name, "/")
		if len(tokens) >= 2 {
			typeName := tokens[len(tokens)-2]
			id := tokens[len(tokens)-1]

			// Remove any "verbs" we might be picking up by mistake
			// e.g. https://cloudresourcemanager.googleapis.com/v3/folders/${folderID}:move?alt=json&prettyPrint=false
			if strings.Contains(id, ":") {
				id = strings.Split(id, ":")[0]
			}

			if typeName == "datasets" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${datasetId}")
				})
			}
			if typeName == "folders" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${folderId}")
				})
			}
			if typeName == "alertPolicies" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${alertPolicyId}")
				})
			}
			if typeName == "tensorboards" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${tensorboardID}")
				})
			}
			if typeName == "batchPredictionJobs" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${batchPredictionJobID}")
				})
			}
			if typeName == "cachedContents" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${cachedContentID}")
				})
			}
			if typeName == "nasJobs" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${nasJobID}")
				})
			}
			if typeName == "experiments" && len(tokens) >= 4 && tokens[len(tokens)-4] == "tensorboards" {
				tensorboardID := tokens[len(tokens)-3]
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, tensorboardID, "${tensorboardID}")
				})
			}
			if typeName == "notificationChannels" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${notificationChannelID}")
				})
			}
			if typeName == "transferConfigs" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${transferConfigID}")
				})
			}
			if typeName == "processors" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${processorID}")
				})
			}
			if typeName == "indexes" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${indexID}")
				})
			}
			if typeName == "schedules" {
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, id, "${scheduleID}")
				})
			}
		}

		id, _, _ := unstructured.NestedString(u.Object, "status", "selfLinkWithId")
		if id != "" {
			tokens := strings.Split(id, "/")
			n := len(tokens)
			if n >= 2 {
				typeName := tokens[len(tokens)-2]
				id := tokens[len(tokens)-1]
				if typeName == "targetGrpcProxies" {
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, id, "${targetGrpcProxiesID}")
					})
				}
			}
		}
		observedStateId, _, _ := unstructured.NestedString(u.Object, "status", "observedState", "selfLinkWithID")
		if observedStateId != "" {
			tokens := strings.Split(observedStateId, "/")
			n := len(tokens)
			if n >= 2 {
				typeName := tokens[len(tokens)-2]
				id := tokens[len(tokens)-1]
				if typeName == "networkEdgeSecurityServices" {
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, id, "${networkEdgeSecurityServiceID}")
					})
				}
			}
		}
		// Get firewall policy id from firewall policy rule's externalRef and replace it
		externalRef, _, _ := unstructured.NestedString(u.Object, "status", "externalRef")
		if externalRef != "" {
			tokens := strings.Split(externalRef, "/")
			n := len(tokens)
			if n >= 2 {
				typeName := tokens[len(tokens)-2]
				switch typeName {
				case "contacts":
					// "projects/${projectNumber}/contacts/${contactId}"
					needle := "contacts/" + tokens[len(tokens)-1]
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, needle, "contacts/${contactId}")
					})
				case "rules":
					// Get firewall policy id from firewall policy rule's externalRef and replace it
					// e.g. "locations/global/firewallPolicies/${firewallPolicyID}/rules/9000"
					if n >= 3 {
						firewallPolicyId := tokens[len(tokens)-3]
						visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
							return strings.ReplaceAll(s, firewallPolicyId, "${firewallPolicyID}")
						})
					}
				case "processorVersions":
					// Get processor id and version id from processor version's externalRef and replace it
					// e.g. "projects/${projectId}/locations/us/processors/7f8f177e3b9cc6d9/processorVersions/1954ace3de6"
					if n >= 3 {
						processorId := tokens[len(tokens)-3]
						processorVersionId := tokens[len(tokens)-1]
						visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
							return strings.ReplaceAll(s, processorId, "${processorID}")
						})
						visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
							return strings.ReplaceAll(s, processorVersionId, "${processorVersionID}")
						})
					}
				// Replace the server generated group id
				case "groups":
					// e.g. "groups/194f77d03ad"
					groupId := tokens[len(tokens)-1]
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, groupId, "${groupID}")
					})
				case "memberships":
					// e.g. "groups/194f77d03ad/memberships/196a3927214"
					if n >= 3 {
						groupId := tokens[len(tokens)-3]
						visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
							return strings.ReplaceAll(s, groupId, "${groupID}")
						})
						membershipId := tokens[len(tokens)-1]
						visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
							return strings.ReplaceAll(s, membershipId, "${membershipID}")
						})
					}
				case "keyHandles":
					uuid := tokens[len(tokens)-1]
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, uuid, "${keyHandleID}")
					})
				case "workloads":
					workloadId := tokens[len(tokens)-1]
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, workloadId, "${workloadID}")
					})
				case "folders":
					folderId := tokens[len(tokens)-1]
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, folderId, "${folderID}")
					})
				}
			}
		}

		resourceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
		if resourceID != "" {
			switch u.GroupVersionKind() {
			case schema.GroupVersionKind{Group: "monitoring.cnrm.cloud.google.com", Version: "v1beta1", Kind: "MonitoringUptimeCheckConfig"}:
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, resourceID, "${uptimeCheckConfigId}")
				})

			case schema.GroupVersionKind{Group: "monitoring.cnrm.cloud.google.com", Version: "v1beta1", Kind: "MonitoringGroup"}:
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, resourceID, "${monitoringGroupID}")
				})

			case schema.GroupVersionKind{Group: "cloudidentity.cnrm.cloud.google.com", Version: "v1beta1", Kind: "CloudIdentityGroup"}:
				tokens := strings.Split(resourceID, "/")
				n := len(tokens)
				// groups/{groupID}
				if n >= 2 {
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, tokens[len(tokens)-1], "${groupID}")
					})
				}
				// {groupID}
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, resourceID, "${groupID}")
				})

			case schema.GroupVersionKind{Group: "cloudidentity.cnrm.cloud.google.com", Version: "v1beta1", Kind: "CloudIdentityMembership"}:
				visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
					return strings.ReplaceAll(s, resourceID, "${membershipID}")
				})
			}
		}

		selfLink, _, _ := unstructured.NestedString(u.Object, "status", "selfLink")
		if selfLink != "" {
			switch u.GroupVersionKind() {
			case schema.GroupVersionKind{Group: "compute.cnrm.cloud.google.com", Version: "v1beta1", Kind: "ComputeFirewallPolicy"}:
				// https://www.googleapis.com/compute/beta/locations/global/firewallPolicies/1059732409893
				selfLink = strings.TrimPrefix(selfLink, "https://www.googleapis.com/compute/v1/locations/global/")
				tokens := strings.Split(selfLink, "/")
				n := len(tokens)
				if n >= 2 {
					visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
						return strings.ReplaceAll(s, tokens[len(tokens)-1], "${firewallPolicyID}")
					})
				}
			}
		}
	}

	if testgcp.TestOrgID.Get() != "" {
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			return strings.ReplaceAll(s, "organizations/"+testgcp.TestOrgID.Get(), "organizations/${organizationID}")
		})
	}

	if billingAccountID := testgcp.TestBillingAccountID.Get(); billingAccountID != "" && billingAccountID != "123456-777777-000001" {
		visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
			return strings.ReplaceAll(s, billingAccountID, "123456-777777-000001")
		})
	}

	return visitor
}

func setStringAtPath(m map[string]any, atPath string, newValue string) error {
	visitor := objectWalker{}

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if path == atPath {
			return newValue
		}
		return s
	})

	if err := visitor.visitMap(m, ""); err != nil {
		return err
	}
	return nil
}

type objectWalker struct {
	t *testing.T

	removePaths              sets.Set[string]
	sortSlices               sets.Set[string]
	sortSlicesBy             []sortSliceBy
	sortAndDeduplicateSlices sets.Set[string]
	replacePaths             map[string]any
	stringTransforms         []func(path string, value string) string
	objectTransforms         []func(path string, value map[string]any)
	sliceTransforms          []func(path string, value []any) []any

	stringReplacements []stringReplacement
}

type sortSliceBy struct {
	path   string
	sortBy string
}

func (o *sortSliceBy) sortSlice(s []any) ([]any, error) {
	sort.Slice(s, func(i, j int) bool {
		m1, _ := s[i].(map[string]any)
		m2, _ := s[j].(map[string]any)
		var v1, v2 any
		if m1 != nil {
			v1 = m1[o.sortBy]
		}
		if m2 != nil {
			v2 = m2[o.sortBy]
		}

		s1 := fmt.Sprintf("%v", v1)
		s2 := fmt.Sprintf("%v", v2)
		return s1 < s2
	})
	return s, nil
}

type stringReplacement struct {
	Find    string
	Replace string
}

func newObjectWalker(t *testing.T) *objectWalker {
	return &objectWalker{
		t:                        t,
		removePaths:              sets.New[string](),
		sortSlices:               sets.New[string](),
		sortAndDeduplicateSlices: sets.New[string](),
		replacePaths:             make(map[string]any),
	}
}

func (o *objectWalker) ReplacePath(path string, v any) {
	if v2, found := o.replacePaths[path]; found && !reflect.DeepEqual(v, v2) {
		o.t.Fatalf("objectWalker has duplicate ReplacePath %q", path)
	}

	o.replacePaths[path] = v
}

func (o *objectWalker) ReplaceStringValue(oldValue string, newValue string) {
	// Check for duplicates
	for _, replacement := range o.stringReplacements {
		if replacement.Find == oldValue {
			if replacement.Replace == newValue {
				// Already have this replacement, no point adding it twice
				return
			}
			o.t.Fatalf("FAIL: objectWalker has duplicate ReplaceStringValue %q=%q and %q=%q", oldValue, replacement.Replace, oldValue, newValue)
		}
	}

	o.stringReplacements = append(o.stringReplacements, stringReplacement{Find: oldValue, Replace: newValue})

	// Make sure the biggest replacements are first, to avoid substring replacement non-determinism
	// e.g. subnetwork-a => ${subnet} but network-a => ${network}
	sort.Slice(o.stringReplacements, func(i, j int) bool {
		return len(o.stringReplacements[i].Find) > len(o.stringReplacements[j].Find)
	})
}

func (o *objectWalker) TransformString(targetPath string, transform func(string) string) {
	o.stringTransforms = append(o.stringTransforms, func(path string, s string) string {
		if path == targetPath {
			return transform(s)
		}
		return s
	})
}

func (o *objectWalker) TransformLRO(transform func(map[string]any)) {
	o.objectTransforms = append(o.objectTransforms, func(path string, m map[string]any) {
		selfLink, _ := m["selfLink"].(string)
		if strings.Contains(selfLink, "/operations/") {
			transform(m)
		}
	})
}

func (o *objectWalker) TransformObject(targetPath string, transform func(map[string]any)) {
	o.objectTransforms = append(o.objectTransforms, func(path string, m map[string]any) {
		if path == targetPath {
			transform(m)
		}
	})
}

func (o *objectWalker) RemovePath(path string) {
	o.removePaths.Insert(path)
}

func (o *objectWalker) SortSlice(path string) {
	o.sortSlices.Insert(path)
}

func (o *objectWalker) SortSliceBy(path string, sortBy string) {
	o.sortSlicesBy = append(o.sortSlicesBy, sortSliceBy{path: path, sortBy: sortBy})
}

func (o *objectWalker) visitAny(v any, path string) (any, error) {
	if v == nil {
		return v, nil
	}
	switch v := v.(type) {
	case map[string]any:
		if err := o.visitMap(v, path); err != nil {
			return nil, err
		}
		return v, nil
	case []any:
		return o.visitSlice(v, path)
	case []string:
		var slice []any
		for _, s := range v {
			slice = append(slice, s)
		}
		return o.visitSlice(slice, path)
	case int, int32, int64, float32, float64, bool:
		return o.visitPrimitive(v, path)
	case string:
		return o.visitString(v, path)
	default:
		return nil, fmt.Errorf("unhandled type at path %q: %T", path, v)
	}
}

func (o *objectWalker) visitMap(m map[string]any, path string) error {
	for _, fn := range o.objectTransforms {
		fn(path, m)
	}

	for k, v := range m {
		childPath := path + "." + k
		if o.removePaths.Has(childPath) {
			delete(m, k)
			continue // nothing left to process
		}

		if v2, found := o.replacePaths[childPath]; found {
			if v != nil && v != "null" { // don't replace nil/null values
				m[k] = v2
				continue // replacement value is assumed to be normalized
			}
		}

		v2, err := o.visitAny(v, childPath)
		if err != nil {
			return err
		}
		m[k] = v2
		v = v2
	}

	return nil
}

func sortSlice(s []any, deduplicate bool) ([]any, error) {
	type entry struct {
		o       any
		sortKey string
	}

	var entries []entry
	for i := range s {
		j, err := json.Marshal(s[i])
		if err != nil {
			return nil, fmt.Errorf("error converting to json: %w", err)
		}
		entries = append(entries, entry{o: s[i], sortKey: string(j)})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].sortKey < entries[j].sortKey
	})

	out := make([]any, 0, len(s))
	for i := range s {
		if deduplicate && i > 0 && entries[i].sortKey == entries[i-1].sortKey {
			continue
		}
		out = append(out, entries[i].o)
	}

	return out, nil
}

func (o *objectWalker) visitSlice(s []any, path string) (any, error) {
	for _, fn := range o.sliceTransforms {
		s = fn(path+"[]", s)
	}

	for i, v := range s {
		v2, err := o.visitAny(v, path+"[]")
		if err != nil {
			return nil, err
		}
		s[i] = v2
	}

	// Note: do sorting "last" so we sort normalized values
	if o.sortSlices.Has(path) {
		sorted, err := sortSlice(s, false)
		if err != nil {
			return s, err
		}
		s = sorted
	}

	for _, sortSlice := range o.sortSlicesBy {
		if sortSlice.path == path {
			sorted, err := sortSlice.sortSlice(s)
			if err != nil {
				return s, err
			}
			s = sorted
		}
	}

	if o.sortAndDeduplicateSlices.Has(path) {
		sorted, err := sortSlice(s, true)
		if err != nil {
			return s, err
		}
		s = sorted
	}

	return s, nil
}

func (o *objectWalker) visitPrimitive(v any, _ string) (any, error) {
	return v, nil
}

func (o *objectWalker) visitString(s string, path string) (string, error) {
	for _, stringReplacement := range o.stringReplacements {
		s = strings.ReplaceAll(s, stringReplacement.Find, stringReplacement.Replace)
	}
	for _, fn := range o.stringTransforms {
		s = fn(path, s)
	}
	return s, nil
}

func (o *objectWalker) VisitUnstructured(v *unstructured.Unstructured) error {
	if err := o.visitMap(v.Object, ""); err != nil {
		return err
	}
	return nil
}

func (o *objectWalker) RewriteURL(url string) (string, error) {
	v2, err := o.visitString(url, "{url}")
	if err != nil {
		return "", err
	}
	return v2, nil
}

func (o *objectWalker) RewriteHeader(headerKey string, headerValue string) (string, error) {
	v2, err := o.visitString(headerValue, "{header}:"+headerKey)
	if err != nil {
		return "", err
	}
	return v2, nil
}

func (o *objectWalker) RewriteHeaders(headers http.Header) error {
	for k, vv := range headers {
		for i, v := range vv {
			s, err := o.RewriteHeader(k, v)
			if err != nil {
				return fmt.Errorf("error normalizing header %q=%q: %w", k, v, err)
			}
			headers[k][i] = s
		}
	}
	return nil
}

// findLinksInEvent looks for link paths and feeds the values into replacement.ExtractIDsFromLinks
func findLinksInEvent(t *testing.T, replacement *Replacements, event *test.LogEntry) {
	linkPaths := sets.New(
		".response.pscConnections[].forwardingRule",
		".response.pscConnections[].network",
		".selfLink",
		".selfLinkWithId",
	)

	wellKnownPaths := map[string]string{
		".pscConnections[].pscConnectionId":          "${pscConnectionID}",
		".response.pscConnections[].pscConnectionId": "${pscConnectionID}",
	}

	s := event.Response.Body
	if s == "" {
		return
	}

	obj := make(map[string]any)
	if err := json.Unmarshal([]byte(s), &obj); err != nil {
		t.Fatalf("error from json.Unmarshal(%q): %v", s, err)
		return
	}

	visitor := objectWalker{}

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if linkPaths.Has(path) {
			replacement.ExtractIDsFromLinks(s)
		}
		if v := wellKnownPaths[path]; v != "" {
			replacement.PathIDs[s] = v
		}
		return s
	})

	if err := visitor.visitMap(obj, ""); err != nil {
		t.Fatalf("visiting response object: %v", err)
	}
}

var connectionUUIDRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// findLinksInKRMObject looks for link paths and feeds the values into replacement.ExtractIDsFromLinks
func findLinksInKRMObject(t *testing.T, replacement *Replacements, u *unstructured.Unstructured) {
	linkPaths := sets.New(
		".status.observedState.pscConnections[].forwardingRule",
		".status.observedState.pscConnections[].network",
	)

	visitor := objectWalker{}

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if linkPaths.Has(path) {
			replacement.ExtractIDsFromLinks(s)
		}
		return s
	})

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if s == "" {
			return s
		}

		switch path {
		case ".spec.organizationRef.external":
			id := strings.TrimPrefix(s, "organizations/")
			replacement.PathIDs[id] = "${organizationID}"
		case ".status.writerIdentity":
			if strings.HasPrefix(s, "serviceAccount:service-org-") && strings.HasSuffix(s, "@gcp-sa-logging.iam.gserviceaccount.com") {
				id := strings.TrimSuffix(strings.TrimPrefix(s, "serviceAccount:service-org-"), "@gcp-sa-logging.iam.gserviceaccount.com")
				replacement.PathIDs[id] = "${organizationID}"
			}
			if strings.HasPrefix(s, "serviceAccount:service-folder-") && strings.HasSuffix(s, "@gcp-sa-logging.iam.gserviceaccount.com") {
				id := strings.TrimSuffix(strings.TrimPrefix(s, "serviceAccount:service-folder-"), "@gcp-sa-logging.iam.gserviceaccount.com")
				replacement.PathIDs[id] = "${folderID}"
			}
		case ".spec.resourceID":
			if u.GetKind() == "RecaptchaEnterpriseKey" {
				replacement.PathIDs[s] = "${keyID}"
			}
		case ".status.externalRef":
			if u.GetKind() == "DLPConnection" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					connectionID := parts[len(parts)-1]
					replacement.PathIDs[connectionID] = "${connectionID}"
				}
			}
			if u.GetKind() == "BigQueryConnectionConnection" {
				parts := strings.Split(s, "/")
				if len(parts) >= 6 && parts[len(parts)-2] == "connections" {
					connectionID := parts[len(parts)-1]
					if connectionUUIDRegex.MatchString(connectionID) {
						replacement.PathIDs[connectionID] = "${connectionID}"
					}
				}
			}
			if u.GetKind() == "ReCAPTCHAEnterprisePolicy" {
				parts := strings.Split(s, "/")
				if len(parts) == 5 && parts[2] == "keys" {
					keyID := parts[3]
					replacement.PathIDs[keyID] = "${keyID}"
				}
			}
			if u.GetKind() == "CCInsightsView" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					viewID := parts[len(parts)-1]
					replacement.PathIDs[viewID] = "${viewId}"
				}
			}
			if u.GetKind() == "CCInsightsAnalysisRule" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					analysisRuleID := parts[len(parts)-1]
					replacement.PathIDs[analysisRuleID] = "${analysisRuleId}"
				}
			}
			if u.GetKind() == "CCInsightsPhraseMatcher" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					phraseMatcherID := parts[len(parts)-1]
					replacement.PathIDs[phraseMatcherID] = "${phraseMatcherID}"
				}
			}
			if u.GetKind() == "AssuredWorkloadsWorkload" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					workloadID := parts[len(parts)-1]
					replacement.PathIDs[workloadID] = "${workloadID}"
				}
			}
			if u.GetKind() == "MapManagementStyleConfig" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					styleConfigID := parts[len(parts)-1]
					replacement.PathIDs[styleConfigID] = "${styleConfigId}"
				}
			}
			if u.GetKind() == "DataformTeamFolder" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					teamFolderID := parts[len(parts)-1]
					replacement.PathIDs[teamFolderID] = "2ba614be-5147-410a-ad89-bab4ff528497"
				}
			}
			if u.GetKind() == "CloudBuildBuild" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					buildID := parts[len(parts)-1]
					replacement.PathIDs[buildID] = "${buildID}"
				}
			}
			if u.GetKind() == "AIPlatformSchedule" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					scheduleID := parts[len(parts)-1]
					replacement.PathIDs[scheduleID] = "${scheduleID}"
				}
			}
			if u.GetKind() == "VertexAITrainingPipeline" {
				parts := strings.Split(s, "/")
				if len(parts) > 0 {
					trainingPipelineID := parts[len(parts)-1]
					replacement.PathIDs[trainingPipelineID] = "${trainingPipelineID}"
				}
			}
		}
		return s
	})

	if err := visitor.visitMap(u.Object, ""); err != nil {
		t.Fatalf("visiting KRM object: %v", err)
	}
}

func NormalizeHTTPLog(t *testing.T, events test.LogEntries, services mockgcpregistry.Normalizer, project testgcp.GCPProject, uniqueID string, folderID string, organizationID string) {
	// Clear response body for UpdateModel in GRPC to align with real empty response
	for _, event := range events {
		if event.Request.Method == "GRPC" && strings.HasSuffix(event.Request.URL, "/google.cloud.aiplatform.v1.ModelService/UpdateModel") {
			event.Response.Body = ""
		}
		if event.Request.Method == "GRPC" && strings.Contains(event.Request.URL, "OnlineEvaluatorService") {
			switch {
			case strings.HasSuffix(event.Request.URL, "/CreateOnlineEvaluator"),
				strings.HasSuffix(event.Request.URL, "/UpdateOnlineEvaluator"),
				strings.HasSuffix(event.Request.URL, "/DeleteOnlineEvaluator"):
				event.Response.Body = ""
			}
		}
	}

	normalizer := NewNormalizer(uniqueID, project)

	normalizer.Preprocess(events)

	if organizationID != "" {
		normalizer.Replacements.PathIDs[organizationID] = "${organizationID}"
	}
	if folderID != "" {
		normalizer.Replacements.PathIDs[folderID] = "${folderID}"
	}
	if uniqueID != "" {
		normalizer.Replacements.PathIDs[uniqueID] = "${uniqueId}"
	}
	if billingAccountID := testgcp.TestBillingAccountID.Get(); billingAccountID != "" {
		normalizer.Replacements.PathIDs[billingAccountID] = "${billingAccountID}"
	}

	// Find any URLs
	for _, event := range events {
		findLinksInEvent(t, normalizer.Replacements, event)
	}

	// Find recaptchaenterprise key IDs in URL or Body and add to PathIDs
	keyIDRegex := regexp.MustCompile(`/keys/([a-zA-Z0-9_-]+)`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "recaptchaenterprise") {
			continue
		}
		if matches := keyIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${keyID}"
		}
		if event.Response.Body != "" {
			if matches := keyIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${keyID}"
					}
				}
			}
		}
	}

	// Find contactcenterinsights view IDs in URL or Body and add to PathIDs
	viewIDRegex := regexp.MustCompile(`/views/(\d+)`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "contactcenterinsights") {
			continue
		}
		if matches := viewIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${viewId}"
		}
		if event.Response.Body != "" {
			if matches := viewIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${viewId}"
					}
				}
			}
		}
	}

	if strings.Contains(t.Name(), "/ccinsightsqaquestion") {
		// Find contactcenterinsights scorecard revision IDs in URL or Body and add to PathIDs
		scorecardRevisionIDRegex := regexp.MustCompile(`/revisions/(\d+)`)
		for _, event := range events {
			if !strings.Contains(event.Request.URL, "contactcenterinsights") {
				continue
			}
			if matches := scorecardRevisionIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
				normalizer.Replacements.PathIDs[matches[1]] = "${scorecardRevisionId}"
			}
			if event.Response.Body != "" {
				if matches := scorecardRevisionIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
					for _, match := range matches {
						if len(match) > 1 {
							normalizer.Replacements.PathIDs[match[1]] = "${scorecardRevisionId}"
						}
					}
				}
			}
		}

		// Find contactcenterinsights qaQuestion IDs in URL or Body and add to PathIDs
		qaQuestionIDRegex := regexp.MustCompile(`/qaQuestions/(\d+)`)
		for _, event := range events {
			if !strings.Contains(event.Request.URL, "contactcenterinsights") {
				continue
			}
			if matches := qaQuestionIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
				normalizer.Replacements.PathIDs[matches[1]] = "${qaQuestionId}"
			}
			if event.Response.Body != "" {
				if matches := qaQuestionIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
					for _, match := range matches {
						if len(match) > 1 {
							normalizer.Replacements.PathIDs[match[1]] = "${qaQuestionId}"
						}
					}
				}
			}
		}
	}

	if strings.Contains(t.Name(), "/ccinsightsissuemodel") {
		// Find contactcenterinsights issueModel IDs in URL or Body and add to PathIDs
		issueModelIDRegex := regexp.MustCompile(`/issueModels/(\d+)`)
		for _, event := range events {
			if !strings.Contains(event.Request.URL, "contactcenterinsights") {
				continue
			}
			if matches := issueModelIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
				normalizer.Replacements.PathIDs[matches[1]] = "${issueModelId}"
			}
			if event.Response.Body != "" {
				if matches := issueModelIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
					for _, match := range matches {
						if len(match) > 1 {
							normalizer.Replacements.PathIDs[match[1]] = "${issueModelId}"
						}
					}
				}
			}
		}
	}

	// Find AssuredWorkloads workload IDs in URL or Body and add to PathIDs
	workloadIDRegex := regexp.MustCompile(`/workloads/([a-zA-Z0-9_-]+)`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "assuredworkloads") {
			continue
		}
		if matches := workloadIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${workloadID}"
		}
		if event.Response.Body != "" {
			if matches := workloadIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${workloadID}"
					}
				}
			}
			workloadResourceIDRegex := regexp.MustCompile(`"resourceId":\s*"?(\d+)"?`)
			if matches := workloadResourceIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${folderID}"
					}
				}
			}
		}
	}

	// Find MapManagement styleConfig IDs in URL or Body and add to PathIDs
	styleConfigIDRegex := regexp.MustCompile(`/styleConfigs/([a-zA-Z0-9_-]+)`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "mapmanagement") {
			continue
		}
		if matches := styleConfigIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${styleConfigId}"
		}
		if event.Response.Body != "" {
			if matches := styleConfigIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${styleConfigId}"
					}
				}
			}
		}
	}

	// Find CloudBuild build IDs in URL or Body and add to PathIDs
	buildIDRegex := regexp.MustCompile(`/builds/([a-zA-Z0-9_-]+)`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "cloudbuild") {
			continue
		}
		if matches := buildIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${buildID}"
		}
		if event.Response.Body != "" {
			if matches := buildIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${buildID}"
					}
				}
			}
		}
	}

	// Find VertexAITrainingPipeline trainingPipeline IDs in URL or Body and add to PathIDs
	trainingPipelineIDRegex := regexp.MustCompile(`/trainingPipelines/([a-zA-Z0-9_-]+)`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "aiplatform") {
			continue
		}
		if matches := trainingPipelineIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${trainingPipelineID}"
		}
		if event.Response.Body != "" {
			if matches := trainingPipelineIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${trainingPipelineID}"
					}
				}
			}
		}
	}

	// Find Cloud Run revision IDs in URL or Body and add to PathIDs
	revisionIDRegexHttp := regexp.MustCompile(`\brunworkerpool-([a-zA-Z0-9_\-${}]+)-(\d+)-([a-z0-9]+)\b`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "run.googleapis.com") {
			continue
		}
		for _, matches := range revisionIDRegexHttp.FindAllStringSubmatch(event.Request.URL, -1) {
			normalizer.Replacements.PathIDs[matches[0]] = "runworkerpool-${uniqueId}-" + matches[2] + "-abc"
		}
		if event.Response.Body != "" {
			for _, matches := range revisionIDRegexHttp.FindAllStringSubmatch(event.Response.Body, -1) {
				normalizer.Replacements.PathIDs[matches[0]] = "runworkerpool-${uniqueId}-" + matches[2] + "-abc"
			}
		}
	}

	// Find BigQueryConnection connection IDs in URL or Body and add to PathIDs
	connectionIDRegex := regexp.MustCompile(`/connections/([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})`)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "bigqueryconnection.googleapis.com") {
			continue
		}
		if matches := connectionIDRegex.FindStringSubmatch(event.Request.URL); len(matches) > 1 {
			normalizer.Replacements.PathIDs[matches[1]] = "${connectionID}"
		}
		if event.Response.Body != "" {
			if matches := connectionIDRegex.FindAllStringSubmatch(event.Response.Body, -1); len(matches) > 0 {
				for _, match := range matches {
					if len(match) > 1 {
						normalizer.Replacements.PathIDs[match[1]] = "${connectionID}"
					}
				}
			}
		}
	}

	// Find and normalize internal/Googler principals in Cloud Resource Manager IAM policy events on projects
	googleUsersMap := make(map[string]bool)
	googleGroupsMap := make(map[string]bool)
	for _, event := range events {
		if !strings.Contains(event.Request.URL, "cloudresourcemanager.googleapis.com/v1/projects/") {
			continue
		}
		checkMember := func(path string, value string) {
			if strings.HasPrefix(value, "group:") && strings.HasSuffix(value, "@google.com") {
				googleGroupsMap[value] = true
			}
			if strings.HasPrefix(value, "user:") && strings.HasSuffix(value, "@google.com") {
				googleUsersMap[value] = true
			}
		}
		event.VisitRequestStringValues(checkMember)
		event.VisitResponseStringValues(checkMember)
	}
	var googleUsers []string
	for u := range googleUsersMap {
		googleUsers = append(googleUsers, u)
	}
	sort.Strings(googleUsers)
	for i, u := range googleUsers {
		placeholder := fmt.Sprintf("user:user-%d@example.com", i+1)
		normalizer.Replacements.PathIDs[u] = placeholder
		email := strings.TrimPrefix(u, "user:")
		normalizer.Replacements.PathIDs[email] = fmt.Sprintf("user-%d@example.com", i+1)
	}
	var googleGroups []string
	for g := range googleGroupsMap {
		googleGroups = append(googleGroups, g)
	}
	sort.Strings(googleGroups)
	for i, g := range googleGroups {
		placeholder := fmt.Sprintf("group:group-%d@example.com", i+1)
		normalizer.Replacements.PathIDs[g] = placeholder
		email := strings.TrimPrefix(g, "group:")
		normalizer.Replacements.PathIDs[email] = fmt.Sprintf("group-%d@example.com", i+1)
	}

	// Remove idempotency tokens
	events.ReplaceRequestQueryParameter("requestId", "123456")

	// Remove headers that just aren't very relevant to testing
	// Remove headers in request.
	events.RemoveHTTPRequestHeader("X-Goog-Api-Client")
	events.RemoveHTTPRequestHeader("X-Goog-Api-Version")
	if os.Getenv("E2E_GCP_TARGET") == "mock" {
		for _, event := range events {
			for i, ua := range event.Request.Header["User-Agent"] {
				if !strings.HasSuffix(ua, "(mockgcp)") {
					event.Request.Header["User-Agent"][i] = ua + " (mockgcp)"
				}
			}
		}
	}
	// Remove header in response.
	events.RemoveHTTPResponseHeader("Date")
	events.RemoveHTTPResponseHeader("Alt-Svc")
	events.RemoveHTTPResponseHeader("Server-Timing")
	events.RemoveHTTPResponseHeader("X-Debug-Tracking-Id")
	events.RemoveHTTPResponseHeader("X-Guploader-Uploadid")
	events.RemoveHTTPResponseHeader("Etag")
	events.RemoveHTTPResponseHeader("Content-Length") // an artifact of encoding
	events.RemoveHTTPResponseHeader("Cache-Control")  // not really relevant to us
	events.RemoveHTTPResponseHeader("Expires")        // not behavioural
	events.RemoveHTTPResponseHeader("X-Goog-Gcs-Base-Ts")

	normalizeHTTPResponses(t, services, events)

	// Normalize using the KRM normalization function
	events.PrettifyJSON(func(requestURL string, obj map[string]any) {
		u := &unstructured.Unstructured{}
		u.Object = obj
		normalizeKRMObject(t, u, project, folderID, uniqueID)
	})

	// Apply replacements
	normalizer.Replacements.ApplyReplacementsToHTTPEvents(events)
}

func normalizeHTTPResponses(t *testing.T, normalizer mockgcpregistry.Normalizer, events test.LogEntries) {
	visitor := newObjectWalker(t)

	// If we get detailed info, don't record it - it's not part of the API contract
	visitor.removePaths.Insert(".error.errors[].debugInfo")
	if strings.Contains(t.Name(), "/ccinsightsqaquestion") {
		visitor.removePaths.Insert(".questionType")
	}
	if strings.Contains(t.Name(), "/dnsauthorization") {
		visitor.removePaths.Insert(".metadata.requestedCancellation")
		visitor.removePaths.Insert(".metadata.endTime")
		visitor.removePaths.Insert(".response.metadata.requestedCancellation")
		visitor.removePaths.Insert(".response.metadata.endTime")
	}
	if strings.Contains(t.Name(), "/apphubservice") {
		visitor.removePaths.Insert(".serviceProperties.registrationType")
		visitor.removePaths.Insert(".response.serviceProperties.registrationType")
	}
	if strings.Contains(t.Name(), "/computeinterconnect") {
		visitor.removePaths.Insert(".effectiveLocation")
		visitor.removePaths.Insert(".selfLinkWithId")
	}

	if !strings.Contains(t.Name(), "/containercluster") && !strings.Contains(t.Name(), "/containernodepool") {
		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			for _, key := range []string{"currentActions", "current_actions"} {
				if currentActions, ok := m[key]; ok {
					if currentActionsMap, ok := currentActions.(map[string]any); ok {
						for k := range currentActionsMap {
							currentActionsMap[k] = 1
						}
					}
				}
			}
		})
	}

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		re := regexp.MustCompile(`debian-11-bullseye-v\d{8}`)
		s = re.ReplaceAllString(s, "debian-11-bullseye-v20231010")
		re2 := regexp.MustCompile(`built on \d{8}`)
		s = re2.ReplaceAllString(s, "built on 20231010")
		reRollout := regexp.MustCompile(`rollouts/rollout-\d{8}-\d{6}`)
		s = reRollout.ReplaceAllString(s, "rollouts/rollout-placeholder")
		return s
	})

	visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
		if m["kind"] == "compute#image" {
			selfLink, _ := m["selfLink"].(string)
			// Only normalize public standard images (e.g., from debian-cloud), not custom user-defined images.
			if strings.Contains(selfLink, "/projects/debian-cloud/") {
				for k := range m {
					switch k {
					case "kind", "name", "family", "status", "selfLink":
						// keep
					default:
						delete(m, k)
					}
				}
				m["status"] = "READY"
			}
		}
	})

	if !testHasField(t, "routingConfig") {
		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			if m["kind"] == "compute#network" {
				delete(m, "routingConfig")
			}
		})
	}

	visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
		if df, ok := m["dashboardFilters"].([]any); ok {
			for _, item := range df {
				if filterMap, ok := item.(map[string]any); ok {
					delete(filterMap, "valueType")
				}
			}
		}
	})

	// Common variables
	visitor.replacePaths[".uid"] = "111111111111111111111"
	visitor.replacePaths[".etag"] = "abcdef0123A="
	visitor.replacePaths[".dashboard.etag"] = "abcdef0123A="
	visitor.replacePaths[".response.etag"] = "abcdef0123A="
	visitor.replacePaths[".serviceAccount.etag"] = "abcdef0123A="
	visitor.replacePaths[".response.uniqueId"] = "12345678"
	visitor.replacePaths[".response.uid"] = "111111111111111111111"
	visitor.replacePaths[".response.startTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.endTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".labelFingerprint"] = "abcdef0123A="
	visitor.replacePaths[".items[].labelFingerprint"] = "abcdef0123A="
	visitor.replacePaths[".gatewayAddress"] = "10.0.0.1"
	visitor.replacePaths[".items[].gatewayAddress"] = "10.0.0.1"
	visitor.replacePaths[".networkCookie"] = 12345678
	visitor.replacePaths[".response.networkCookie"] = 12345678

	// Misc Operations
	visitor.replacePaths[".insertTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".endTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".user"] = "user@example.com"

	// Compute operations
	visitor.replacePaths[".fingerprint"] = "abcdef0123A="
	visitor.replacePaths[".startTime"] = mockgcpregistry.PlaceholderTimestamp

	// Specific to Apigee
	visitor.replacePaths[".response.createdAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	visitor.replacePaths[".response.lastModifiedAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	visitor.replacePaths[".response.expiresAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	{
		visitor.sortSlices.Insert(".response.properties.property")
		visitor.sortSlices.Insert(".properties.property")
		visitor.replacePaths[".expiresAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
		visitor.replacePaths[".createdAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
		visitor.replacePaths[".lastModifiedAt"] = strconv.FormatInt(time.Date(2024, 4, 1, 12, 34, 56, 123456, time.UTC).Unix(), 10)
	}

	// Specific to Design Center
	{
		visitor.sortSlices.Insert(".projectParameters[].roles")
		visitor.sortSlices.Insert(".response.projectParameters[].roles")
		visitor.sortSlices.Insert(".rolesApisConfig[].roles")
		visitor.sortSlices.Insert(".response.rolesApisConfig[].roles")
	}

	for _, event := range events {
		// Compute URLs: Replace any compute beta URLs with v1 URLs
		// Terraform uses the /beta/ endpoints, but mocks and direct controller should use /v1/
		// This special handling to avoid diffs in http logs.
		// This can be removed once all Compute resources are migrated to direct controller.
		event.Request.URL = rewriteComputeURL(event.Request.URL)

		// Normalize etags in URLS
		event.Request.URL = normalizeEtagsInURL(event.Request.URL)

		// Normalize updateMask in assuredworkloads URLs
		if strings.Contains(event.Request.URL, "assuredworkloads.googleapis.com") {
			event.Request.URL = normalizeUpdateMaskInURL(event.Request.URL)
		}
	}

	normalizeComputeSelfLink := func(u string) string {
		u = rewriteComputeURL(u)
		for _, prefix := range []string{
			"https://compute.googleapis.com/compute/v1/",
			"https://compute.googleapis.com/compute/beta/",
			"https://www.googleapis.com/compute/v1/",
			"https://www.googleapis.com/compute/beta/",
		} {
			if strings.HasPrefix(u, prefix) {
				return strings.TrimPrefix(u, prefix)
			}
		}
		return u
	}

	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		if s == "${healthCheckID}" {
			return "${httpHealthCheckID}"
		}
		switch path {
		case ".network", ".region", ".selfLink", ".selfLinkWithId", ".sourceImage", ".subnetwork", ".subnetworks[]", ".target", ".targetLink", ".zone":
			return rewriteComputeURL(s)
		}
		if strings.HasSuffix(path, ".type") || path == ".sourceDisk" || strings.HasSuffix(path, ".sourceDisk") {
			return normalizeComputeSelfLink(s)
		}
		return s
	})

	// Specific to LROs
	{
		// For reasons unclear, operations emit done: false and cancelRequested: false.
		// This seems to violate the normal behaviour of proto bool fields with implicit presence.
		// Easiest just to normalize away the GCP responses that are hard to produce!
		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			if path == "." {
				if m["done"] == false {
					delete(m, "done")
				}
			}

			if path == ".metadata" {
				if m["cancelRequested"] == false {
					delete(m, "cancelRequested")
				}
			}
		})
	}

	// Specific to DataFlow
	{
		visitor.ReplacePath(".job.startTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".job.createTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".currentStateTime", mockgcpregistry.PlaceholderTimestamp)
		// The pipelineUrl includes a long random ID that does not appear elsewhere
		visitor.ReplacePath(".environment.sdkPipelineOptions.options.pipelineUrl", "${pipelineUrl}")
		visitor.sortAndDeduplicateSlices.Insert(".environment.experiments")
		visitor.sortAndDeduplicateSlices.Insert(".environment.sdkPipelineOptions.options.experiments")

		visitor.objectTransforms = append(visitor.objectTransforms, func(path string, m map[string]any) {
			switch path {
			case ".environment.userAgent",
				".environment.version",
				".jobMetadata",
				".pipelineDescription",
				".environment.sdkPipelineOptions.serialized_fn":
				// These fields have a _lot_ of information, but it isn't surfaced in KCC
				clear(m)
				m["removed"] = "simplicity"
			}
		})

		visitor.sliceTransforms = append(visitor.sliceTransforms, func(path string, a []any) []any {
			switch path {
			case ".environment.workerPools[]",
				".stageStates[]",
				".steps[]",
				".environment.sdkPipelineOptions.display_data[]":
				// These fields have a _lot_ of information, but it isn't surfaced in KCC
				return []any{}
			}
			return a
		})
	}

	// Specific to Sql
	{
		visitor.ReplacePath(".serverCaCert.cert", "-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n")
		visitor.ReplacePath(".serverCaCert.commonName", "common-name")
		visitor.ReplacePath(".serverCaCert.createTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".serverCaCert.expirationTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".serverCaCert.sha1Fingerprint", "12345678")
		visitor.ReplacePath(".serviceAccountEmailAddress", "p${projectNumber}-abcdef@gcp-sa-cloud-sql.iam.gserviceaccount.com")
		visitor.ReplacePath(".settings.backupConfiguration.startTime", "12:00")
		visitor.ReplacePath(".settings.settingsVersion", "123")
	}

	// Specific to BigQuery
	{
		visitor.SortSlice(".access")
		visitor.ReplacePath(".access[].userByEmail", "user@google.com")
	}

	// BigQueryConnection
	{
		visitor.ReplacePath(".cloudResource.serviceAccountId", "bqcx-${projectNumber}-abcd@gcp-sa-bigquery-condel.iam.gserviceaccount.com")
		visitor.ReplacePath(".creationTime", "123456789")
		visitor.ReplacePath(".lastModifiedTime", "123456789")
		visitor.ReplacePath(".statistics.creationTime", "123456789")
		visitor.ReplacePath(".statistics.startTime", "123456789")
	}

	// Specific to SecretManager
	{
		visitor.ReplacePath(".sourceSecretCreateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.sourceSecretCreateTime", mockgcpregistry.PlaceholderTimestamp)
	}

	// Workflows
	{
		visitor.ReplacePath(".revisionCreateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.revisionCreateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".revisionId", "revision-id-placeholder")
		visitor.ReplacePath(".response.revisionId", "revision-id-placeholder")
	}

	// ContactCenterInsights
	{
		visitor.ReplacePath(".activationUpdateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.activationUpdateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".revisionCreateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.revisionCreateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".revisionId", "revision-id-placeholder")
		visitor.ReplacePath(".response.revisionId", "revision-id-placeholder")
	}

	// Dialogflow
	{
		visitor.ReplacePath(".completeTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.completeTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".initialGenerator.createTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".initialGenerator.updateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.initialGenerator.createTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.initialGenerator.updateTime", mockgcpregistry.PlaceholderTimestamp)
	}

	// DocumentAI
	{
		visitor.ReplacePath(".metadata.commonMetadata.createTime", "2025-01-01T12:34:56.123456Z")
		visitor.ReplacePath(".metadata.commonMetadata.updateTime", "2025-01-02T12:34:56.123456Z")
	}

	// AI Platform
	{
		visitor.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".nextRunTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".nextScheduleTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.nextScheduleTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".response.response.nextScheduleTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".expirationTime", "2024-09-01T12:34:56.123456Z")
		visitor.ReplacePath(".schedules[].createTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".schedules[].nextRunTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".schedules[].startTime", mockgcpregistry.PlaceholderTimestamp)
	}

	// KMS
	{
		visitor.ReplacePath(".expireTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".generateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".importJobs[].createTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".importJobs[].expireTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.ReplacePath(".importJobs[].generateTime", mockgcpregistry.PlaceholderTimestamp)
		visitor.removePaths.Insert(".publicKey.data")
		visitor.removePaths.Insert(".importJobs[].publicKey.data")
	}

	// Network Management
	{
		visitor.ReplacePath(".reachabilityDetails.verifyTime", "2025-01-01T12:34:56.123456Z")
		visitor.ReplacePath(".response.reachabilityDetails.verifyTime", "2025-01-01T12:34:56.123456Z")

		visitor.ReplacePath(".reachabilityDetails.traces[].endpointInfo.sourcePort", "12345")
		visitor.ReplacePath(".response.reachabilityDetails.traces[].endpointInfo.sourcePort", "12345")
	}

	// LicenseManager
	visitor.replacePaths[".currentBillingInfo.startTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".nextBillingInfo.startTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.currentBillingInfo.startTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.nextBillingInfo.startTime"] = mockgcpregistry.PlaceholderTimestamp

	// Connectors
	visitor.replacePaths[".connectionRevision"] = "1234567890"
	visitor.replacePaths[".response.connectionRevision"] = "1234567890"

	// AgentRegistry
	visitor.replacePaths[".scanResult.scanTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.scanResult.scanTime"] = mockgcpregistry.PlaceholderTimestamp

	// Dataplex
	visitor.replacePaths[".response.status.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".status.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.importResult.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".importResult.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.metastoreStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.serviceRevision.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.serviceRevision.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".serviceRevision.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".serviceRevision.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".metastoreStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.assetStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".assetStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.resourceStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".resourceStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.securityStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".securityStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.discoveryStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".discoveryStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.discoveryStatus.lastRunTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".discoveryStatus.lastRunTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".lakes[].updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".lakes[].createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".lakes[].metastoreStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".lakes[].assetStatus.updateTime"] = mockgcpregistry.PlaceholderTimestamp

	// Dataproc
	visitor.replacePaths[".metadata.doneTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.stateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.runtimeInfo.outputUri"] = "gs://dataproc-staging-us-central1-${projectNumber}-h/google-cloud-dataproc-metainfo/fffc/jobs/srvls-batch/driveroutput"
	visitor.replacePaths[".response.stateHistory[].stateStartTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".stateHistory[].stateStartTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".stateTime"] = mockgcpregistry.PlaceholderTimestamp

	// spanner
	visitor.replacePaths[".metadata.progress.startTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".metadata.progress.endTime"] = "2024-04-02T12:34:56.123456Z"
	visitor.replacePaths[".metadata.instanceConfig.etag"] = "abcdef0123A"
	visitor.replacePaths[".metadata.instancePartition.createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".metadata.instancePartition.updateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".versionTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".oldestVersionTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".maxExpireTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.versionTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.oldestVersionTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.maxExpireTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".backup.versionTime"] = mockgcpregistry.PlaceholderTimestamp

	// vertexai
	visitor.replacePaths[".versionCreateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".versionUpdateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.versionCreateTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.versionUpdateTime"] = mockgcpregistry.PlaceholderTimestamp

	// clouddms / datamigration
	visitor.replacePaths[".latestCommitTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".response.latestCommitTime"] = mockgcpregistry.PlaceholderTimestamp

	// memorystore
	visitor.replacePaths[".authTokens[].createTime"] = mockgcpregistry.PlaceholderTimestamp
	visitor.replacePaths[".authTokens[].token"] = "00000000-0000-0000-0000-000000000001"

	// metastore
	visitor.replacePaths[".serviceRevision.uid"] = "111111111111111111111"
	visitor.replacePaths[".response.serviceRevision.uid"] = "111111111111111111111"
	visitor.stringTransforms = append(visitor.stringTransforms, func(path string, s string) string {
		switch {
		case strings.HasSuffix(path, ".endpointUri"):
			return normalizeMetastoreEndpointURI(s)
		case strings.HasSuffix(path, ".artifactGcsUri"):
			return normalizeMetastoreBucketURI(s)
		case strings.HasSuffix(path, ".hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir"):
			return normalizeMetastoreBucketURI(s)
		}
		return s
	})

	// Run visitors
	events.PrettifyJSON(func(requestURL string, obj map[string]any) {
		if strings.Contains(requestURL, "metastore.googleapis.com") {
			if val, found := obj["done"]; found && val == false {
				delete(obj, "done")
			}
			if metadata, ok := obj["metadata"].(map[string]any); ok {
				if val, found := metadata["requestedCancellation"]; found && val == false {
					delete(metadata, "requestedCancellation")
				}
			}
		}
		if strings.Contains(requestURL, "/fleetPackages") {
			removeKeysFromMap(obj, []string{"info"})
		}
		if strings.Contains(requestURL, "memorystore.googleapis.com") && strings.Contains(requestURL, "/authTokens") {
			if _, found := obj["token"]; found {
				obj["token"] = "00000000-0000-0000-0000-000000000001"
			}
		}
		if strings.Contains(requestURL, "/backendServices") {
			removeKeysFromMap(obj, []string{"routingConfig", "enableCDN", "subnetworks"})
		}
		if strings.Contains(requestURL, "/networks/") && (strings.Contains(requestURL, "/networks/computenetwork-") || strings.Contains(t.Name(), "computerouterinterface")) {
			removeKeysFromMap(obj, []string{"subnetworks"})
		}
		if strings.Contains(requestURL, "securesourcemanager.googleapis.com") && strings.Contains(requestURL, "/repositories") {
			removeKeysFromMap(obj, []string{"scanConfig"})
		}
		if strings.Contains(requestURL, "ftp.googleapis.com") || strings.Contains(requestURL, "cloudfunctions.googleapis.com") {
			removeKeysFromMap(obj, []string{"satisfiesPzi", "satisfiesPzs"})
		}
		if strings.Contains(requestURL, "alloydb.googleapis.com") && strings.Contains(requestURL, "/clusters/") && !strings.Contains(requestURL, "dataplexConfig") {
			// In pre-2026 recordings, dataplexConfig was not yet supported by KCC and
			// was omitted from the PATCH request body during cluster updates.
			if obj["createTime"] == nil && obj["uid"] == nil {
				delete(obj, "dataplexConfig")
			}
		}
		if strings.Contains(requestURL, "bigquerymigration.googleapis.com") || strings.Contains(requestURL, "MigrationService") {
			if _, ok := obj["createTime"]; ok {
				obj["createTime"] = mockgcpregistry.PlaceholderTimestamp
			}
			if _, ok := obj["lastUpdateTime"]; ok {
				obj["lastUpdateTime"] = mockgcpregistry.PlaceholderTimestamp
			}
			if _, ok := obj["tasks"]; ok {
				if _, ok := obj["state"]; ok {
					obj["state"] = "RUNNING"
				}
			}
			if tasks, ok := obj["tasks"].(map[string]any); ok {
				for _, taskAny := range tasks {
					if taskMap, ok := taskAny.(map[string]any); ok {
						if _, hasCreateTime := taskMap["createTime"]; hasCreateTime {
							taskMap["createTime"] = mockgcpregistry.PlaceholderTimestamp
						}
						if _, hasLastUpdateTime := taskMap["lastUpdateTime"]; hasLastUpdateTime {
							taskMap["lastUpdateTime"] = mockgcpregistry.PlaceholderTimestamp
						}
						if id, ok := taskMap["id"].(string); ok && id != "" {
							taskMap["id"] = "00000000-0000-0000-0000-000000000001"
						}
					}
				}
			}
		}
		// Deprecated: try to move these into mockgcp normalizers
		if err := visitor.visitMap(obj, ""); err != nil {
			t.Fatalf("error normalizing response: %v", err)
		}
	})

	// Run per-service replaceres
	{
		replacements := newObjectWalker(t)

		for _, entry := range events {
			normalizer.ConfigureVisitor(entry.Request.URL, replacements)
		}

		for _, entry := range events {
			normalizer.Previsit(entry, replacements)
		}

		// Replace URLs
		for _, event := range events {
			s, err := replacements.RewriteURL(event.Request.URL)
			if err != nil {
				t.Fatalf("error normalizing url %q: %v", event.Request.URL, err)
			}
			event.Request.URL = s
		}

		// Replace headers
		for _, event := range events {
			if err := replacements.RewriteHeaders(event.Request.Header); err != nil {
				t.Fatalf("error normalizing request headers: %v", err)
			}
			if err := replacements.RewriteHeaders(event.Response.Header); err != nil {
				t.Fatalf("error normalizing response headers: %v", err)
			}
		}

		events.PrettifyJSON(func(requestURL string, obj map[string]any) {
			if err := replacements.visitMap(obj, ""); err != nil {
				t.Fatalf("error normalizing response: %v", err)
			}
		})
	}
}

// Compute URLs: Replace any compute beta URLs with v1 URLs
func rewriteComputeURL(u string) string {
	for _, basePath := range []string{"https://compute.googleapis.com/compute", "https://www.googleapis.com/compute"} {
		if strings.HasPrefix(u, basePath+"/beta/") {
			u = basePath + "/v1/" + strings.TrimPrefix(u, basePath+"/beta/")
		}
	}
	return u
}

func normalizeEtagsInURL(u string) string {
	re := regexp.MustCompile(`etag=[a-zA-Z0-9%]+`)
	return re.ReplaceAllString(u, "etag=abcdef0123A")
}

func normalizeUpdateMaskInURL(u string) string {
	// Real GCP has updateMask=workload.displayName%2Cworkload.labels
	// Mock GCP has updateMask=workload.displayName
	// We normalize it to the real GCP's updateMask value so they match.
	if strings.Contains(u, "updateMask=workload.displayName") && !strings.Contains(u, "workload.labels") {
		return strings.ReplaceAll(u, "updateMask=workload.displayName", "updateMask=workload.displayName%2Cworkload.labels")
	}
	return u
}

// isGetOperation returns true if this is an operation poll request
func isGetOperation(e *test.LogEntry) bool {
	if strings.Contains(e.Request.URL, "/operations/${operationID}") {
		return true
	}
	if e.Request.URL == "/google.longrunning.Operations/GetOperation" {
		return true
	}
	return false
}

func removeKeysFromMap(obj any, keys []string) {
	if m, ok := obj.(map[string]any); ok {
		for _, key := range keys {
			delete(m, key)
		}
		for _, val := range m {
			removeKeysFromMap(val, keys)
		}
	} else if arr, ok := obj.([]any); ok {
		for _, val := range arr {
			removeKeysFromMap(val, keys)
		}
	}
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// Fallback to checking go.mod
	dir, err = os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func testHasField(t *testing.T, fieldName string) bool {
	name := t.Name()
	var absPath string

	repoRoot := findRepoRoot()
	if repoRoot == "" {
		return false
	}

	if strings.Contains(name, "/fixtures/") {
		var relPath string
		if idx := strings.Index(name, "/fixtures/"); idx != -1 {
			relPath = name[idx+len("/fixtures/"):]
		}
		if relPath == "" {
			return false
		}
		fullPath := filepath.Join(repoRoot, relPath)
		if fi, err := os.Stat(fullPath); err == nil && fi.IsDir() {
			absPath = fullPath
		} else {
			targetDirName := relPath
			if idx := strings.Index(relPath, "/"); idx != -1 {
				targetDirName = relPath[:idx]
			}
			if targetDirName == "pkg" {
				targetDirName = filepath.Base(relPath)
			}
			// Walk pkg/test/resourcefixture/testdata under repoRoot to find a directory named targetDirName
			var foundPath string
			_ = filepath.WalkDir(filepath.Join(repoRoot, "pkg/test/resourcefixture/testdata"), func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() && d.Name() == targetDirName {
					// Check if this directory actually contains .log files to avoid matching parent directories
					files, err := os.ReadDir(path)
					if err == nil {
						hasLog := false
						for _, f := range files {
							if !f.IsDir() && strings.HasSuffix(f.Name(), ".log") {
								hasLog = true
								break
							}
						}
						if hasLog {
							foundPath = path
							return filepath.SkipAll
						}
					}
				}
				return nil
			})
			if foundPath == "" {
				return false
			}
			absPath = foundPath
		}
	} else if strings.Contains(name, "/scenarios/") {
		var relPath string
		if idx := strings.Index(name, "/scenarios/"); idx != -1 {
			relPath = name[idx+1:]
		}
		if relPath == "" {
			return false
		}
		absPath = filepath.Join(repoRoot, "tests/e2e/testdata", relPath)
	} else if strings.Contains(name, "TestScripts/") {
		var relPath string
		if idx := strings.Index(name, "TestScripts/"); idx != -1 {
			relPath = name[idx+len("TestScripts/"):]
		}
		if relPath == "" {
			return false
		}
		absPath = filepath.Join(repoRoot, "mockgcp", relPath)
	} else {
		return false
	}

	// Read any .log files in the directory to check if fieldName is present
	files, err := os.ReadDir(absPath)
	if err != nil {
		return false
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".log") {
			continue
		}
		p := filepath.Join(absPath, f.Name())
		if b, err := os.ReadFile(p); err == nil {
			if bytes.Contains(b, []byte(fieldName)) {
				return true
			}
		}
	}
	return false
}

var (
	metastoreBucketUUIDRegex             = regexp.MustCompile(`^(gs://gcs-bucket-[a-zA-Z0-9_\-${}]+)-[0-9a-f]{8}(-[0-9a-f]+)+(.*)$`)
	metastoreThriftEndpointRegex         = regexp.MustCompile(`^thrift://.+:9083$`)
	metastoreFederationEndpointRegex     = regexp.MustCompile(`^https://standalone-federation-([a-zA-Z0-9_\-${}]+)-[a-z0-9]+-[a-z0-9]+-([a-z0-9]+)\.a\.run\.app:443$`)
	metastoreMockFederationEndpointRegex = regexp.MustCompile(`^federation-endpoint-([a-zA-Z0-9_\-${}]+)$`)
)

func normalizeMetastoreBucketURI(s string) string {
	if matches := metastoreBucketUUIDRegex.FindStringSubmatch(s); len(matches) > 0 {
		return matches[1] + matches[3]
	}
	return s
}

func normalizeMetastoreEndpointURI(s string) string {
	if metastoreThriftEndpointRegex.MatchString(s) {
		return "thrift://10.0.0.1:9083"
	}
	if matches := metastoreFederationEndpointRegex.FindStringSubmatch(s); len(matches) > 2 {
		return fmt.Sprintf("https://standalone-federation-%s-00000-0000000000-%s.a.run.app:443", matches[1], matches[2])
	}
	if matches := metastoreMockFederationEndpointRegex.FindStringSubmatch(s); len(matches) > 1 {
		return fmt.Sprintf("https://standalone-federation-%s-00000-0000000000-uc.a.run.app:443", matches[1])
	}
	return s
}
