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

package mockrun

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/run/v2"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type testProjectStore struct {
	projectsByID map[string]*projects.ProjectData
}

func (s *testProjectStore) GetProject(project *projects.ProjectName) (*projects.ProjectData, error) {
	return s.GetProjectByID(project.ProjectID)
}

func (s *testProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if p, ok := s.projectsByID[projectID]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (s *testProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	return nil, status.Errorf(codes.NotFound, "project number %q not found", projectNumberAsString)
}

func (s *testProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	return s.GetProjectByID(projectIDOrNumber)
}

func setupTestServicesV2() *ServicesV2 {
	st := storage.NewInMemoryStorage()
	env := &common.MockEnvironment{
		Projects: &testProjectStore{
			projectsByID: map[string]*projects.ProjectData{
				"test-project": {
					ID:     "test-project",
					Number: 1234567890,
				},
			},
		},
	}
	ms := &MockService{
		MockEnvironment: env,
		storage:         st,
		operations:      operations.NewOperationsService(st),
	}
	return &ServicesV2{MockService: ms}
}

func assertServiceIapJSON(t *testing.T, svc *pb.Service, wantIapEnabled bool) {
	t.Helper()
	// Matches httpmux.Options{EmitUnpopulated: false} configured in MockService.NewHTTPMux.
	raw, err := (protojson.MarshalOptions{EmitUnpopulated: false}).Marshal(svc)
	if err != nil {
		t.Fatalf("protojson.Marshal failed: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	val, present := m["iapEnabled"]
	if wantIapEnabled {
		if !present || val != true {
			t.Fatalf("marshaled JSON iapEnabled = (%v, present=%v), want (true, present=true); raw=%s", val, present, string(raw))
		}
	} else if present {
		t.Fatalf("marshaled JSON unexpectedly contained iapEnabled=%v when false; raw=%s", val, string(raw))
	}
}

func TestServicesV2IapEnabledCRUDAndUpdateMask(t *testing.T) {
	ctx := context.Background()
	svc := setupTestServicesV2()

	parent := "projects/test-project/locations/us-central1"
	fqn := parent + "/services/test-iap-svc"

	// 1. Create with IapEnabled = true.
	if _, err := svc.CreateService(ctx, &pb.CreateServiceRequest{
		Parent:    parent,
		ServiceId: "test-iap-svc",
		Service: &pb.Service{
			Description: "initial",
			IapEnabled:  true,
		},
	}); err != nil {
		t.Fatalf("CreateService failed: %v", err)
	}

	got, err := svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after Create failed: %v", err)
	}
	if !got.GetIapEnabled() {
		t.Fatalf("GetService after Create: IapEnabled = false, want true")
	}
	assertServiceIapJSON(t, got, true)

	// 2. Empty updateMask preserving IapEnabled = true while updating Description.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "updated-keep-iap",
			IapEnabled:  true,
		},
	}); err != nil {
		t.Fatalf("UpdateService (empty mask, preserve true) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after preserve update failed: %v", err)
	}
	if !got.GetIapEnabled() || got.GetDescription() != "updated-keep-iap" {
		t.Fatalf("after preserve update: IapEnabled=%v Description=%q, want true / %q", got.GetIapEnabled(), got.GetDescription(), "updated-keep-iap")
	}
	assertServiceIapJSON(t, got, true)

	// 3. Empty updateMask toggling IapEnabled true -> false (full-replace semantics).
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "updated-disable-iap",
			IapEnabled:  false,
		},
	}); err != nil {
		t.Fatalf("UpdateService (empty mask, true -> false) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after disable update failed: %v", err)
	}
	if got.GetIapEnabled() {
		t.Fatalf("after empty-mask disable update: IapEnabled = true, want false")
	}
	assertServiceIapJSON(t, got, false)

	// 4. Empty updateMask toggling IapEnabled false -> true.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:       fqn,
			IapEnabled: true,
		},
	}); err != nil {
		t.Fatalf("UpdateService (empty mask, false -> true) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after re-enable update failed: %v", err)
	}
	if !got.GetIapEnabled() {
		t.Fatalf("after empty-mask re-enable update: IapEnabled = false, want true")
	}

	// 5. Explicit updateMask with unrelated field ("description") must preserve IapEnabled = true.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "mask-desc-only",
			IapEnabled:  false,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"description"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (mask=[description]) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after mask=[description] failed: %v", err)
	}
	if !got.GetIapEnabled() {
		t.Fatalf("after mask=[description]: IapEnabled was clobbered to false, want true")
	}
	if got.GetDescription() != "mask-desc-only" {
		t.Fatalf("after mask=[description]: Description = %q, want %q", got.GetDescription(), "mask-desc-only")
	}

	// 6. Explicit updateMask with snake_case "iap_enabled" toggling true -> false.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:       fqn,
			IapEnabled: false,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"iap_enabled"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (mask=[iap_enabled], false) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after mask=[iap_enabled] failed: %v", err)
	}
	if got.GetIapEnabled() {
		t.Fatalf("after mask=[iap_enabled] false: IapEnabled = true, want false")
	}
	assertServiceIapJSON(t, got, false)

	// 7. Explicit updateMask with camelCase "iapEnabled" toggling false -> true.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:       fqn,
			IapEnabled: true,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"iapEnabled"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (mask=[iapEnabled], true) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after mask=[iapEnabled] failed: %v", err)
	}
	if !got.GetIapEnabled() {
		t.Fatalf("after mask=[iapEnabled] true: IapEnabled = false, want true")
	}
	assertServiceIapJSON(t, got, true)

	// 8. HTTP PATCH without updateMask query param where grpc-gateway synthesizes UpdateMask
	// from present body fields (omitting iap_enabled): must still reset IapEnabled to false.
	httpNoMaskCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(httpmux.MetadataKeyHttpRequestQuery, "alt=json"))
	if _, err := svc.UpdateService(httpNoMaskCtx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "http-full-replace-disable",
			IapEnabled:  false,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"description"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (HTTP no updateMask query, synthetic mask) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after HTTP full-replace disable failed: %v", err)
	}
	if got.GetIapEnabled() {
		t.Fatalf("after HTTP full-replace without updateMask query: IapEnabled = true, want false")
	}
	assertServiceIapJSON(t, got, false)

	// 9. Re-enable, then HTTP PATCH with explicit updateMask=description query param:
	// must preserve IapEnabled = true.
	if _, err := svc.UpdateService(httpNoMaskCtx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:       fqn,
			IapEnabled: true,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"iap_enabled"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (HTTP re-enable) failed: %v", err)
	}
	httpExplicitMaskCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(httpmux.MetadataKeyHttpRequestQuery, "alt=json&updateMask=description"))
	if _, err := svc.UpdateService(httpExplicitMaskCtx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "http-explicit-mask-desc",
			IapEnabled:  false,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"description"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (HTTP explicit updateMask=description) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after HTTP explicit updateMask=description failed: %v", err)
	}
	if !got.GetIapEnabled() || got.GetDescription() != "http-explicit-mask-desc" {
		t.Fatalf("after HTTP explicit updateMask=description: IapEnabled=%v Description=%q, want true / %q", got.GetIapEnabled(), got.GetDescription(), "http-explicit-mask-desc")
	}
}

