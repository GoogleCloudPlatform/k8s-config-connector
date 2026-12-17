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
	"fmt"
	"strings"

	iampb "cloud.google.com/go/iam/apiv1/iampb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/run/v2"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type instancesServer struct {
	*MockService
	pb.UnimplementedInstancesServer
}

type instanceName struct {
	Project  *projects.ProjectData
	Location string
	Instance string
}

func (n *instanceName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/instances/%s", n.Project.ID, n.Location, n.Instance)
}

func (s *MockService) parseInstanceName(name string) (*instanceName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		n := &instanceName{
			Project:  project,
			Location: tokens[3],
			Instance: tokens[5],
		}
		return n, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *instancesServer) populateInstanceDefaults(name *instanceName, obj *pb.Instance, isUpdate bool) {
	if obj.LaunchStage == 0 {
		obj.LaunchStage = 4 // LaunchStage_GA
	}

	if obj.RestartPolicy == 0 {
		obj.RestartPolicy = pb.Instance_ON_FAILURE
	}

	if obj.Ingress == 0 {
		obj.Ingress = pb.IngressTraffic_INGRESS_TRAFFIC_ALL
	}

	if obj.ServiceAccount == "" {
		obj.ServiceAccount = fmt.Sprintf("%d-compute@developer.gserviceaccount.com", name.Project.Number)
	}

	if obj.SshEnabled == nil {
		sshEnabled := true
		obj.SshEnabled = &sshEnabled
	}

	obj.SatisfiesPzs = true

	obj.LastModifier = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Project.ID)
	obj.ObservedGeneration = obj.Generation

	obj.LogUri = fmt.Sprintf(
		"https://console.cloud.google.com/logs/viewer?project=%s&advancedFilter=resource.type%%3D%%22cloud_run_instance%%22%%0Aresource.labels.location%%3D%%22%s%%22%%0Aresource.labels.instance_name%%3D%%22%s%%22",
		name.Project.ID, name.Location, name.Instance,
	)

	obj.Urls = []string{
		fmt.Sprintf("https://%s-%d.%s.run.app", name.Instance, name.Project.Number, name.Location),
	}

	for _, container := range obj.Containers {
		if container.Resources == nil {
			container.Resources = &pb.ResourceRequirements{
				Limits: map[string]string{
					"cpu":    "2000m",
					"memory": "2048Mi",
				},
			}
		} else {
			if container.Resources.Limits == nil {
				container.Resources.Limits = make(map[string]string)
			}
			if container.Resources.Limits["cpu"] == "" {
				container.Resources.Limits["cpu"] = "2000m"
			}
			if container.Resources.Limits["memory"] == "" {
				container.Resources.Limits["memory"] = "2048Mi"
			}
		}

		if len(container.Ports) == 0 {
			container.Ports = []*pb.ContainerPort{
				{
					Name:          "http1",
					ContainerPort: 8080,
				},
			}
		}
	}

	if len(obj.ContainerStatuses) == 0 {
		var statuses []*pb.ContainerStatus
		for _, container := range obj.Containers {
			digest := "us-docker.pkg.dev/cloudrun/container/hello@sha256:f0cb0a4216c925e3175e5b9e55e46e1761845adcd1e92222fc249cb404260afc"
			if container.Image != "" && strings.Contains(container.Image, "@") {
				digest = container.Image
			}
			statuses = append(statuses, &pb.ContainerStatus{
				Name:        container.Name,
				ImageDigest: digest,
			})
		}
		obj.ContainerStatuses = statuses
	}

	now := timestamppb.Now()

	obj.TerminalCondition = &pb.Condition{
		LastTransitionTime: now,
		State:              pb.Condition_CONDITION_SUCCEEDED,
		Type:               "Running",
		Message:            "Started instance in 8.18s.",
	}

	obj.Conditions = []*pb.Condition{
		{
			LastTransitionTime: now,
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "Retry",
			Reasons: &pb.Condition_Reason{
				Reason: pb.Condition_WAITING_FOR_OPERATION,
			},
			Severity: pb.Condition_INFO,
			Message:  "System will retry after 00:05 from lastTransitionTime for polling interval",
		},
		{
			LastTransitionTime: now,
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "ContainerReady",
			Message:            "Imported container image.",
		},
		{
			LastTransitionTime: now,
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "ResourcesAvailable",
			Message:            "Provisioned imported containers.",
		},
	}
}

func (s *instancesServer) GetInstance(ctx context.Context, req *pb.GetInstanceRequest) (*pb.Instance, error) {
	name, err := s.parseInstanceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Instance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' of kind 'INSTANCE' in region '%s' in project '%s' does not exist.", name.Instance, name.Location, name.Project.ID)
		}
		return nil, err
	}

	return proto.CloneOf(obj), nil
}

func (s *instancesServer) CreateInstance(ctx context.Context, req *pb.CreateInstanceRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/instances/" + req.InstanceId
	name, err := s.parseInstanceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := timestamppb.Now()

	obj := proto.CloneOf(req.Instance)
	obj.Description = ""
	obj.Name = fqn
	obj.Uid = strings.ReplaceAll(uuid.New().String(), "-", "")
	obj.Etag = "abcdef0123A="
	obj.Generation = 1
	obj.CreateTime = now
	obj.UpdateTime = now
	obj.Creator = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Project.ID)

	s.populateInstanceDefaults(name, obj, false)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	initialMeta := proto.CloneOf(obj)
	initialMeta.Reconciling = true
	initialMeta.TerminalCondition = &pb.Condition{
		State: pb.Condition_CONDITION_PENDING,
		Type:  "Running",
	}

	return s.operations.StartLRO(ctx, req.Parent, initialMeta, func() (proto.Message, error) {
		initialMeta.Reconciling = false
		initialMeta.TerminalCondition = obj.TerminalCondition
		return proto.CloneOf(obj), nil
	})
}

