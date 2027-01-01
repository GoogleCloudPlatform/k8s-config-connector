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

package mockiam

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

const EtagPlaceholder = "abcdef0123A="
const UIDPlaceholder = "111111111111111111111"
const DummyPrivateKey = "VGhpcyBzaG91bGQgcmVhbGx5IGJlIGEga2V5LCBidXQgaW5zdGVhZCB3ZSBqdXN0IHVzZSBhIHBsYWNlaG9sZGVyIHZhbHVlLiAgSSBkb24ndCB0aGluayBpdCBtYXR0ZXJzIGZvciBvdXIgdGVzdHMu"
const DummyPublicKeyData = "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSUM5ekNDQWQrZ0F3SUJBZ0lJRDJ0MXF5dkVjY2N3RFFZSktvWklodmNOQVFFTEJRQXdJREVlTUJ3R0ExVUUKQXhNVk1URXhNVEV4TVRFeE1URXhNVEV4TVRFeE1URXhNQjRYRFRJME1EUXdNVEV5TXpRMU5sb1hEVE0yTURRdwpNVEV5TXpRMU5sb3dJREVlTUJ3R0ExVUVBeE1WTVRFeE1URXhNVEV4TVRFeE1URXhNVEV4TVRFeE1JSUJJakFOCkJna3Foa2lHOXcwQkFRRUZBQU9DQVE4QU1JSUJDZ0tDQVFFQXV6dmRsN0xNUGpualhIYzlDU1RERURXblZ4a1IKUHJndDFGQ1ZXZ2VRUW1aOVRxMnh1VzBsbVVmL0Z5WUc5N2ZhcEN5YUZXeHZJNlFidGk3bTdnSytZeXVFWnBHcgpVMWdNMytxZ1FPazdXamdJYWRza0NqdDFTYmYxTTZFc2NRVlB4d2FOaXFNYVlpbEErdEVaeUtRZGE1bVIwODJoClNxbjJqOUdEbDRIbU1NNDlKVEV4OHU2QThaUXNaZE1CWWpLUGNNTkdVWTN5ZGdWNklMd3BFZE5iSE5PUHEvZlIKS3dReXBGVjJKTXJYVjRYWnBSdGZXMVVZbytCL2g2RjFNRlovd2MyYTFQZzZRalJETjhoTnBsQk9YRkFNU05VLwpwaThKdDM4d3N3THVvM2dqV2VDekcra290LzNCMVV6QVhiNGMvbFp5RmYrNWxqQlQ1MWVSalF3Vlh3SURBUUFCCm96VXdNekFPQmdOVkhROEJBZjhFQkFNQ0I0QXdFd1lEVlIwbEJBd3dDZ1lJS3dZQkJRVUhBd0l3REFZRFZSMFQKQVFIL0JBSXdBREFOQmdrcWhraUc5dzBCQVFzRkFBT0NBUUVBY3dsKzhyKzViUW5LdEczVmRwVWxOZjVlTWl5NgpMUi9BRFNveS9rdEo4L2Rsd1IzeXpCTkdRWnVzR0Q1cTZVOVZ5ZnBRWmV1d2dJYnU2WEt5bjJvUUd0b1JOZGJjClJ6Mi91QnRYN1lTREVCMFBhQlVJcjlhWGJESWloMHY3NXRqUFd4MnVJZGJwZmZ2WmI1bUlzUXhleXdWOW05dm0Ka25MOCtKSmV2aUlBUGxQUG1Jc1h1S255ZDkzZnAwT05XM2VZSGRHOTY2MVpiakVVMmdOYUtmbHphbnhxS0d6NwoxaXZGTmp4TEl4Y3BFay9LT3hGZm9WdGlHcEhIM3hvaVB1RjlBeFpVT1NabDNaQlk0bUg0YmE2cW0vdGhxVlgvCjdHWklhejJYOVRMSnZ0M0NLMkI0djV2V0R1Z2NSRkJ2Q09OUWZVNlNYL0M3VXpydVNHVlg4czR0Mmc9PQotLS0tLUVORCBDRVJUSUZJQ0FURS0tLS0tCg=="

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "iam.googleapis.com") {
		return
	}

	// ServiceAccountKeys
	replacements.ReplacePath(".validAfterTime", "2024-04-01T12:34:56Z")
	replacements.ReplacePath(".keys[].validAfterTime", "2024-04-01T12:34:56Z")
	replacements.ReplacePath(".privateKeyData", DummyPrivateKey)
	replacements.ReplacePath(".keys[].privateKeyData", DummyPrivateKey)
	replacements.ReplacePath(".publicKeyData", DummyPublicKeyData)
	replacements.ReplacePath(".keys[].publicKeyData", DummyPublicKeyData)

	// WorkforcePoolProviders
	replacements.ReplacePath(".oidc.clientSecret.value.thumbprint", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".extraAttributesOauth2Client.clientSecret.value.thumbprint", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".policy.etag", EtagPlaceholder)
	replacements.ReplacePath(".policies[].etag", EtagPlaceholder)
	replacements.ReplacePath(".policies[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".policies[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".policies[].deleteTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.deleteTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".policies[].uid", UIDPlaceholder)
	replacements.ReplacePath(".uid", UIDPlaceholder)
	replacements.ReplacePath(".policyUid", UIDPlaceholder)
	replacements.ReplacePath(".response.policyUid", UIDPlaceholder)

	// Access Policies and V3 resources
	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	// TODO: If all normalizers should filter by host, we could auto-filter (i.e. only call normalizers with matching hosts)
	if strings.Contains(event.URL(), "iam.googleapis.com") {
		event.VisitResponseStringValues(func(path string, value string) {
			switch path {
			case ".name":
				tokens := strings.Split(value, "/")
				if len(tokens) == 6 && tokens[4] == "keys" {
					replacements.ReplaceStringValue(tokens[5], "${serviceAccountKeyID}")
				}
			case ".policyUid":
				if strings.HasPrefix(value, "puid_") {
					replacements.ReplaceStringValue(value, UIDPlaceholder)
				}
			case ".privateKeyData":
				replacements.ReplaceStringValue(value, DummyPrivateKey)
			case ".publicKeyData":
				replacements.ReplaceStringValue(value, DummyPublicKeyData)
			}
		})
	}
}
