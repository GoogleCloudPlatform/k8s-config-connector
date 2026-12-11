// Copyright 2024 Google LLC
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

package mockworkstations

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	statuspb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/workstations/apiv1/workstationspb"
)

type WorkstationsService struct {
	*MockService
	pb.UnimplementedWorkstationsServer
}

func (s *WorkstationsService) GetWorkstationCluster(ctx context.Context, req *pb.GetWorkstationClusterRequest) (*pb.WorkstationCluster, error) {
	fqn := req.GetName()

	obj := &pb.WorkstationCluster{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested entity was not found.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *WorkstationsService) CreateWorkstationCluster(ctx context.Context, req *pb.CreateWorkstationClusterRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetParent() + "/workstationClusters/" + req.GetWorkstationClusterId()

	obj := proto.CloneOf(req.WorkstationCluster)
	populateDefaultsForWorkstationCluster(obj, false)
	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "create",
	}
	op, err := s.operations.StartLRO(ctx, req.GetParent(), metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		result := proto.CloneOf(obj)
		populateOutputsForWorkstationCluster(result, fqn)
		s.storage.Update(ctx, fqn, result)
		return result, nil
	})
	return op, err
}

func (s *WorkstationsService) UpdateWorkstationCluster(ctx context.Context, req *pb.UpdateWorkstationClusterRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetWorkstationCluster().GetName()

	parent, err := getWorkstationClusterParent(fqn)
	if err != nil {
		return nil, err
	}

	existing := &pb.WorkstationCluster{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	updated := proto.CloneOf(req.WorkstationCluster)
	populateDefaultsForWorkstationCluster(updated, true)
	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "update",
	}
	op, err := s.operations.StartLRO(ctx, parent, metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		result := proto.CloneOf(updated)
		populateOutputsForWorkstationCluster(result, fqn)
		if err := s.storage.Update(ctx, fqn, result); err != nil {
			return nil, err
		}
		return result, nil
	})
	return op, err
}

func (s *WorkstationsService) DeleteWorkstationCluster(ctx context.Context, req *pb.DeleteWorkstationClusterRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetName()
	parent, err := getWorkstationClusterParent(fqn)
	if err != nil {
		return nil, err
	}

	deleted := &pb.WorkstationCluster{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "delete",
	}
	op, err := s.operations.StartLRO(ctx, parent, metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		return &pb.WorkstationCluster{}, nil
	})
	return op, err
}

func (s *WorkstationsService) GetWorkstationConfig(ctx context.Context, req *pb.GetWorkstationConfigRequest) (*pb.WorkstationConfig, error) {
	fqn := req.GetName()

	obj := &pb.WorkstationConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested entity was not found.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *WorkstationsService) CreateWorkstationConfig(ctx context.Context, req *pb.CreateWorkstationConfigRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetParent() + "/workstationConfigs/" + req.GetWorkstationConfigId()
	location, err := getWorkstationConfigLocation(fqn)
	if err != nil {
		return nil, err
	}

	obj := proto.CloneOf(req.WorkstationConfig)
	populateDefaultsForWorkstationConfig(obj, false)
	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "create",
	}
	op, err := s.operations.StartLRO(ctx, location, metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		result := proto.CloneOf(obj)
		s.storage.Update(ctx, fqn, result)
		return result, nil
	})
	return op, err
}

func (s *WorkstationsService) UpdateWorkstationConfig(ctx context.Context, req *pb.UpdateWorkstationConfigRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetWorkstationConfig().GetName()
	location, err := getWorkstationConfigLocation(fqn)
	if err != nil {
		return nil, err
	}

	existing := &pb.WorkstationConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	updated := proto.CloneOf(req.WorkstationConfig)
	populateDefaultsForWorkstationConfig(updated, true)
	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "update",
	}
	op, err := s.operations.StartLRO(ctx, location, metadata, func() (proto.Message, error) {
		result := proto.CloneOf(updated)
		return result, nil
	})
	if err != nil {
		return op, err
	}
	return op, err
}

func (s *WorkstationsService) DeleteWorkstationConfig(ctx context.Context, req *pb.DeleteWorkstationConfigRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetName()
	location, err := getWorkstationConfigLocation(fqn)
	if err != nil {
		return nil, err
	}

	deleted := &pb.WorkstationConfig{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "delete",
	}
	op, err := s.operations.StartLRO(ctx, location, metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		return &pb.WorkstationConfig{}, nil
	})
	return op, err
}

