// Copyright 2025 Google LLC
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

package mocksql

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"k8s.io/klog/v2"
)

var pscServiceAttachmentLinkRegex = regexp.MustCompile(`^projects/[^/]+/regions/([^/]+)/serviceAttachments/[^/]+$`)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var reGreenHex = regexp.MustCompile(`-green-[0-9a-f]{8}\b`)

const DummySha1Fingerprint = "0000000000000000000000000000000000000000"

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "sqladmin.googleapis.com") {
		return
	}

	// SQLUser
	replacements.ReplacePath(".items[].passwordPolicy.status.passwordExpirationTime", "2025-06-19T01:02:03Z")

	// replicaNames is not consistently returned by real GCP in the v1beta4 API under various circumstances, so we remove it.
	replacements.RemovePath(".replicaNames")
	replacements.RemovePath(".response.replicaNames")

	// SQLSSLCert
	replacements.ReplacePath(".clientCert.certPrivateKey", DummyPrivateKey)
	replacements.ReplacePath(".clientCert.certInfo.cert", DummyClientCert)
	replacements.ReplacePath(".cert", DummyClientCert)
	replacements.ReplacePath(".clientCert.certInfo.sha1Fingerprint", DummySha1Fingerprint)
	replacements.ReplacePath(".sha1Fingerprint", DummySha1Fingerprint)
	replacements.ReplacePath(".clientCert.certInfo.certSerialNumber", "0")
	replacements.ReplacePath(".certSerialNumber", "0")
	replacements.ReplacePath(".operation.insertTime", "2026-10-14T00:45:02.805Z")
	replacements.ReplacePath(".operation.user", "overseer-kcc-tester@${projectId}.iam.gserviceaccount.com")
	replacements.ReplacePath(".clientCert.certInfo.createTime", "2026-10-14T00:44:02.750Z")
	replacements.ReplacePath(".clientCert.certInfo.expirationTime", "2036-10-11T00:45:02.750Z")

	// SQLInstance
	replacements.ReplacePath(".serverCaCert.certSerialNumber", "0")
	replacements.ReplacePath(".serverCaCerts[].certSerialNumber", "0")
	replacements.ReplacePath(".items[].certSerialNumber", "0")
	// secondaryGceZone is dynamically assigned by GCP for REGIONAL instances and cannot be specified in KRM spec.
	replacements.RemovePath(".secondaryGceZone")
	replacements.RemovePath(".response.secondaryGceZone")
	replacements.RemovePath(".items[].secondaryGceZone")

	// SQLAdminBackup timestamps
	replacements.ReplacePath(".startTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".enqueuedTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".windowStartTime", mockgcpregistry.PlaceholderTimestamp)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !isSQLAPI(event) {
		return
	}

	// SQLSSLCert normalization for dynamic client cert, fingerprint, and serial number
	normalizeSslCertSha1 := func(val string) {
		if strings.Contains(val, "/sslCerts/") {
			tokens := strings.Split(val, "/sslCerts/")
			for i := 1; i < len(tokens); i++ {
				sha1 := tokens[i]
				if idx := strings.Index(sha1, "?"); idx != -1 {
					sha1 = sha1[:idx]
				}
				if len(sha1) >= 40 {
					candidate := sha1[:40]
					if isHex(candidate) {
						replacements.ReplaceStringValue(candidate, DummySha1Fingerprint)
					}
				}
			}
		}
	}

	normalizeSslCertSha1(event.URL())

	// SQLAdminBackup normalization for dynamic backup IDs and timestamps
	previsitBackup := func(val string) {
		if strings.Contains(val, "/backupRuns/") {
			tokens := strings.Split(val, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "backupRuns" {
					id := tokens[i+1]
					if idx := strings.Index(id, "?"); idx != -1 {
						id = id[:idx]
					}
					if isNumeric(id) {
						replacements.ReplaceStringValue(id, "${backupID}")
					}
				}
			}
		}
	}

	previsitBackup(event.URL())

	event.VisitResponseStringValues(func(path string, value string) {
		previsitBackup(value)
		normalizeSslCertSha1(value)
		if strings.HasSuffix(path, "backupId") && isNumeric(value) {
			replacements.ReplaceStringValue(value, "${backupID}")
		}
		if strings.HasSuffix(path, "enqueuedTime") || strings.HasSuffix(path, "windowStartTime") {
			replacements.ReplaceStringValue(value, mockgcpregistry.PlaceholderTimestamp)
		}
		if strings.HasSuffix(path, "switchoverTargetInstance") ||
			strings.HasSuffix(path, ".target.instance") ||
			strings.HasSuffix(path, ".target.connection") ||
			strings.HasSuffix(path, ".targetId.name") {
			if reGreenHex.MatchString(value) {
				normalized := reGreenHex.ReplaceAllString(value, "-green-00000000")
				if value != normalized {
					replacements.ReplaceStringValue(value, normalized)
				}
			}
		}
		if strings.HasSuffix(path, ".target.ipMappings[].ipAddress") {
			if value != "10.10.10.20" {
				replacements.ReplaceStringValue(value, "10.10.10.20")
			}
		}
		if path == ".clientCert.certInfo.sha1Fingerprint" || path == ".sha1Fingerprint" {
			replacements.ReplaceStringValue(value, DummySha1Fingerprint)
		}
		if path == ".clientCert.certInfo.cert" || path == ".cert" {
			replacements.ReplaceStringValue(value, DummyClientCert)
		}
		if path == ".clientCert.certPrivateKey" {
			replacements.ReplaceStringValue(value, DummyPrivateKey)
		}
	})

	event.VisitRequestStringValues(func(path string, value string) {
		previsitBackup(value)
		normalizeSslCertSha1(value)
	})

	var sqlInstance struct {
		DNSName                  string `json:"dnsName"`
		PSCServiceAttachmentLink string `json:"pscServiceAttachmentLink"`
		IPAddresses              []struct {
			IPAddress string `json:"ipAddress"`
			Type      string `json:"type"`
		} `json:"ipAddresses"`
	}
	if ok := event.ParseResponseInto(&sqlInstance); ok {
		if sqlInstance.DNSName != "" {
			replacements.ReplaceStringValue(sqlInstance.DNSName, "${dnsName}")
		}
		if m := pscServiceAttachmentLinkRegex.FindStringSubmatch(sqlInstance.PSCServiceAttachmentLink); len(m) == 2 {
			replacements.ReplaceStringValue(
				sqlInstance.PSCServiceAttachmentLink,
				fmt.Sprintf("projects/tenanta-tp/regions/%s/serviceAttachments/a-abcdef-psc-service-attachment-0123456789abcdef", m[1]),
			)
		}
		for _, ipAddress := range sqlInstance.IPAddresses {
			switch ipAddress.Type {
			case "PRIVATE":
				replacements.ReplaceStringValue(ipAddress.IPAddress, "10.1.2.3")
			case "PRIMARY":
				replacements.ReplaceStringValue(ipAddress.IPAddress, "10.10.10.10")
			case "OUTGOING":
				replacements.ReplaceStringValue(ipAddress.IPAddress, "10.10.10.11")
			}
			if ipAddress.Type == "PRIMARY" {
				replacements.ReplaceStringValue(ipAddress.IPAddress, "10.10.10.10")
			}
		}
	}
}

// isSQLAPI returns true if this is a sql URL
func isSQLAPI(event mockgcpregistry.Event) bool {
	u, err := url.Parse(event.URL())
	if err != nil {
		klog.Fatalf("cannot parse URL %q", event.URL())
	}
	switch u.Host {
	case "sqladmin.googleapis.com":
		return true
	}
	return false
}

func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}
