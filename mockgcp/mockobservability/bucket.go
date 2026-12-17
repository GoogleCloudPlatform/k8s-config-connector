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

package mockobservability

import (
	"context"
	"strings"

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/observability/apiv1/observabilitypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type bucketName struct {
	Project  *projects.ProjectData
	Location string
	BucketID string
}

func (n *bucketName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/buckets/" + n.BucketID
}

func (n *bucketName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *observabilityServer) parseBucketName(name string) (*bucketName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "buckets" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &bucketName{
			Project:  project,
			Location: tokens[3],
			BucketID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/buckets/<bucketID>",
		name,
	)
}

func populateDefaultsForBucket(obj *pb.Bucket) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.UpdateTime == nil {
		obj.UpdateTime = timestamppb.Now()
	}
}

func (s *observabilityServer) GetBucket(ctx context.Context, req *pb.GetBucketRequest) (*pb.Bucket, error) {
	name, err := s.parseBucketName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Bucket{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// In GCP Observability, bucket '_Trace' is pre-created by default.
			if name.BucketID == "_Trace" {
				now := timestamppb.Now()
				obj = &pb.Bucket{
					Name:       fqn,
					CreateTime: now,
					UpdateTime: now,
				}
				return proto.Clone(obj).(*pb.Bucket), nil
			}
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.Bucket)
	populateDefaultsForBucket(res)
	return res, nil
}

func (s *observabilityServer) CreateBucket(ctx context.Context, req *pb.CreateBucketRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	bucketID := req.GetBucketId()
	if bucketID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "bucketId is required")
	}

	if req.GetBucket() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "bucket is required")
	}

	name := &bucketName{
		Project:  parent.Project,
		Location: parent.Location,
		BucketID: bucketID,
	}

	fqn := name.String()

	now := timestamppb.Now()
	obj := proto.Clone(req.GetBucket()).(*pb.Bucket)
	obj.Name = fqn
	obj.CreateTime = now
	obj.UpdateTime = now

	populateDefaultsForBucket(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "create",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(obj).(*pb.Bucket), nil
	})
}

func (s *observabilityServer) UpdateBucket(ctx context.Context, req *pb.UpdateBucketRequest) (*longrunningpb.Operation, error) {
	if req.GetBucket() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "bucket is required")
	}

	name, err := s.parseBucketName(req.GetBucket().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Bucket{}
	foundInStorage := true
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			foundInStorage = false
			// Bucket '_Trace' is pre-created by default.
			if name.BucketID == "_Trace" {
				now := timestamppb.Now()
				existing = &pb.Bucket{
					Name:       fqn,
					CreateTime: now,
					UpdateTime: now,
				}
			} else {
				return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
			}
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.Bucket)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated = proto.Clone(req.GetBucket()).(*pb.Bucket)
		updated.Name = fqn
		updated.CreateTime = existing.CreateTime
	} else {
		for _, path := range paths {
			switch path {
			case "description":
				updated.Description = req.GetBucket().GetDescription()
			case "display_name", "displayName":
				updated.DisplayName = req.GetBucket().GetDisplayName()
			case "cmek_settings", "cmekSettings":
				updated.CmekSettings = req.GetBucket().GetCmekSettings()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}

	updated.UpdateTime = timestamppb.Now()
	populateDefaultsForBucket(updated)

	if foundInStorage {
		if err := s.storage.Update(ctx, fqn, updated); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, updated); err != nil {
			return nil, err
		}
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "update",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(updated).(*pb.Bucket), nil
	})
}
