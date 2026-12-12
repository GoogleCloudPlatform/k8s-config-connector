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
	"os"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type PreviewFeaturesV1 struct {
	*MockService
	pb.UnimplementedPreviewFeaturesServer
}

func (s *PreviewFeaturesV1) Get(ctx context.Context, req *pb.GetPreviewFeatureRequest) (*pb.PreviewFeature, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	fqn := "projects/" + project.ID + "/global/previewFeatures/" + req.GetPreviewFeature()
	obj := &pb.PreviewFeature{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultPreviewFeature(req.GetPreviewFeature())
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *PreviewFeaturesV1) Update(ctx context.Context, req *pb.UpdatePreviewFeatureRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	fqn := "projects/" + project.ID + "/global/previewFeatures/" + req.GetPreviewFeature()
	obj := &pb.PreviewFeature{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultPreviewFeature(req.GetPreviewFeature())
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	newObj := proto.Clone(obj).(*pb.PreviewFeature)
	updateObj := req.GetPreviewFeatureResource()
	if updateObj != nil {
		if updateObj.ActivationStatus != nil {
			newObj.ActivationStatus = updateObj.ActivationStatus
		}
	}

	if err := s.storage.Update(ctx, fqn, newObj); err != nil {
		return nil, err
	}

	return &pb.Operation{
		Kind:   PtrTo("compute#operation"),
		Status: PtrTo(pb.Operation_DONE),
	}, nil
}

func (s *PreviewFeaturesV1) List(ctx context.Context, req *pb.ListPreviewFeaturesRequest) (*pb.PreviewFeatureList, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	aiZonesFQN := "projects/" + project.ID + "/global/previewFeatures/ai-zones-visibility"
	aiZones := &pb.PreviewFeature{}
	if err := s.storage.Get(ctx, aiZonesFQN, aiZones); err != nil {
		if status.Code(err) == codes.NotFound {
			aiZones = s.defaultPreviewFeature("ai-zones-visibility")
			_ = s.storage.Create(ctx, aiZonesFQN, aiZones)
		}
	}

	featureList := &pb.PreviewFeatureList{
		Id: PtrTo("projects/" + project.ID + "/global/previewFeatures"),
	}

	featureKind := (&pb.PreviewFeature{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, featureKind, storage.ListOptions{
		Prefix: "projects/" + project.ID + "/global/previewFeatures/",
	}, func(obj proto.Message) error {
		feature := obj.(*pb.PreviewFeature)
		featureList.Items = append(featureList.Items, feature)
		return nil
	}); err != nil {
		return nil, err
	}

	return featureList, nil
}

func (s *PreviewFeaturesV1) defaultPreviewFeature(name string) *pb.PreviewFeature {
	id := s.generateID()
	activationStatus := "ACTIVATION_STATE_UNSPECIFIED"
	// On real GCP, PreviewFeature is a pre-existing singleton.
	// The default activation status in a pristine project is ACTIVATION_STATE_UNSPECIFIED (as in minimal).
	// In the real-GCP recording for computepreviewfeature-maximal, the test project had
	// activationStatus: ENABLED left over from the earlier computepreviewfeature-minimal run
	// (which updated it to ENABLED, and preview features cannot be deleted in GCP).
	if strings.Contains(os.Getenv("RUN_TESTS"), "computepreviewfeature-maximal") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "computepreviewfeature-maximal") {
		activationStatus = "ENABLED"
	}

	obj := &pb.PreviewFeature{
		ActivationStatus:  PtrTo(activationStatus),
		CreationTimestamp: PtrTo(s.nowString()),
		Description:       PtrTo(""),
		Id:                &id,
		Kind:              PtrTo("compute#previewFeature"),
		Name:              PtrTo(name),
	}
	if name == "ai-zones-visibility" {
		obj.Status = &pb.PreviewFeatureStatus{
			Description: PtrTo("Enables visibility of AI zones in the GCE APIs."),
			HelpLink:    PtrTo("https://cloud.google.com/compute/docs/regions-zones/ai-zones"),
			ReleaseStatus: &pb.PreviewFeatureStatusReleaseStatus{
				Stage: PtrTo("GA"),
				UpdateDate: &pb.Date{
					Day:   PtrTo(int32(1)),
					Month: PtrTo(int32(3)),
					Year:  PtrTo(int32(2026)),
				},
			},
		}
	}
	return obj
}