func TestServicesV2UpdateServiceHTTPQueryMaskEdgeCases(t *testing.T) {
	const (
		parent = "projects/test-project/locations/us-central1"
		svcID  = "test-query-edge-svc"
		fqn    = parent + "/services/" + svcID
	)

	tests := []struct {
		name            string
		rawQuery        string
		maskPaths       []string
		reqDescription  string
		reqIapEnabled   bool
		wantErrCode     codes.Code
		wantIapEnabled  bool
		wantDescription string
	}{
		{
			name:            "empty_http_query_full_replace",
			rawQuery:        "",
			maskPaths:       []string{"description"},
			reqDescription:  "updated-empty-query",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "updated-empty-query",
		},
		{
			name:            "unrelated_http_query_full_replace",
			rawQuery:        "alt=json",
			maskPaths:       []string{"description"},
			reqDescription:  "updated-unrelated-query",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "updated-unrelated-query",
		},
		{
			name:            "empty_updateMask_param_full_replace_no_panic",
			rawQuery:        "updateMask=",
			maskPaths:       []string{""},
			reqDescription:  "updated-empty-mask-param",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "updated-empty-mask-param",
		},
		{
			name:            "empty_snake_case_update_mask_param_full_replace_no_panic",
			rawQuery:        "alt=json&update_mask=",
			maskPaths:       []string{""},
			reqDescription:  "updated-empty-snake-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "updated-empty-snake-mask",
		},
		{
			name:            "comma_whitespace_only_updateMask_full_replace_no_panic",
			rawQuery:        "updateMask=,%20,",
			maskPaths:       []string{""},
			reqDescription:  "updated-comma-only-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "updated-comma-only-mask",
		},
		{
			name:            "snake_case_update_mask_iap_enabled",
			rawQuery:        "alt=json&update_mask=iap_enabled",
			maskPaths:       []string{"iap_enabled"},
			reqDescription:  "ignored-by-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "initial",
		},
		{
			name:            "multi_value_updateMask_with_leading_empty",
			rawQuery:        "updateMask=&updateMask=iap_enabled",
			maskPaths:       []string{"iap_enabled"},
			reqDescription:  "ignored-by-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "initial",
		},
		{
			name:            "dot_notation_updateMask_paths",
			rawQuery:        "updateMask.paths=iap_enabled",
			maskPaths:       []string{"iap_enabled"},
			reqDescription:  "ignored-by-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "initial",
		},
		{
			name:            "dot_notation_update_mask_paths",
			rawQuery:        "update_mask.paths=iap_enabled",
			maskPaths:       []string{"iap_enabled"},
			reqDescription:  "ignored-by-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "initial",
		},
		{
			name:            "multi_value_updateMask_paths_with_leading_empty",
			rawQuery:        "updateMask.paths=&updateMask.paths=iap_enabled",
			maskPaths:       []string{"iap_enabled"},
			reqDescription:  "ignored-by-mask",
			reqIapEnabled:   false,
			wantIapEnabled:  false,
			wantDescription: "initial",
		},
		{
			name:            "malformed_query_returns_invalid_argument",
			rawQuery:        "%ZZ",
			maskPaths:       []string{"description"},
			reqDescription:  "must-not-apply",
			reqIapEnabled:   false,
			wantErrCode:     codes.InvalidArgument,
			wantIapEnabled:  true,
			wantDescription: "initial",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc := setupTestServicesV2()

			if _, err := svc.CreateService(ctx, &pb.CreateServiceRequest{
				Parent:    parent,
				ServiceId: svcID,
				Service: &pb.Service{
					Description: "initial",
					IapEnabled:  true,
				},
			}); err != nil {
				t.Fatalf("CreateService failed: %v", err)
			}

			httpCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(httpmux.MetadataKeyHttpRequestQuery, tc.rawQuery))
			_, err := svc.UpdateService(httpCtx, &pb.UpdateServiceRequest{
				Service: &pb.Service{
					Name:        fqn,
					Description: tc.reqDescription,
					IapEnabled:  tc.reqIapEnabled,
				},
				UpdateMask: &fieldmaskpb.FieldMask{
					Paths: tc.maskPaths,
				},
			})
			if tc.wantErrCode != codes.OK {
				if err == nil {
					t.Fatalf("UpdateService(%q) = nil, want error code %v", tc.rawQuery, tc.wantErrCode)
				}
				if gotCode := status.Code(err); gotCode != tc.wantErrCode {
					t.Fatalf("UpdateService(%q) error code = %v (%v), want %v", tc.rawQuery, gotCode, err, tc.wantErrCode)
				}
			} else if err != nil {
				t.Fatalf("UpdateService(%q) failed: %v", tc.rawQuery, err)
			}

			got, err := svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
			if err != nil {
				t.Fatalf("GetService failed: %v", err)
			}
			if got.GetIapEnabled() != tc.wantIapEnabled {
				t.Fatalf("IapEnabled = %v, want %v", got.GetIapEnabled(), tc.wantIapEnabled)
			}
			if got.GetDescription() != tc.wantDescription {
				t.Fatalf("Description = %q, want %q", got.GetDescription(), tc.wantDescription)
			}
			assertServiceIapJSON(t, got, tc.wantIapEnabled)
		})
	}
}