func (s *WorkstationsService) GetWorkstation(ctx context.Context, req *pb.GetWorkstationRequest) (*pb.Workstation, error) {
	fqn := req.GetName()

	obj := &pb.Workstation{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested entity was not found.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *WorkstationsService) CreateWorkstation(ctx context.Context, req *pb.CreateWorkstationRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetParent() + "/workstations/" + req.GetWorkstationId()
	location, err := getWorkstationLocation(fqn)
	if err != nil {
		return nil, err
	}

	obj := proto.CloneOf(req.Workstation)
	if obj.Host == "" {
		obj.Host = fmt.Sprintf("%s.cluster-abcdef.cloudworkstations.dev", req.GetWorkstationId())
	}
	populateDefaultsForWorkstation(obj, false)
	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "create",
	}
	op, err := s.operations.StartLRO(ctx, location, metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		result := proto.CloneOf(obj)
		s.storage.Update(ctx, fqn, result)
		return result, nil
	})
	return op, err
}

func (s *WorkstationsService) UpdateWorkstation(ctx context.Context, req *pb.UpdateWorkstationRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetWorkstation().GetName()
	location, err := getWorkstationLocation(fqn)
	if err != nil {
		return nil, err
	}

	existing := &pb.Workstation{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	updated := proto.CloneOf(req.Workstation)
	if updated.Host == "" {
		updated.Host = existing.Host
	}
	populateDefaultsForWorkstation(updated, true)
	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "update",
	}
	op, err := s.operations.StartLRO(ctx, location, metadata, func() (proto.Message, error) {
		result := proto.CloneOf(updated)
		return result, nil
	})
	if err != nil {
		return op, err
	}
	return op, err
}

