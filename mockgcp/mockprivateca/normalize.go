// Copyright 2022 Google LLC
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

package mockprivateca

import (
	"encoding/base64"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

const (
	// SHA-1 hashes (keyId) should be 40 hex characters
	DummyKeyID = "0123456789abcdef0123456789abcdef01234567"
	// SHA-256 hashes (fingerprint, digest) should be 64 hex characters
	DummySHA256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	DummyHexSerialNumber   = "0123456789abcdef"
	DummyPEMCACertificates = "-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n"

	DummyPublicKeyPEM = "-----BEGIN PUBLIC KEY-----\n" +
		"MIICIjANBgkqhkiG9w0BAQEFAAOCAg8AMIICCgKCAgEArxkwuPhDFS6W5xH/1mLT\n" +
		"Saxs13N6zFbTWIF8hn/NY5qyIbaiwAXtENyNw6HRJgxGg4XIdEyLTjB+UMUUKaON\n" +
		"wtXRSQoBxdvV+Jyde/NcME33t2OwuP0QW66RtKjNvodyw4KLzaVjzOXOcF0WCMc/\n" +
		"F5xqNnPzNjUgqIAjz3Hy+z4NZcgOIg3wUtBQFSSRmzNksv30z8KB7WQrdhIVorn9\n" +
		"nYQOymuy6OOGK3qHQtYbMLaOhDF5Vrwjj3nU1y+P37QGY0tnJKuXlcpGxI7KdY29\n" +
		"4I3Qz+BGzb4ZYtXMnO3NdVUi4mxmxU0LmQ7VRdtzdLczq2CPJ2WbcM6dRWfTDh6+\n" +
		"c7CC+7+VAw9qymNJqW7L1obMJCnLzpppOUh4F3WSUtIuKqFvjZ5xS3QpEHblDZ2n\n" +
		"Ti65Nn2GbsyV+saqNJNuGfTJoS4I8ahjIcchCiu3D316nLs9D6c0rDK6llmJGtTK\n" +
		"flIQ2BFfcamWeeIyMSWH+u3kiJM66aau5Rk6QWYiJ14aik06k/+ZLFsLk5/mUwyQ\n" +
		"MaT1sOPd5gqRyK+th2UsdoZutNOdVX1gQ698qwUfMhNjdK3KeI35d/clnGauPeOJ\n" +
		"6fX2K/V7XSnT+pdcE11f3ESAYTB2nrIIx3+scawYjTDwD+wbPgJxdn0sZi93mWaJ\n" +
		"AOu5xB0NI+laxYOkOdxkbIUCAwEAAQ==\n" +
		"-----END PUBLIC KEY-----\n"

	DummyPublicKeyBase64 = "LS0tLS1CRUdJTiBQVUJMSUMgS0VZLS0tLS0KTUlJQ0lqQU5CZ2txaGtpRzl3MEJBUUVGQUFPQ0FnOEFNSUlDQ2dLQ0FnRUFyeGt3dVBoREZTNlc1eEgvMW1MVApTYXhzMTNONnpGYlRXSUY4aG4vTlk1cXlJYmFpd0FYdEVOeU53NkhSSmd4R2c0WElkRXlMVGpCK1VNVVVLYU9OCnd0WFJTUW9CeGR2VitKeWRlL05jTUUzM3QyT3d1UDBRVzY2UnRLak52b2R5dzRLTHphVmp6T1hPY0YwV0NNYy8KRjV4cU5uUHpOalVncUlBanozSHkrejROWmNnT0lnM3dVdEJRRlNTUm16TmtzdjMwejhLQjdXUXJkaElWb3JuOQpuWVFPeW11eTZPT0dLM3FIUXRZYk1MYU9oREY1VnJ3amozblUxeStQMzdRR1kwdG5KS3VYbGNwR3hJN0tkWTI5CjRJM1F6K0JHemI0Wll0WE1uTzNOZFZVaTRteG14VTBMbVE3VlJkdHpkTGN6cTJDUEoyV2JjTTZkUldmVERoNisKYzdDQys3K1ZBdzlxeW1OSnFXN0wxb2JNSkNuTHpwcHBPVWg0RjNXU1V0SXVLcUZ2alo1eFMzUXBFSGJsRFoybgpUaTY1Tm4yR2JzeVYrc2FxTkpOdUdmVEpvUzRJOGFoakljY2hDaXUzRDMxNm5MczlENmMwckRLNmxsbUpHdFRLCmZsSVEyQkZmY2FtV2VlSXlNU1dIK3Uza2lKTTY2YWF1NVJrNlFXWWlKMTRhaWswNmsvK1pMRnNMazUvbVV3eVEKTWFUMXNPUGQ1Z3FSeUsrdGgyVXNkb1p1dE5PZFZYMWdRNjk4cXdVZk1oTmpkSzNLZUkzNWQvY2xuR2F1UGVPSgo2ZlgySy9WN1hTblQrcGRjRTExZjNFU0FZVEIybnJJSXgzK3NjYXdZalREd0Qrd2JQZ0p4ZG4wc1ppOTNtV2FKCkFPdTV4QjBOSStsYXhZT2tPZHhrYklVQ0F3RUFBUT09Ci0tLS0tRU5EIFBVQkxJQyBLRVktLS0tLQo="
)

func (s *MockService) ConfigureVisitor(url string, visitor mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "privateca.googleapis.com") {
		return
	}

	visitor.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".deleteTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".expireTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".endTime", mockgcpregistry.PlaceholderTimestamp)

	visitor.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".response.deleteTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".response.expireTime", mockgcpregistry.PlaceholderTimestamp)

	visitor.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.RemovePath(".metadata.requestedCancellation")
	visitor.ReplacePath(".done", true)

	visitor.ReplacePath(".caCertificateDescriptions[].subjectDescription.notBeforeTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".caCertificateDescriptions[].subjectDescription.notAfterTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".caCertificateDescriptions[].subjectDescription.hexSerialNumber", DummyHexSerialNumber)
	visitor.ReplacePath(".caCertificateDescriptions[].authorityKeyId.keyId", DummyKeyID)
	visitor.ReplacePath(".caCertificateDescriptions[].subjectKeyId.keyId", DummyKeyID)

	visitor.ReplacePath(".caCertificateDescriptions[].certFingerprint.sha256Hash", DummySHA256)
	visitor.ReplacePath(".caCertificateDescriptions[].tbsCertificateDigest", DummySHA256)
	visitor.RemovePath(".caCertificateDescriptions[].publicKey.format")
	visitor.ReplacePath(".caCertificateDescriptions[].publicKey.key", DummyPublicKeyBase64)
	visitor.ReplacePath(".accessUrls.caCertificateAccessUrl", "http://privateca-content-00000000-0000-0000-0000-000000000000.storage.googleapis.com/ca.crt")
	visitor.ReplacePath(".accessUrls.crlAccessUrls[]", "http://privateca-content-00000000-0000-0000-0000-000000000000.storage.googleapis.com/crl")

	visitor.ReplacePath(".status.caCertificateDescriptions[].subjectDescription.notBeforeTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".status.caCertificateDescriptions[].subjectDescription.notAfterTime", mockgcpregistry.PlaceholderTimestamp)

	visitor.ReplacePath(".response.caCertificateDescriptions[].subjectDescription.notBeforeTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".response.caCertificateDescriptions[].subjectDescription.notAfterTime", mockgcpregistry.PlaceholderTimestamp)
	visitor.ReplacePath(".response.caCertificateDescriptions[].subjectDescription.hexSerialNumber", DummyHexSerialNumber)
	visitor.ReplacePath(".response.caCertificateDescriptions[].authorityKeyId.keyId", DummyKeyID)
	visitor.ReplacePath(".response.caCertificateDescriptions[].subjectKeyId.keyId", DummyKeyID)
	visitor.ReplacePath(".response.caCertificateDescriptions[].certFingerprint.sha256Hash", DummySHA256)
	visitor.ReplacePath(".response.caCertificateDescriptions[].tbsCertificateDigest", DummySHA256)
	visitor.RemovePath(".response.caCertificateDescriptions[].publicKey.format")
	visitor.ReplacePath(".response.caCertificateDescriptions[].publicKey.key", DummyPublicKeyBase64)
	visitor.ReplacePath(".pemCaCertificates[]", DummyPEMCACertificates)
	visitor.ReplacePath(".response.pemCaCertificates[]", DummyPEMCACertificates)
	visitor.ReplacePath(".response.accessUrls.caCertificateAccessUrl", "http://privateca-content-00000000-0000-0000-0000-000000000000.storage.googleapis.com/ca.crt")
	visitor.ReplacePath(".response.accessUrls.crlAccessUrls[]", "http://privateca-content-00000000-0000-0000-0000-000000000000.storage.googleapis.com/crl")
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if strings.Contains(event.URL(), "privateca.googleapis.com") {
		event.VisitResponseStringValues(func(path string, value string) {
			if strings.HasSuffix(path, ".authorityKeyId.keyId") || strings.HasSuffix(path, ".subjectKeyId.keyId") {
				replacements.ReplaceStringValue(value, DummyKeyID)
			}
			if strings.HasSuffix(path, ".certFingerprint.sha256Hash") || strings.HasSuffix(path, ".tbsCertificateDigest") {
				replacements.ReplaceStringValue(value, DummySHA256)
			}
			if strings.HasSuffix(path, ".publicKey.key") {
				replacements.ReplaceStringValue(value, DummyPublicKeyBase64)
				if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
					replacements.ReplaceStringValue(string(decoded), DummyPublicKeyPEM)
				}
			}
			if strings.HasSuffix(path, ".hexSerialNumber") {
				replacements.ReplaceStringValue(value, DummyHexSerialNumber)
			}
			if strings.HasSuffix(path, "pemCaCertificates") || strings.HasSuffix(path, "pemCaCertificates[]") {
				replacements.ReplaceStringValue(value, DummyPEMCACertificates)
			}
		})
	}
}