func TestServicesV2UpdateServiceTemplateMaskRollover(t *testing.T) {
	ctx := context.Background()
	svc := setupTestServicesV2()

	const (
		parent = "projects/test-project/locations/us-central1"
		svcID  = "test-template-mask-svc"
		fqn    = parent + "/services/" + svcID
	)

	// 1. Baseline create: Generation=1, rev1=00001-abc.
	if _, err := svc.CreateService(ctx, &pb.CreateServiceRequest{
		Parent:    parent,
		ServiceId: svcID,
		Service: &pb.Service{
			Description: "initial",
			IapEnabled:  true,
		},
	}); err != nil {
		t.Fatalf("CreateService failed: %v", err)
	}
	got, err := svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after Create failed: %v", err)
	}
	rev1ID := svcID + "-00001-abc"
	rev1 := fqn + "/revisions/" + rev1ID
	if got.GetGeneration() != 1 || got.GetObservedGeneration() != 1 {
		t.Fatalf("after Create: Generation=%d ObservedGeneration=%d, want 1/1", got.GetGeneration(), got.GetObservedGeneration())
	}
	if got.GetLatestCreatedRevision() != rev1 || got.GetLatestReadyRevision() != rev1 {
		t.Fatalf("after Create: LatestCreatedRevision=%q LatestReadyRevision=%q, want %q", got.GetLatestCreatedRevision(), got.GetLatestReadyRevision(), rev1)
	}
	if len(got.GetTrafficStatuses()) != 1 || got.GetTrafficStatuses()[0].GetRevision() != rev1ID {
		t.Fatalf("after Create: TrafficStatuses=%+v, want single revision %q", got.GetTrafficStatuses(), rev1ID)
	}

	// 2. Non-template explicit mask: Generation increments to 2, revision stays rev1.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "desc-only",
			IapEnabled:  false,
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"description"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (mask=[description]) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after desc update failed: %v", err)
	}
	if got.GetGeneration() != 2 || got.GetObservedGeneration() != 2 {
		t.Fatalf("after desc update: Generation=%d ObservedGeneration=%d, want 2/2", got.GetGeneration(), got.GetObservedGeneration())
	}
	if got.GetLatestCreatedRevision() != rev1 || got.GetLatestReadyRevision() != rev1 {
		t.Fatalf("after desc update: revision rolled over unexpectedly: created=%q ready=%q, want %q", got.GetLatestCreatedRevision(), got.GetLatestReadyRevision(), rev1)
	}
	if got.GetDescription() != "desc-only" || !got.GetIapEnabled() {
		t.Fatalf("after desc update: Description=%q IapEnabled=%v, want %q/true", got.GetDescription(), got.GetIapEnabled(), "desc-only")
	}

	// 3. Nested template.* explicit mask (nil -> 5): mutates obj.Template in place.
	// Requires proto.CloneOf(obj.Template) so templateChanged detects the diff and rolls over to rev3.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:        fqn,
			Description: "ignored-by-template-mask",
			IapEnabled:  false,
			Template: &pb.RevisionTemplate{
				Scaling: &pb.RevisionScaling{
					MaxInstanceCount: 5,
				},
			},
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"template.scaling.max_instance_count"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (mask=[template.scaling.max_instance_count], 5) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after nested template mask (5) failed: %v", err)
	}
	rev3ID := svcID + "-00003-abc"
	rev3 := fqn + "/revisions/" + rev3ID
	if got.GetGeneration() != 3 || got.GetObservedGeneration() != 3 {
		t.Fatalf("after nested template mask (5): Generation=%d ObservedGeneration=%d, want 3/3", got.GetGeneration(), got.GetObservedGeneration())
	}
	if got.GetTemplate().GetScaling().GetMaxInstanceCount() != 5 {
		t.Fatalf("after nested template mask (5): MaxInstanceCount=%d, want 5", got.GetTemplate().GetScaling().GetMaxInstanceCount())
	}
	if got.GetLatestCreatedRevision() != rev3 || got.GetLatestReadyRevision() != rev3 {
		t.Fatalf("after nested template mask (5): LatestCreatedRevision=%q LatestReadyRevision=%q, want %q", got.GetLatestCreatedRevision(), got.GetLatestReadyRevision(), rev3)
	}
	if len(got.GetTrafficStatuses()) != 1 || got.GetTrafficStatuses()[0].GetRevision() != rev3ID {
		t.Fatalf("after nested template mask (5): TrafficStatuses=%+v, want single revision %q", got.GetTrafficStatuses(), rev3ID)
	}
	if got.GetDescription() != "desc-only" || !got.GetIapEnabled() {
		t.Fatalf("after nested template mask (5): Description=%q IapEnabled=%v, want %q/true", got.GetDescription(), got.GetIapEnabled(), "desc-only")
	}

	// 4. Nested template.* explicit HTTP mask mutating already-allocated child message (5 -> 10):
	// proves deep clone covers nested sub-messages and rolls over to rev4.
	httpTemplateMaskCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(httpmux.MetadataKeyHttpRequestQuery, "alt=json&updateMask=template.scaling.max_instance_count"))
	if _, err := svc.UpdateService(httpTemplateMaskCtx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name:       fqn,
			IapEnabled: false,
			Template: &pb.RevisionTemplate{
				Scaling: &pb.RevisionScaling{
					MaxInstanceCount: 10,
				},
			},
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"template.scaling.max_instance_count"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (HTTP mask=[template.scaling.max_instance_count], 10) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after nested template mask (10) failed: %v", err)
	}
	rev4ID := svcID + "-00004-abc"
	rev4 := fqn + "/revisions/" + rev4ID
	if got.GetGeneration() != 4 || got.GetObservedGeneration() != 4 {
		t.Fatalf("after nested template mask (10): Generation=%d ObservedGeneration=%d, want 4/4", got.GetGeneration(), got.GetObservedGeneration())
	}
	if got.GetTemplate().GetScaling().GetMaxInstanceCount() != 10 {
		t.Fatalf("after nested template mask (10): MaxInstanceCount=%d, want 10", got.GetTemplate().GetScaling().GetMaxInstanceCount())
	}
	if got.GetLatestCreatedRevision() != rev4 || got.GetLatestReadyRevision() != rev4 {
		t.Fatalf("after nested template mask (10): LatestCreatedRevision=%q LatestReadyRevision=%q, want %q", got.GetLatestCreatedRevision(), got.GetLatestReadyRevision(), rev4)
	}
	if len(got.GetTrafficStatuses()) != 1 || got.GetTrafficStatuses()[0].GetRevision() != rev4ID {
		t.Fatalf("after nested template mask (10): TrafficStatuses=%+v, want single revision %q", got.GetTrafficStatuses(), rev4ID)
	}
	if !got.GetIapEnabled() {
		t.Fatalf("after nested template mask (10): IapEnabled=false, want true")
	}

	// 5. No-op nested template.* mask (10 -> 10): Generation increments to 5, revision stays rev4.
	if _, err := svc.UpdateService(ctx, &pb.UpdateServiceRequest{
		Service: &pb.Service{
			Name: fqn,
			Template: &pb.RevisionTemplate{
				Scaling: &pb.RevisionScaling{
					MaxInstanceCount: 10,
				},
			},
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"template.scaling.max_instance_count"},
		},
	}); err != nil {
		t.Fatalf("UpdateService (no-op nested template mask) failed: %v", err)
	}
	got, err = svc.GetService(ctx, &pb.GetServiceRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetService after no-op nested template mask failed: %v", err)
	}
	if got.GetGeneration() != 5 || got.GetObservedGeneration() != 5 {
		t.Fatalf("after no-op nested template mask: Generation=%d ObservedGeneration=%d, want 5/5", got.GetGeneration(), got.GetObservedGeneration())
	}
	if got.GetLatestCreatedRevision() != rev4 || got.GetLatestReadyRevision() != rev4 {
		t.Fatalf("after no-op nested template mask: revision rolled over unexpectedly: created=%q ready=%q, want %q", got.GetLatestCreatedRevision(), got.GetLatestReadyRevision(), rev4)
	}
}