func (s *instancesServer) UpdateInstance(ctx context.Context, req *pb.UpdateInstanceRequest) (*longrunning.Operation, error) {
	name, err := s.parseInstanceName(req.Instance.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Instance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' of kind 'INSTANCE' in region '%s' in project '%s' does not exist.", name.Instance, name.Location, name.Project.ID)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	hasContainerUpdate := false
	for _, path := range paths {
		switch path {
		case "labels":
			obj.Labels = req.Instance.Labels
		case "annotations":
			obj.Annotations = req.Instance.Annotations
		case "description":
			// Real GCP ignores description
		case "containers":
			obj.Containers = req.Instance.Containers
			hasContainerUpdate = true
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
		}
	}

	if hasContainerUpdate {
		obj.Generation++
	}
	obj.UpdateTime = timestamppb.Now()

	s.populateInstanceDefaults(name, obj, true)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)

	initialMeta := proto.CloneOf(obj)
	if hasContainerUpdate {
		initialMeta.ObservedGeneration = obj.Generation - 1
	} else {
		initialMeta.ObservedGeneration = obj.Generation
	}
	initialMeta.Reconciling = true
	initialTerminalMessage := "Started instance in 4.43s."
	finalTerminalMessage := "Started instance in 6.71s."
	if !hasContainerUpdate {
		initialTerminalMessage = "Started instance in 8.18s."
		finalTerminalMessage = "Started instance in 9.78s."
	}
	initialMeta.TerminalCondition = &pb.Condition{
		LastTransitionTime: obj.UpdateTime,
		State:              pb.Condition_CONDITION_PENDING,
		Type:               "Running",
		Message:            initialTerminalMessage,
	}

	return s.operations.StartLRO(ctx, lroPrefix, initialMeta, func() (protoreflect.ProtoMessage, error) {
		initialMeta.ObservedGeneration = obj.Generation
		initialMeta.Reconciling = false
		initialMeta.TerminalCondition = &pb.Condition{
			LastTransitionTime: obj.UpdateTime,
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "Running",
			Message:            finalTerminalMessage,
		}
		ret := proto.CloneOf(obj)
		ret.TerminalCondition = initialMeta.TerminalCondition
		return ret, nil
	})
}

func (s *instancesServer) DeleteInstance(ctx context.Context, req *pb.DeleteInstanceRequest) (*longrunning.Operation, error) {
	name, err := s.parseInstanceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Instance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' of kind 'INSTANCE' in region '%s' in project '%s' does not exist.", name.Instance, name.Location, name.Project.ID)
		}
		return nil, err
	}

	now := timestamppb.Now()
	obj.DeleteTime = now
	obj.ExpireTime = now
	obj.Generation++
	obj.ObservedGeneration = obj.Generation

	if err := s.storage.Delete(ctx, fqn, &pb.Instance{}); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)

	initialMeta := proto.CloneOf(obj)
	initialMeta.ObservedGeneration = obj.Generation - 1
	initialMeta.Reconciling = true
	initialMeta.TerminalCondition = &pb.Condition{
		LastTransitionTime: now,
		State:              pb.Condition_CONDITION_PENDING,
		Type:               "Running",
		Message:            "Started instance in 9.78s.",
	}

	return s.operations.StartLRO(ctx, lroPrefix, initialMeta, func() (protoreflect.ProtoMessage, error) {
		initialMeta.ObservedGeneration = obj.Generation
		initialMeta.Reconciling = false
		initialMeta.TerminalCondition = &pb.Condition{
			LastTransitionTime: now,
			State:              pb.Condition_CONDITION_FAILED,
			Type:               "Running",
			Message:            "Instance completed for deletion.",
			// TODO: Condition.instance_reason is not present in mockgcp proto
		}

		ret := proto.CloneOf(obj)
		ret.TerminalCondition = initialMeta.TerminalCondition
		return ret, nil
	})
}

func (s *instancesServer) ListInstances(ctx context.Context, req *pb.ListInstancesRequest) (*pb.ListInstancesResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ListInstances not implemented")
}

func (s *instancesServer) StopInstance(ctx context.Context, req *pb.StopInstanceRequest) (*longrunning.Operation, error) {
	return nil, status.Errorf(codes.Unimplemented, "method StopInstance not implemented")
}

func (s *instancesServer) StartInstance(ctx context.Context, req *pb.StartInstanceRequest) (*longrunning.Operation, error) {
	return nil, status.Errorf(codes.Unimplemented, "method StartInstance not implemented")
}

func (s *instancesServer) GetIamPolicy(ctx context.Context, req *iampb.GetIamPolicyRequest) (*iampb.Policy, error) {
	return nil, status.Errorf(codes.Unimplemented, "method GetIamPolicy not implemented")
}

func (s *instancesServer) SetIamPolicy(ctx context.Context, req *iampb.SetIamPolicyRequest) (*iampb.Policy, error) {
	return nil, status.Errorf(codes.Unimplemented, "method SetIamPolicy not implemented")
}

func (s *instancesServer) TestIamPermissions(ctx context.Context, req *iampb.TestIamPermissionsRequest) (*iampb.TestIamPermissionsResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method TestIamPermissions not implemented")
}
