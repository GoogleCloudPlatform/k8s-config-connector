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

package mockoracledatabase

import (
	"context"
	"fmt"
	"strings"

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type goldengateDeploymentName struct {
	Project                *projects.ProjectData
	Location               string
	GoldengateDeploymentID string
}

func (n *goldengateDeploymentName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/goldengateDeployments/" + n.GoldengateDeploymentID
}

func (n *goldengateDeploymentName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (n *goldengateDeploymentName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseGoldengateDeploymentName(name string) (*goldengateDeploymentName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "goldengateDeployments" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &goldengateDeploymentName{
			Project:                project,
			Location:               tokens[3],
			GoldengateDeploymentID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/goldengateDeployments/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseGoldengateDeploymentParent(parent string) (*goldengateDeploymentName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &goldengateDeploymentName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"parent %q is not valid. expected format is projects/<projectID>/locations/<location>",
		parent,
	)
}

func populateDefaultsForGoldengateDeployment(obj *pb.GoldengateDeployment, id, location string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = "entitlement-" + id
	}
	if obj.OciUrl == "" {
		obj.OciUrl = fmt.Sprintf("https://cloud.oracle.com/goldengate/deployments/ocid1.goldengatedeployment.oc1..%s", id)
	}
	if obj.Properties == nil {
		obj.Properties = &pb.GoldengateDeploymentProperties{}
	}
	if obj.Properties.LifecycleState == pb.GoldengateDeploymentProperties_GOLDENGATE_DEPLOYMENT_LIFECYCLE_STATE_UNSPECIFIED {
		obj.Properties.LifecycleState = pb.GoldengateDeploymentProperties_ACTIVE
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.goldengatedeployment.oc1..%s", id)
	}
	if obj.Properties.Fqdn == "" {
		obj.Properties.Fqdn = fmt.Sprintf("%s.goldengate.%s.oraclecloud.com", id, location)
	}
	if obj.Properties.DeploymentUrl == "" {
		obj.Properties.DeploymentUrl = fmt.Sprintf("https://%s.goldengate.%s.oraclecloud.com", id, location)
	}
	obj.Properties.Healthy = true
	if obj.Properties.UpdateTime == nil {
		obj.Properties.UpdateTime = timestamppb.Now()
	}
	if obj.Properties.OggData != nil {
		if obj.Properties.OggData.Certificate == "" {
			obj.Properties.OggData.Certificate = "mock-certificate"
		}
		if obj.Properties.OggData.CredentialStore == pb.GoldengateOggDeployment_CREDENTIAL_STORE_UNSPECIFIED {
			obj.Properties.OggData.CredentialStore = pb.GoldengateOggDeployment_GOLDENGATE
		}
	}
}

func (s *oracleDatabaseServer) GetGoldengateDeployment(ctx context.Context, req *pb.GetGoldengateDeploymentRequest) (*pb.GoldengateDeployment, error) {
	name, err := s.parseGoldengateDeploymentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.GoldengateDeployment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.GoldengateDeployment)
	populateDefaultsForGoldengateDeployment(res, name.GoldengateDeploymentID, name.Location)
	return res, nil
}

func (s *oracleDatabaseServer) CreateGoldengateDeployment(ctx context.Context, req *pb.CreateGoldengateDeploymentRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseGoldengateDeploymentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetGoldengateDeploymentId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "goldengateDeploymentId is required")
	}

	if req.GetGoldengateDeployment() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "goldengateDeployment is required")
	}

	name := &goldengateDeploymentName{
		Project:                parent.Project,
		Location:               parent.Location,
		GoldengateDeploymentID: id,
	}

	fqn := name.String()

	existing := &pb.GoldengateDeployment{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "resource %q already exists", fqn)
	}

	obj := proto.Clone(req.GetGoldengateDeployment()).(*pb.GoldengateDeployment)
	obj.Name = fqn
	populateDefaultsForGoldengateDeployment(obj, id, name.Location)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "create",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(obj).(*pb.GoldengateDeployment), nil
	})
}

func (s *oracleDatabaseServer) UpdateGoldengateDeployment(ctx context.Context, req *pb.UpdateGoldengateDeploymentRequest) (*longrunningpb.Operation, error) {
	if req.GetGoldengateDeployment() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "goldengateDeployment is required")
	}

	name, err := s.parseGoldengateDeploymentName(req.GetGoldengateDeployment().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.GoldengateDeployment{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.GoldengateDeployment)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated.Labels = req.GetGoldengateDeployment().GetLabels()
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetGoldengateDeployment().GetLabels()
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if updated.Labels == nil {
						updated.Labels = make(map[string]string)
					}
					if req.GetGoldengateDeployment().GetLabels() != nil {
						updated.Labels[key] = req.GetGoldengateDeployment().GetLabels()[key]
					} else {
						delete(updated.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
				}
			}
		}
	}

	if updated.Properties != nil {
		updated.Properties.UpdateTime = timestamppb.Now()
	}
	populateDefaultsForGoldengateDeployment(updated, name.GoldengateDeploymentID, name.Location)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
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
		return proto.Clone(updated).(*pb.GoldengateDeployment), nil
	})
}

func (s *oracleDatabaseServer) DeleteGoldengateDeployment(ctx context.Context, req *pb.DeleteGoldengateDeploymentRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseGoldengateDeploymentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.GoldengateDeployment{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.GoldengateDeployment{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "delete",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *oracleDatabaseServer) ListGoldengateDeployments(ctx context.Context, req *pb.ListGoldengateDeploymentsRequest) (*pb.ListGoldengateDeploymentsResponse, error) {
	parent, err := s.parseGoldengateDeploymentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListGoldengateDeploymentsResponse{}
	findPrefix := parent.ParentString() + "/goldengateDeployments/"

	kind := (&pb.GoldengateDeployment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.GoldengateDeployment)
		response.GoldengateDeployments = append(response.GoldengateDeployments, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
