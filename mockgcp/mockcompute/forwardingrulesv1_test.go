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

package mockcompute

import (
	"context"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newTestForwardingRulesServers() (*GlobalForwardingRulesV1, *RegionalForwardingRulesV1, context.Context) {
	ctx := context.Background()
	st := storage.NewInMemoryStorage()
	projectData := &projects.ProjectData{
		ID:     "test-project",
		Number: 123456789012,
	}
	projectStore := &mockProjectStore{
		projectsByID:     map[string]*projects.ProjectData{"test-project": projectData},
		projectsByNumber: map[string]*projects.ProjectData{"123456789012": projectData},
	}
	env := &common.MockEnvironment{
		Projects: projectStore,
	}
	svc := New(env, st).(*MockService)
	globalServer := &GlobalForwardingRulesV1{MockService: svc}
	regionalServer := &RegionalForwardingRulesV1{MockService: svc}
	return globalServer, regionalServer, ctx
}

func TestGlobalForwardingRulesV1_Insert_PSCLabelsValidation(t *testing.T) {
	globalServer, _, ctx := newTestForwardingRulesServers()

	expectedErrSubstr := "Invalid value for field 'resource.labels': ''. Invalid field set in Private Service Connect Forwarding Rule. This field should not be set., invalid"

	tests := []struct {
		name        string
		ruleName    string
		target      string
		labels      map[string]string
		wantErr     bool
		wantErrCode codes.Code
	}{
		{
			name:        "PSC all-apis target with labels is rejected",
			ruleName:    "rule-psc-all-apis-labels",
			target:      "all-apis",
			labels:      map[string]string{"env": "prod"},
			wantErr:     true,
			wantErrCode: codes.InvalidArgument,
		},
		{
			name:     "PSC all-apis target without labels succeeds",
			ruleName: "rule-psc-all-apis-no-labels",
			target:   "all-apis",
			labels:   nil,
			wantErr:  false,
		},
		{
			name:        "PSC vpc-sc target with labels is rejected",
			ruleName:    "rule-psc-vpc-sc-labels",
			target:      "vpc-sc",
			labels:      map[string]string{"env": "prod"},
			wantErr:     true,
			wantErrCode: codes.InvalidArgument,
		},
		{
			name:     "PSC vpc-sc target without labels succeeds",
			ruleName: "rule-psc-vpc-sc-no-labels",
			target:   "vpc-sc",
			labels:   nil,
			wantErr:  false,
		},
		{
			name:        "PSC serviceAttachment target with labels is rejected",
			ruleName:    "rule-psc-sa-labels",
			target:      "projects/test-project/regions/us-central1/serviceAttachments/my-sa",
			labels:      map[string]string{"env": "prod"},
			wantErr:     true,
			wantErrCode: codes.InvalidArgument,
		},
		{
			name:     "PSC serviceAttachment target without labels succeeds",
			ruleName: "rule-psc-sa-no-labels",
			target:   "projects/test-project/regions/us-central1/serviceAttachments/my-sa",
			labels:   nil,
			wantErr:  false,
		},
		{
			name:     "non-PSC target with labels succeeds",
			ruleName: "rule-non-psc-labels",
			target:   "projects/test-project/global/targetHttpProxies/my-proxy",
			labels:   map[string]string{"env": "prod"},
			wantErr:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := &pb.InsertGlobalForwardingRuleRequest{
				Project: "test-project",
				ForwardingRuleResource: &pb.ForwardingRule{
					Name:   PtrTo(tc.ruleName),
					Target: PtrTo(tc.target),
					Labels: tc.labels,
				},
			}
			_, err := globalServer.Insert(ctx, req)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				s, ok := status.FromError(err)
				if !ok {
					t.Fatalf("expected gRPC status error, got %v", err)
				}
				if s.Code() != tc.wantErrCode {
					t.Errorf("expected error code %v, got %v", tc.wantErrCode, s.Code())
				}
				if !strings.Contains(s.Message(), expectedErrSubstr) {
					t.Errorf("expected error message to contain %q, got %q", expectedErrSubstr, s.Message())
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}

func TestRegionalForwardingRulesV1_Insert_PSCLabelsValidation(t *testing.T) {
	_, regionalServer, ctx := newTestForwardingRulesServers()

	expectedErrSubstr := "Invalid value for field 'resource.labels': ''. Invalid field set in Private Service Connect Forwarding Rule. This field should not be set., invalid"

	tests := []struct {
		name        string
		ruleName    string
		target      string
		labels      map[string]string
		wantErr     bool
		wantErrCode codes.Code
	}{
		{
			name:        "regional PSC serviceAttachment target with labels is rejected",
			ruleName:    "reg-psc-sa-labels",
			target:      "projects/test-project/regions/us-central1/serviceAttachments/my-sa",
			labels:      map[string]string{"env": "prod"},
			wantErr:     true,
			wantErrCode: codes.InvalidArgument,
		},
		{
			name:     "regional PSC serviceAttachment target without labels succeeds",
			ruleName: "reg-psc-sa-no-labels",
			target:   "projects/test-project/regions/us-central1/serviceAttachments/my-sa",
			labels:   nil,
			wantErr:  false,
		},
		{
			name:     "regional non-PSC target with labels succeeds",
			ruleName: "reg-non-psc-labels",
			target:   "projects/test-project/regions/us-central1/targetPools/my-pool",
			labels:   map[string]string{"env": "prod"},
			wantErr:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := &pb.InsertForwardingRuleRequest{
				Project: "test-project",
				Region:  "us-central1",
				ForwardingRuleResource: &pb.ForwardingRule{
					Name:   PtrTo(tc.ruleName),
					Target: PtrTo(tc.target),
					Labels: tc.labels,
				},
			}
			_, err := regionalServer.Insert(ctx, req)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				s, ok := status.FromError(err)
				if !ok {
					t.Fatalf("expected gRPC status error, got %v", err)
				}
				if s.Code() != tc.wantErrCode {
					t.Errorf("expected error code %v, got %v", tc.wantErrCode, s.Code())
				}
				if !strings.Contains(s.Message(), expectedErrSubstr) {
					t.Errorf("expected error message to contain %q, got %q", expectedErrSubstr, s.Message())
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}
