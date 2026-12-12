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
const dummyPrivateKey = "VGhpcyBzaG91bGQgcmVhbGx5IGJlIGEga2V5LCBidXQgaW5zdGVhZCB3ZSBqdXN0IHVzZSBhIHBsYWNlaG9sZGVyIHZhbHVlLiAgSSBkb24ndCB0aGluayBpdCBtYXR0ZXJzIGZvciBvdXIgdGVzdHMu"
const DummyPublicKeyData = "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSUMvRENDQWVTZ0F3SUJBZ0lJVGNoUi90aEtyU0V3RFFZSktvWklodmNOQVFFRkJRQXdJREVlTUJ3R0ExVUUKQXd3Vk1URXlNRGN3TmpRME56a3lNREk1TXpFM016RXpNQ0FYRFRJMk1USXdOekl4TURrME0xb1lEems1T1RreApNajMxTWpNMU9UVTVXakFnTVI0d0hBWURWUVFEREJVeE1USXdOekEyTkRRM09USXdNamt6TVRjek1UTXdnZ0VpCk1BMEdDU3FHU0liM0RRRUJBUVVBQTRJQkR3QXdnZ0VLQW9JQkFRRGR3QzZVMll3RzlidDZqMStxZ3Bycjc4VmoKRGdhcnJsU254S1VvZ295UysxdWlHV3hORWhsWGV3TC9RSTF3TGxjdzZOV0xMSjFibkh2UU13ZVA0amlKdkNabgpVWjBSRU1KN091RDFuWlNvLzkvZUthZU5BaFhiazJaVkRqc0k2dEF6QkZsZDk5REVJeW9sVkl4ampoZDYrdnY2CkpIcDZWVFlxcE90UHA3dDZLL2x0dm9kN25tL2dxYTlqa255NXZyT0krUlJhNDhDQ2ovWHh5MHd1L1ZiaXhLdkEKOEJsTExyZ0pqU3VJV0pSTi9BVjZidFBZRHA2bEpDL2svRFBja1YyanpJeTFkeWVkNituZ3psa0d0ayt2ZFY3agpvNmt1bFp1cUl0KzIzVkdLempBd3lhdHRPbHNhSVcwYU9pUHhtZUNzNEdza0hFdjE2d1lCODNJK0h0SmZBZ01CCkFBR2pPREEyTUF3R0ExVWRFd0VCL3dRQ01BQXdEZ1lEVlIwUEFRSC9CQVFEQWdlQU1CWUdBMVVkSlFFQi93UU0KTUFvR0NDc0dBUVVGQndNQ01BMEdDU3FHU0liM0RRRUJCUVVBQTRJQkFRQ3BMZUsxSDdrZmFDUWYzbmUwcTNTZwpDbzZ0bXR4K2djWEFSYUhXUXcyS3VuN0E0bmhpanJRQ2szTUVwRkExcHE3TnJxZHh3S0xaR0I2N0RGMDB2eXBnClVXTloyekhmYzVYblc4alZvV0s0YVR0NXBHcjZVTTB2R0llWk51Y2VwTWJ0UVFKVXhDTUlyRWhNQjdGNzViUGkKYUptQ1kwMXQ3QXJGcjVneGhTdjhBL0ZmbSs3Y2RNTHpDZTZ6M1FZT2lBcm5lUmFaa2V1WXpoUkJIa012SEt2TApDTllpcm1mOGJESkREL21Pb01KZTFEbzJSWHFnREdMY2NPUzdKRFdyRXhrV1JYK3R4WWRXNkN1eC81OFhEaUc0CjYxZlIwYUtkYVJ5MWJNQWYxWmNnc1Y1bUFJSlNmSk5qUnNaQW5Bd0lTK3pyaWhzWC9rZXFFK2NKT1pPYWhvNlQKLS0tLS1FTkQgQ0VSVElGSUNBVEUtLS0tLQo="

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	// ServiceAccountKeys
	replacements.ReplacePath(".validAfterTime", "2024-04-01T12:34:56Z")
	replacements.ReplacePath(".keys[].validAfterTime", "2024-04-01T12:34:56Z")
	replacements.ReplacePath(".privateKeyData", dummyPrivateKey)
	replacements.ReplacePath(".keys[].privateKeyData", dummyPrivateKey)
	replacements.ReplacePath(".publicKeyData", DummyPublicKeyData)
	replacements.ReplacePath(".keys[].publicKeyData", DummyPublicKeyData)

	// Deny Policies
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
				replacements.ReplaceStringValue(value, dummyPrivateKey)
			case ".publicKeyData":
				replacements.ReplaceStringValue(value, DummyPublicKeyData)
			}
		})
	}
}
