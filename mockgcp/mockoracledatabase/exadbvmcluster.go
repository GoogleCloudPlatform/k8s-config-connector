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

type exadbVmClusterName struct {
	Project          *projects.ProjectData
	Location         string
	ExadbVmClusterID string
}

func (n *exadbVmClusterName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/exadbVmClusters/" + n.ExadbVmClusterID
}

func (n *exadbVmClusterName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (n *exadbVmClusterName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseExadbVmClusterName(name string) (*exadbVmClusterName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "exadbVmClusters" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &exadbVmClusterName{
			Project:          project,
			Location:         tokens[3],
			ExadbVmClusterID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/exadbVmClusters/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseExadbVmClusterParent(parent string) (*exadbVmClusterName, error) {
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

		return &exadbVmClusterName{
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

func populateDefaultsForExadbVmCluster(obj *pb.ExadbVmCluster, id string, location string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = "entitlement-" + id
	}
	if obj.GcpOracleZone == "" {
		obj.GcpOracleZone = location + "-b-r2"
	}
	if obj.Properties == nil {
		obj.Properties = &pb.ExadbVmClusterProperties{}
	}
	if obj.Properties.LifecycleState == pb.ExadbVmClusterProperties_EXADB_VM_CLUSTER_LIFECYCLE_STATE_UNSPECIFIED {
		obj.Properties.LifecycleState = pb.ExadbVmClusterProperties_AVAILABLE
	}
	if obj.Properties.Hostname == "" {
		prefix := obj.Properties.HostnamePrefix
		if prefix == "" {
			prefix = "vm"
		}
		obj.Properties.Hostname = fmt.Sprintf("%s-%s.oracle.com", prefix, id)
	}
	if obj.Properties.OciUri == "" {
		obj.Properties.OciUri = fmt.Sprintf("https://cloud.oracle.com/db/exadb-vm-clusters/ocid1.exadbvmcluster.oc1..%s", id)
	}
	if obj.Properties.GiVersion == "" {
		obj.Properties.GiVersion = "23.4.0.0"
	}
	if obj.Properties.MemorySizeGb == 0 {
		totalEcpu := obj.Properties.EnabledEcpuCountPerNode * obj.Properties.NodeCount
		if totalEcpu > 0 {
			obj.Properties.MemorySizeGb = int32(float64(totalEcpu) * 2.75)
		} else {
			obj.Properties.MemorySizeGb = 44
		}
	}
}

func (s *oracleDatabaseServer) GetExadbVmCluster(ctx context.Context, req *pb.GetExadbVmClusterRequest) (*pb.ExadbVmCluster, error) {
	name, err := s.parseExadbVmClusterName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ExadbVmCluster{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.ExadbVmCluster)
	populateDefaultsForExadbVmCluster(res, name.ExadbVmClusterID, name.Location)
	return res, nil
}

func (s *oracleDatabaseServer) CreateExadbVmCluster(ctx context.Context, req *pb.CreateExadbVmClusterRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseExadbVmClusterParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetExadbVmClusterId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "exadbVmClusterId is required")
	}

	if req.GetExadbVmCluster() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "exadbVmCluster is required")
	}

	name := &exadbVmClusterName{
		Project:          parent.Project,
		Location:         parent.Location,
		ExadbVmClusterID: id,
	}

	fqn := name.String()

	existing := &pb.ExadbVmCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "resource %q already exists", fqn)
	}

	obj := proto.Clone(req.GetExadbVmCluster()).(*pb.ExadbVmCluster)
	obj.Name = fqn
	populateDefaultsForExadbVmCluster(obj, id, name.Location)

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
		return proto.Clone(obj).(*pb.ExadbVmCluster), nil
	})
}

func (s *oracleDatabaseServer) UpdateExadbVmCluster(ctx context.Context, req *pb.UpdateExadbVmClusterRequest) (*longrunningpb.Operation, error) {
	if req.GetExadbVmCluster() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "exadbVmCluster is required")
	}

	name, err := s.parseExadbVmClusterName(req.GetExadbVmCluster().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.ExadbVmCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.ExadbVmCluster)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated.Labels = req.GetExadbVmCluster().GetLabels()
		if req.GetExadbVmCluster().GetProperties() != nil {
			if updated.Properties == nil {
				updated.Properties = &pb.ExadbVmClusterProperties{}
			}
			updated.Properties.NodeCount = req.GetExadbVmCluster().GetProperties().GetNodeCount()
			totalEcpu := updated.Properties.EnabledEcpuCountPerNode * updated.Properties.NodeCount
			if totalEcpu > 0 {
				updated.Properties.MemorySizeGb = int32(float64(totalEcpu) * 2.75)
			}
		}
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetExadbVmCluster().GetLabels()
			case "display_name", "displayName":
				updated.DisplayName = req.GetExadbVmCluster().GetDisplayName()
			case "properties.node_count", "properties.nodeCount":
				if updated.Properties == nil {
					updated.Properties = &pb.ExadbVmClusterProperties{}
				}
				if req.GetExadbVmCluster().GetProperties() != nil {
					updated.Properties.NodeCount = req.GetExadbVmCluster().GetProperties().GetNodeCount()
					totalEcpu := updated.Properties.EnabledEcpuCountPerNode * updated.Properties.NodeCount
					if totalEcpu > 0 {
						updated.Properties.MemorySizeGb = int32(float64(totalEcpu) * 2.75)
					}
				}
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if updated.Labels == nil {
						updated.Labels = make(map[string]string)
					}
					if req.GetExadbVmCluster().GetLabels() != nil {
						updated.Labels[key] = req.GetExadbVmCluster().GetLabels()[key]
					} else {
						delete(updated.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
				}
			}
		}
	}

	populateDefaultsForExadbVmCluster(updated, name.ExadbVmClusterID, name.Location)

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
		return proto.Clone(updated).(*pb.ExadbVmCluster), nil
	})
}

func (s *oracleDatabaseServer) DeleteExadbVmCluster(ctx context.Context, req *pb.DeleteExadbVmClusterRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseExadbVmClusterName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.ExadbVmCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.ExadbVmCluster{}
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

func (s *oracleDatabaseServer) ListExadbVmClusters(ctx context.Context, req *pb.ListExadbVmClustersRequest) (*pb.ListExadbVmClustersResponse, error) {
	parent, err := s.parseExadbVmClusterParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListExadbVmClustersResponse{}
	findPrefix := parent.ParentString() + "/exadbVmClusters/"

	clusterKind := (&pb.ExadbVmCluster{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, clusterKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		cluster := obj.(*pb.ExadbVmCluster)
		response.ExadbVmClusters = append(response.ExadbVmClusters, cluster)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
