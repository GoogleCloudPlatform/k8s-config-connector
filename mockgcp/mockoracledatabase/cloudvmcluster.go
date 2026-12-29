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

type cloudVmClusterName struct {
	Project          *projects.ProjectData
	Location         string
	CloudVmClusterID string
}

func (n *cloudVmClusterName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/cloudVmClusters/" + n.CloudVmClusterID
}

func (n *cloudVmClusterName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (n *cloudVmClusterName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseCloudVmClusterName(name string) (*cloudVmClusterName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "cloudVmClusters" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &cloudVmClusterName{
			Project:          project,
			Location:         tokens[3],
			CloudVmClusterID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/cloudVmClusters/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseCloudVmClusterParent(parent string) (*cloudVmClusterName, error) {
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

		return &cloudVmClusterName{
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

func populateDefaultsForCloudVmCluster(obj *pb.CloudVmCluster, id string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.GcpOracleZone == "" {
		obj.GcpOracleZone = "us-east4-b-r1"
	}
	if obj.Properties == nil {
		obj.Properties = &pb.CloudVmClusterProperties{}
	}
	if obj.Properties.State == pb.CloudVmClusterProperties_STATE_UNSPECIFIED {
		obj.Properties.State = pb.CloudVmClusterProperties_AVAILABLE
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.cloudvmcluster.oc1..%s", id)
	}
	if obj.Properties.OciUrl == "" {
		obj.Properties.OciUrl = fmt.Sprintf("https://cloud.oracle.com/database/vmClusters/%s", obj.Properties.Ocid)
	}
	if obj.Properties.CompartmentId == "" {
		obj.Properties.CompartmentId = fmt.Sprintf("ocid1.compartment.oc1..%s", id)
	}
	if obj.Properties.Shape == "" {
		obj.Properties.Shape = "Exadata.X9M"
	}
	if obj.Properties.Hostname == "" {
		prefix := obj.Properties.HostnamePrefix
		if prefix == "" {
			prefix = "vm"
		}
		obj.Properties.Hostname = fmt.Sprintf("%s-%s", prefix, id)
	}
	if obj.Properties.Domain == "" {
		obj.Properties.Domain = "ocispdelegated.oraclevcn.com"
	}
	if obj.Properties.ScanDns == "" {
		obj.Properties.ScanDns = fmt.Sprintf("%s-scan.%s", obj.Properties.Hostname, obj.Properties.Domain)
	}
	if obj.IdentityConnector == nil {
		obj.IdentityConnector = &pb.IdentityConnector{}
	}
}

func (s *oracleDatabaseServer) GetCloudVmCluster(ctx context.Context, req *pb.GetCloudVmClusterRequest) (*pb.CloudVmCluster, error) {
	name, err := s.parseCloudVmClusterName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.CloudVmCluster{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.CloudVmCluster)
	populateDefaultsForCloudVmCluster(res, name.CloudVmClusterID)
	return res, nil
}

func (s *oracleDatabaseServer) CreateCloudVmCluster(ctx context.Context, req *pb.CreateCloudVmClusterRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseCloudVmClusterParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetCloudVmClusterId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "cloudVmClusterId is required")
	}

	if req.GetCloudVmCluster() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "cloudVmCluster is required")
	}

	name := &cloudVmClusterName{
		Project:          parent.Project,
		Location:         parent.Location,
		CloudVmClusterID: id,
	}

	fqn := name.String()

	existing := &pb.CloudVmCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "resource %q already exists", fqn)
	}

	obj := proto.Clone(req.GetCloudVmCluster()).(*pb.CloudVmCluster)
	obj.Name = fqn
	populateDefaultsForCloudVmCluster(obj, id)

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
		return proto.Clone(obj).(*pb.CloudVmCluster), nil
	})
}

func (s *oracleDatabaseServer) UpdateCloudVmCluster(ctx context.Context, req *pb.UpdateCloudVmClusterRequest) (*longrunningpb.Operation, error) {
	if req.GetCloudVmCluster() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "cloudVmCluster is required")
	}

	name, err := s.parseCloudVmClusterName(req.GetCloudVmCluster().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.CloudVmCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.CloudVmCluster)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated.Labels = req.GetCloudVmCluster().GetLabels()
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetCloudVmCluster().GetLabels()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}

	populateDefaultsForCloudVmCluster(updated, name.CloudVmClusterID)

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
		return proto.Clone(updated).(*pb.CloudVmCluster), nil
	})
}

func (s *oracleDatabaseServer) DeleteCloudVmCluster(ctx context.Context, req *pb.DeleteCloudVmClusterRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseCloudVmClusterName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.CloudVmCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.CloudVmCluster{}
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

func (s *oracleDatabaseServer) ListCloudVmClusters(ctx context.Context, req *pb.ListCloudVmClustersRequest) (*pb.ListCloudVmClustersResponse, error) {
	parent, err := s.parseCloudVmClusterParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := parent.ParentString() + "/cloudVmClusters/"

	response := &pb.ListCloudVmClustersResponse{}
	findKind := (&pb.CloudVmCluster{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.CloudVmCluster)
		populateDefaultsForCloudVmCluster(item, strings.TrimPrefix(item.GetName(), prefix))
		response.CloudVmClusters = append(response.CloudVmClusters, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
