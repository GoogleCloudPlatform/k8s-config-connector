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

package compute

import (
	"testing"

	pb "cloud.google.com/go/compute/apiv1/computepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
)

func TestSecurityPolicyAssignGCPDefaults(t *testing.T) {
	adapter := &SecurityPolicyAdapter{}

	tests := []struct {
		name         string
		desired      *pb.SecurityPolicy
		actual       *pb.SecurityPolicy
		wantDiffLen  int
		expectedDiff []string
	}{
		{
			name: "CEL expression rule with omitted versionedExpr, config, and empty nested option blocks",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("allow"),
						Priority: direct.LazyPtr(int32(1)),
						Match: &pb.SecurityPolicyRuleMatcher{
							Expr: &pb.Expr{
								Expression: direct.LazyPtr("'[FR,BE,IR,DE,US,NL]'.contains(origin.region_code)"),
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Id:                direct.LazyPtr(uint64(12345)),
				CreationTimestamp: direct.LazyPtr("2026-01-01T00:00:00Z"),
				Fingerprint:       direct.LazyPtr("fp123"),
				SelfLink:          direct.LazyPtr("https://compute.googleapis.com/..."),
				Type:              direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:      direct.LazyPtr("allow"),
						Priority:    direct.LazyPtr(int32(1)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr(""),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							Expr: &pb.Expr{
								Expression: direct.LazyPtr("'[FR,BE,IR,DE,US,NL]'.contains(origin.region_code)"),
							},
							VersionedExpr: direct.LazyPtr(""),
							Config:        &pb.SecurityPolicyRuleMatcherConfig{},
						},
						HeaderAction:           &pb.SecurityPolicyRuleHttpHeaderAction{},
						RedirectOptions:        &pb.SecurityPolicyRuleRedirectOptions{},
						PreconfiguredWafConfig: &pb.SecurityPolicyRulePreconfiguredWafConfig{},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "IP range config rule with omitted expr, and empty nested option blocks",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("allow"),
						Priority: direct.LazyPtr(int32(2)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:      direct.LazyPtr("allow"),
						Priority:    direct.LazyPtr(int32(2)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr(""),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
							Expr: &pb.Expr{},
						},
						HeaderAction:           &pb.SecurityPolicyRuleHttpHeaderAction{},
						RedirectOptions:        &pb.SecurityPolicyRuleRedirectOptions{},
						PreconfiguredWafConfig: &pb.SecurityPolicyRulePreconfiguredWafConfig{},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "Omitted default rule (priority 2147483647) in desired spec",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("allow"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"192.168.1.0/24"},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:      direct.LazyPtr("allow"),
						Priority:    direct.LazyPtr(int32(1000)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr(""),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"192.168.1.0/24"},
							},
						},
					},
					{
						Action:      direct.LazyPtr("deny(403)"),
						Priority:    direct.LazyPtr(int32(2147483647)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr("Default rule, higher priority overrides it"),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"*"},
							},
						},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "RateLimitOptions subfields normalization",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("throttle"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
						RateLimitOptions: &pb.SecurityPolicyRuleRateLimitOptions{
							ConformAction: direct.LazyPtr("allow"),
							ExceedAction:  direct.LazyPtr("deny(429)"),
							RateLimitThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(100)),
								IntervalSec: direct.LazyPtr(int32(60)),
							},
							EnforceOnKeyConfigs: []*pb.SecurityPolicyRuleRateLimitOptionsEnforceOnKeyConfig{
								{
									EnforceOnKeyType: direct.LazyPtr("IP"),
								},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:      direct.LazyPtr("throttle"),
						Priority:    direct.LazyPtr(int32(1000)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr(""),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
						RateLimitOptions: &pb.SecurityPolicyRuleRateLimitOptions{
							ConformAction:    direct.LazyPtr("allow"),
							ExceedAction:     direct.LazyPtr("deny(429)"),
							EnforceOnKeyName: direct.LazyPtr(""),
							BanDurationSec:   direct.LazyPtr(int32(0)),
							BanThreshold:     &pb.SecurityPolicyRuleRateLimitOptionsThreshold{},
							RateLimitThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(100)),
								IntervalSec: direct.LazyPtr(int32(60)),
							},
							EnforceOnKeyConfigs: []*pb.SecurityPolicyRuleRateLimitOptionsEnforceOnKeyConfig{
								{
									EnforceOnKeyType: direct.LazyPtr("IP"),
									EnforceOnKeyName: direct.LazyPtr(""),
								},
							},
							ExceedRedirectOptions: &pb.SecurityPolicyRuleRedirectOptions{},
						},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "Omitted RateLimitOptions normalized when actual has zero-valued fields and thresholds",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("allow"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("allow"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
						RateLimitOptions: &pb.SecurityPolicyRuleRateLimitOptions{
							EnforceOnKey: direct.LazyPtr("ALL"),
							RateLimitThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(0)),
								IntervalSec: direct.LazyPtr(int32(0)),
							},
							BanThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(0)),
								IntervalSec: direct.LazyPtr(int32(0)),
							},
							ExceedRedirectOptions: &pb.SecurityPolicyRuleRedirectOptions{},
						},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "Omitted RateLimitOptions retains diff when actual has active rate limit threshold",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("throttle"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("throttle"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
						RateLimitOptions: &pb.SecurityPolicyRuleRateLimitOptions{
							ConformAction: direct.LazyPtr("allow"),
							ExceedAction:  direct.LazyPtr("deny(429)"),
							RateLimitThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(100)),
								IntervalSec: direct.LazyPtr(int32(60)),
							},
						},
					},
				},
			},
			wantDiffLen: 1,
		},
		{
			name: "RateLimitOptions ExceedRedirectOptions subfields and nil EnforceOnKeyConfigs normalization",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("throttle"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
						RateLimitOptions: &pb.SecurityPolicyRuleRateLimitOptions{
							ConformAction: direct.LazyPtr("allow"),
							ExceedAction:  direct.LazyPtr("redirect"),
							RateLimitThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(100)),
								IntervalSec: direct.LazyPtr(int32(60)),
							},
							ExceedRedirectOptions: &pb.SecurityPolicyRuleRedirectOptions{
								Type: direct.LazyPtr("GOOGLE_RECAPTCHA"),
							},
							EnforceOnKeyConfigs: []*pb.SecurityPolicyRuleRateLimitOptionsEnforceOnKeyConfig{
								nil,
								{
									EnforceOnKeyType: direct.LazyPtr("IP"),
								},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("throttle"),
						Priority: direct.LazyPtr(int32(1000)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"10.0.0.0/8"},
							},
						},
						RateLimitOptions: &pb.SecurityPolicyRuleRateLimitOptions{
							ConformAction: direct.LazyPtr("allow"),
							ExceedAction:  direct.LazyPtr("redirect"),
							RateLimitThreshold: &pb.SecurityPolicyRuleRateLimitOptionsThreshold{
								Count:       direct.LazyPtr(int32(100)),
								IntervalSec: direct.LazyPtr(int32(60)),
							},
							ExceedRedirectOptions: &pb.SecurityPolicyRuleRedirectOptions{
								Type:   direct.LazyPtr("GOOGLE_RECAPTCHA"),
								Target: direct.LazyPtr(""),
							},
							EnforceOnKeyConfigs: []*pb.SecurityPolicyRuleRateLimitOptionsEnforceOnKeyConfig{
								nil,
								{
									EnforceOnKeyType: direct.LazyPtr("IP"),
									EnforceOnKeyName: direct.LazyPtr(""),
								},
							},
						},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "Full scenario reproducing issue 6486",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("allow"),
						Priority: direct.LazyPtr(int32(1)),
						Match: &pb.SecurityPolicyRuleMatcher{
							Expr: &pb.Expr{
								Expression: direct.LazyPtr("'[FR,BE,IR,DE,US,NL]'.contains(origin.region_code)"),
							},
						},
					},
					{
						Action:      direct.LazyPtr("allow"),
						Description: direct.LazyPtr("Allowed office IPs"),
						Preview:     direct.LazyPtr(true),
						Priority:    direct.LazyPtr(int32(2)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"192.168.0.1/32"},
							},
						},
					},
					{
						Action:      direct.LazyPtr("deny(403)"),
						Description: direct.LazyPtr("Default rule, higher priority overrides it"),
						Priority:    direct.LazyPtr(int32(2147483647)),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"*"},
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Id:          direct.LazyPtr(uint64(987654321)),
				Fingerprint: direct.LazyPtr("fpxyz"),
				Type:        direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:      direct.LazyPtr("allow"),
						Priority:    direct.LazyPtr(int32(1)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr(""),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							Expr: &pb.Expr{
								Expression: direct.LazyPtr("'[FR,BE,IR,DE,US,NL]'.contains(origin.region_code)"),
							},
							VersionedExpr: direct.LazyPtr(""),
							Config:        &pb.SecurityPolicyRuleMatcherConfig{},
						},
						HeaderAction:           &pb.SecurityPolicyRuleHttpHeaderAction{},
						RedirectOptions:        &pb.SecurityPolicyRuleRedirectOptions{},
						PreconfiguredWafConfig: &pb.SecurityPolicyRulePreconfiguredWafConfig{},
					},
					{
						Action:      direct.LazyPtr("allow"),
						Description: direct.LazyPtr("Allowed office IPs"),
						Preview:     direct.LazyPtr(true),
						Priority:    direct.LazyPtr(int32(2)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"192.168.0.1/32"},
							},
							Expr: &pb.Expr{},
						},
						HeaderAction:           &pb.SecurityPolicyRuleHttpHeaderAction{},
						RedirectOptions:        &pb.SecurityPolicyRuleRedirectOptions{},
						PreconfiguredWafConfig: &pb.SecurityPolicyRulePreconfiguredWafConfig{},
					},
					{
						Action:      direct.LazyPtr("deny(403)"),
						Description: direct.LazyPtr("Default rule, higher priority overrides it"),
						Preview:     direct.LazyPtr(false),
						Priority:    direct.LazyPtr(int32(2147483647)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Match: &pb.SecurityPolicyRuleMatcher{
							VersionedExpr: direct.LazyPtr("SRC_IPS_V1"),
							Config: &pb.SecurityPolicyRuleMatcherConfig{
								SrcIpRanges: []string{"*"},
							},
						},
						HeaderAction:           &pb.SecurityPolicyRuleHttpHeaderAction{},
						RedirectOptions:        &pb.SecurityPolicyRuleRedirectOptions{},
						PreconfiguredWafConfig: &pb.SecurityPolicyRulePreconfiguredWafConfig{},
					},
				},
			},
			wantDiffLen: 0,
		},
		{
			name: "Genuine change is detected and not suppressed",
			desired: &pb.SecurityPolicy{
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:   direct.LazyPtr("deny(502)"), // changed action
						Priority: direct.LazyPtr(int32(1)),
						Match: &pb.SecurityPolicyRuleMatcher{
							Expr: &pb.Expr{
								Expression: direct.LazyPtr("'[FR,BE,IR,DE,US,NL]'.contains(origin.region_code)"),
							},
						},
					},
				},
			},
			actual: &pb.SecurityPolicy{
				Type: direct.LazyPtr("CLOUD_ARMOR"),
				Rules: []*pb.SecurityPolicyRule{
					{
						Action:      direct.LazyPtr("allow"),
						Priority:    direct.LazyPtr(int32(1)),
						Kind:        direct.LazyPtr("compute#securityPolicyRule"),
						Description: direct.LazyPtr(""),
						Preview:     direct.LazyPtr(false),
						Match: &pb.SecurityPolicyRuleMatcher{
							Expr: &pb.Expr{
								Expression: direct.LazyPtr("'[FR,BE,IR,DE,US,NL]'.contains(origin.region_code)"),
							},
							VersionedExpr: direct.LazyPtr(""),
							Config:        &pb.SecurityPolicyRuleMatcherConfig{},
						},
						HeaderAction:           &pb.SecurityPolicyRuleHttpHeaderAction{},
						RedirectOptions:        &pb.SecurityPolicyRuleRedirectOptions{},
						PreconfiguredWafConfig: &pb.SecurityPolicyRulePreconfiguredWafConfig{},
					},
				},
			},
			wantDiffLen: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adapter.assignGCPDefaults(tc.desired, tc.actual)
			paths, _, err := common.CompareProtoMessageStructuredDiff(tc.desired, tc.actual, common.BasicDiff)
			if err != nil {
				t.Fatalf("unexpected error comparing proto messages: %v", err)
			}
			if len(paths) != tc.wantDiffLen {
				t.Errorf("got %d diff paths %v, want %d", len(paths), paths.UnsortedList(), tc.wantDiffLen)
			}
		})
	}
}