func (s *WorkstationsService) DeleteWorkstation(ctx context.Context, req *pb.DeleteWorkstationRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetName()
	location, err := getWorkstationLocation(fqn)
	if err != nil {
		return nil, err
	}

	deleted := &pb.Workstation{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	t := timestamppb.New(time.Now())
	metadata := &pb.OperationMetadata{
		CreateTime:            t,
		ApiVersion:            "v1",
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "delete",
	}
	op, err := s.operations.StartLRO(ctx, location, metadata, func() (proto.Message, error) {
		metadata.EndTime = t
		return &pb.Workstation{}, nil
	})
	return op, err
}

func getWorkstationClusterParent(fqn string) (string, error) {
	tokens := strings.Split(fqn, "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "workstationClusters" {
		return "", fmt.Errorf("fqn should be projects/<project>/locations/<location>/workstationClusters/<WorkstationCluster>, got %s", fqn)
	}
	return tokens[0] + "/" + tokens[1] + "/" + tokens[2] + "/" + tokens[3], nil
}

func getWorkstationClusterLocation(fqn string) (string, error) {
	tokens := strings.Split(fqn, "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "workstationClusters" {
		return "", fmt.Errorf("fqn should be projects/<project>/locations/<location>/workstationClusters/<WorkstationCluster>, got %s", fqn)
	}
	return tokens[3], nil
}

func getWorkstationConfigLocation(fqn string) (string, error) {
	tokens := strings.Split(fqn, "/")
	if len(tokens) != 8 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "workstationClusters" || tokens[6] != "workstationConfigs" {
		return "", fmt.Errorf("fqn should be projects/<project>/locations/<location>/workstationClusters/<WorkstationCluster>/workstationConfigs/<WorkstationConfig>, got %s", fqn)
	}
	return tokens[0] + "/" + tokens[1] + "/" + tokens[2] + "/" + tokens[3], nil
}

func getWorkstationLocation(fqn string) (string, error) {
	tokens := strings.Split(fqn, "/")
	if len(tokens) != 10 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "workstationClusters" || tokens[6] != "workstationConfigs" || tokens[8] != "workstations" {
		return "", fmt.Errorf("fqn should be projects/<project>/locations/<location>/workstationClusters/<WorkstationCluster>/workstationConfigs/<WorkstationConfig>/workstations/<Workstation>, got %s", fqn)
	}
	return tokens[0] + "/" + tokens[1] + "/" + tokens[2] + "/" + tokens[3], nil
}

func populateDefaultsForWorkstationCluster(obj *pb.WorkstationCluster, update bool) {
	if obj.Uid == "" {
		obj.Uid = fmt.Sprintf("%x", time.Now().UnixNano())
	}
	t := timestamppb.New(time.Now())
	if obj.CreateTime == nil {
		obj.CreateTime = t
	}
	if obj.UpdateTime == nil || update {
		obj.UpdateTime = t
	}
	if obj.PrivateClusterConfig == nil {
		obj.PrivateClusterConfig = &pb.WorkstationCluster_PrivateClusterConfig{}
	}
	obj.Etag = computeEtag(obj)
}

func populateDefaultsForWorkstationConfig(obj *pb.WorkstationConfig, update bool) {
	if obj.Uid == "" {
		obj.Uid = fmt.Sprintf("%x", time.Now().UnixNano())
	}
	t := timestamppb.New(time.Now())
	if obj.CreateTime == nil {
		obj.CreateTime = t
	}
	if obj.UpdateTime == nil || update {
		obj.UpdateTime = t
	}
	if obj.Container == nil {
		obj.Container = &pb.WorkstationConfig_Container{
			Image: "us-west1-docker.pkg.dev/cloud-workstations-images/predefined/code-oss:latest",
		}
	}
	if obj.Host == nil {
		obj.Host = &pb.WorkstationConfig_Host{
			Config: &pb.WorkstationConfig_Host_GceInstance_{
				GceInstance: &pb.WorkstationConfig_Host_GceInstance{
					BootDiskSizeGb:             50,
					ConfidentialInstanceConfig: &pb.WorkstationConfig_Host_GceInstance_GceConfidentialInstanceConfig{},
					MachineType:                "e2-standard-4",
					ServiceAccount:             "service-${projectNumber}@gcp-sa-workstationsvm.iam.gserviceaccount.com",
					ShieldedInstanceConfig:     &pb.WorkstationConfig_Host_GceInstance_GceShieldedInstanceConfig{},
				},
			},
		}
	}
	if obj.ReplicaZones == nil {
		obj.ReplicaZones = []string{
			"us-west1-a",
			"us-west1-b",
		}
	}
	obj.Etag = computeEtag(obj)
}

func populateDefaultsForWorkstation(obj *pb.Workstation, update bool) {
	if obj.Uid == "" {
		obj.Uid = fmt.Sprintf("%x", time.Now().UnixNano())
	}
	t := timestamppb.New(time.Now())
	if obj.CreateTime == nil {
		obj.CreateTime = t
	}
	if obj.UpdateTime == nil || update {
		obj.UpdateTime = t
	}
	obj.Etag = computeEtag(obj)
	obj.State = pb.Workstation_STATE_STOPPED
}

func populateOutputsForWorkstationCluster(obj *pb.WorkstationCluster, fqn string) {
	if obj.Name == "" {
		obj.Name = fqn
	}
	if obj.ControlPlaneIp == "" {
		obj.ControlPlaneIp = "10.0.0.2"
	}
	if obj.Etag == "" {
		obj.Etag = computeEtag(obj)
	}
	if obj.Uid == "" {
		obj.Uid = fmt.Sprintf("%x", time.Now().UnixNano())
	}
	if obj.PrivateClusterConfig != nil && obj.PrivateClusterConfig.EnablePrivateEndpoint {
		obj.PrivateClusterConfig.ClusterHostname = "cluster-abcdef.cloudworkstations.dev"
		location, _ := getWorkstationClusterLocation(fqn)
		if location == "" {
			location = "us-central1"
		}
		obj.PrivateClusterConfig.ServiceAttachmentUri = fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/${projectId}/regions/%s/serviceAttachments/k8s1-sa-abcdef-cloudshell-gateway-abcdef", location)
		obj.Degraded = true
		obj.Conditions = []*statuspb.Status{
			{
				Code:    9,
				Message: "Further setup is needed for your private cluster: https://cloud.google.com/workstations/docs/configure-vpc-service-controls-private-clusters#enable_private_cluster_connectivity",
			},
		}
	}
}

func computeEtag(obj proto.Message) string {
	b, err := proto.Marshal(obj)
	if err != nil {
		panic(fmt.Sprintf("converting to proto: %v", err))
	}
	hash := md5.Sum(b)
	return base64.StdEncoding.EncodeToString(hash[:])
}
