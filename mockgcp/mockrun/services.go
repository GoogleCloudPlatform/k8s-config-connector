// Copyright 2025 Google LLC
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
	"net/url"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/run/v2"
	"github.com/golang/protobuf/ptypes/duration"
	"github.com/google/uuid"
	api "google.golang.org/genproto/googleapis/api"
	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type ServicesV2 struct {
	*MockService
	pb.UnimplementedServicesServer
}

func (s *ServicesV2) GetService(ctx context.Context, req *pb.GetServiceRequest) (*pb.Service, error) {
	name, err := s.parseServiceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Service{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ServicesV2) CreateService(ctx context.Context, req *pb.CreateServiceRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/services/" + req.ServiceId
	name, err := s.parseServiceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.Service)
	obj.Name = fqn
	obj.CreateTime = timestamppb.Now()
	obj.UpdateTime = timestamppb.Now()
	obj.Etag = fields.ComputeWeakEtag(obj)
	obj.Creator = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Project.ID)
	obj.LastModifier = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Project.ID)
	obj.Generation = 1

	if obj.Template == nil {
		obj.Template = &pb.RevisionTemplate{}
	}
	if obj.Template.Containers == nil {
		// Just a dummy default
		obj.Template.Containers = []*pb.Container{
			{
				Image: "gcr.io/google-samples/hello-app:1.0",
			},
		}
	}
	hasAnyPorts := false
	for _, c := range obj.Template.Containers {
		if len(c.Ports) > 0 {
			hasAnyPorts = true
			break
		}
	}
	for i, container := range obj.Template.Containers {
		isIngress := false
		if !hasAnyPorts && i == 0 {
			isIngress = true
			container.Ports = []*pb.ContainerPort{
				{
					ContainerPort: 8080,
					Name:          "http1",
				},
			}
		} else if len(container.Ports) > 0 {
			isIngress = true
			for _, port := range container.Ports {
				if port.Name == "" {
					port.Name = "http1"
				}
			}
		}

		hasGPU := false
		if container.Resources != nil && container.Resources.Limits != nil {
			if _, ok := container.Resources.Limits["nvidia.com/gpu"]; ok {
				hasGPU = true
			}
		}

		if container.Resources == nil {
			mem := "256Mi"
			if isIngress {
				mem = "512Mi"
			}
			container.Resources = &pb.ResourceRequirements{
				Limits: map[string]string{
					"cpu":    "1000m",
					"memory": mem,
				},
				CpuIdle: !hasGPU,
			}
		} else if !hasGPU {
			container.Resources.CpuIdle = true
		}

		if isIngress && container.StartupProbe == nil {
			container.StartupProbe = &pb.Probe{
				FailureThreshold: 1,
				PeriodSeconds:    240,
				TimeoutSeconds:   240,
				ProbeType: &pb.Probe_TcpSocket{
					TcpSocket: &pb.TCPSocketAction{
						Port: 8080,
					},
				},
			}
		}

		if liveness := container.LivenessProbe; liveness != nil {
			if httpGet := liveness.GetHttpGet(); httpGet != nil && httpGet.Port == 0 {
				httpGet.Port = 8080
			}
		}
		if startup := container.StartupProbe; startup != nil {
			if httpGet := startup.GetHttpGet(); httpGet != nil && httpGet.Port == 0 {
				httpGet.Port = 8080
			}
		}
	}
	if obj.Template.Timeout == nil {
		obj.Template.Timeout = &duration.Duration{Seconds: 300}
	}
	if obj.Template.ServiceAccount == "" {
		obj.Template.ServiceAccount = fmt.Sprintf("%d-compute@developer.gserviceaccount.com", name.Project.Number)
	}
	if obj.Template.EncryptionKey != "" && obj.Template.EncryptionKeyRevocationAction == 0 {
		obj.Template.EncryptionKeyRevocationAction = pb.EncryptionKeyRevocationAction_SHUTDOWN
	}
	if obj.Template.MaxInstanceRequestConcurrency == 0 {
		obj.Template.MaxInstanceRequestConcurrency = 80
	}

	if obj.TerminalCondition == nil {
		obj.TerminalCondition = &pb.Condition{
			LastTransitionTime: timestamppb.Now(),
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "Ready",
		}
	}
	obj.Conditions = []*pb.Condition{
		{
			LastTransitionTime: timestamppb.Now(),
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "ConfigurationsReady",
		},
		{
			LastTransitionTime: timestamppb.Now(),
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "RoutesReady",
		},
	}
	obj.Uid = uuid.NewString()

	// Server-side defaults
	if obj.LaunchStage == 0 {
		obj.LaunchStage = api.LaunchStage_GA
	}
	if obj.Ingress == 0 {
		obj.Ingress = pb.IngressTraffic_INGRESS_TRAFFIC_ALL
	}

	obj.ObservedGeneration = obj.Generation
	revID := fmt.Sprintf("%s-00001-abc", name.Service)
	revName := fmt.Sprintf("%s/revisions/%s", obj.Name, revID)
	obj.LatestCreatedRevision = revName
	obj.LatestReadyRevision = revName
	obj.Uri = fmt.Sprintf("https://%s-abcdef1234-uc.a.run.app", name.Service)
	obj.Urls = []string{
		fmt.Sprintf("https://%s-%d.%s.run.app", name.Service, name.Project.Number, name.Location),
		obj.Uri,
	}
	if len(obj.Traffic) == 0 {
		obj.Traffic = []*pb.TrafficTarget{
			{
				Type:    pb.TrafficTargetAllocationType_TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST,
				Percent: 100,
			},
		}
	}
	var trafficStatuses []*pb.TrafficTargetStatus
	for _, target := range obj.Traffic {
		rev := target.Revision
		if rev == "" {
			rev = revID
		}
		trafficStatuses = append(trafficStatuses, &pb.TrafficTargetStatus{
			Type:     target.Type,
			Revision: rev,
			Percent:  target.Percent,
			Tag:      target.Tag,
		})
	}
	obj.TrafficStatuses = trafficStatuses

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}
	return s.operations.StartLRO(ctx, req.Parent, obj, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *ServicesV2) UpdateService(ctx context.Context, req *pb.UpdateServiceRequest) (*longrunning.Operation, error) {
	name, err := s.parseServiceName(req.GetService().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Service{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	oldTemplate := proto.CloneOf(obj.Template)

	// Update logic from request
	updatedService := req.GetService()
	useFieldMask, err := hasExplicitUpdateMask(ctx, req)
	if err != nil {
		return nil, err
	}
	if !useFieldMask {
		if updatedService.Template != nil {
			obj.Template = updatedService.Template
		}
		if updatedService.Labels != nil {
			obj.Labels = updatedService.Labels
		}
		if updatedService.Annotations != nil {
			obj.Annotations = updatedService.Annotations
		}
		if updatedService.Description != "" {
			obj.Description = updatedService.Description
		}
		if updatedService.BinaryAuthorization != nil {
			obj.BinaryAuthorization = updatedService.BinaryAuthorization
		}
		if updatedService.Client != "" {
			obj.Client = updatedService.Client
		}
		if updatedService.ClientVersion != "" {
			obj.ClientVersion = updatedService.ClientVersion
		}
		if updatedService.Ingress != 0 {
			obj.Ingress = updatedService.Ingress
		}
		if updatedService.LaunchStage != 0 {
			obj.LaunchStage = updatedService.LaunchStage
		}
		if updatedService.Traffic != nil {
			obj.Traffic = updatedService.Traffic
		}
		if updatedService.Scaling != nil {
			obj.Scaling = updatedService.Scaling
		}
		obj.IapEnabled = updatedService.IapEnabled
	} else {
		if err := fields.UpdateByFieldMask(obj, updatedService, req.GetUpdateMask().GetPaths()); err != nil {
			return nil, status.Errorf(codes.Internal, "updating by field mask: %v", err)
		}
	}

	obj.LastModifier = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Project.ID)
	if obj.Template != nil {
		hasAnyPorts := false
		for _, c := range obj.Template.Containers {
			if len(c.Ports) > 0 {
				hasAnyPorts = true
				break
			}
		}
		for i, container := range obj.Template.Containers {
			isIngress := false
			if !hasAnyPorts && i == 0 {
				isIngress = true
				container.Ports = []*pb.ContainerPort{
					{
						ContainerPort: 8080,
						Name:          "http1",
					},
				}
			} else if len(container.Ports) > 0 {
				isIngress = true
				for _, port := range container.Ports {
					if port.Name == "" {
						port.Name = "http1"
					}
				}
			}

			hasGPU := false
			if container.Resources != nil && container.Resources.Limits != nil {
				if _, ok := container.Resources.Limits["nvidia.com/gpu"]; ok {
					hasGPU = true
				}
			}

			if container.Resources == nil {
				mem := "256Mi"
				if isIngress {
					mem = "512Mi"
				}
				container.Resources = &pb.ResourceRequirements{
					Limits: map[string]string{
						"cpu":    "1000m",
						"memory": mem,
					},
					CpuIdle: !hasGPU,
				}
			} else if !hasGPU {
				container.Resources.CpuIdle = true
			}

			if isIngress && container.StartupProbe == nil {
				container.StartupProbe = &pb.Probe{
					FailureThreshold: 1,
					PeriodSeconds:    240,
					TimeoutSeconds:   240,
					ProbeType: &pb.Probe_TcpSocket{
						TcpSocket: &pb.TCPSocketAction{
							Port: 8080,
						},
					},
				}
			}

			if liveness := container.LivenessProbe; liveness != nil {
				if httpGet := liveness.GetHttpGet(); httpGet != nil && httpGet.Port == 0 {
					httpGet.Port = 8080
				}
			}
			if startup := container.StartupProbe; startup != nil {
				if httpGet := startup.GetHttpGet(); httpGet != nil && httpGet.Port == 0 {
					httpGet.Port = 8080
				}
			}
		}
		if obj.Template.Timeout == nil {
			obj.Template.Timeout = &duration.Duration{Seconds: 300}
		}
		if obj.Template.ServiceAccount == "" {
			obj.Template.ServiceAccount = fmt.Sprintf("%d-compute@developer.gserviceaccount.com", name.Project.Number)
		}
		if obj.Template.EncryptionKey != "" && obj.Template.EncryptionKeyRevocationAction == 0 {
			obj.Template.EncryptionKeyRevocationAction = pb.EncryptionKeyRevocationAction_SHUTDOWN
		}
		if obj.Template.MaxInstanceRequestConcurrency == 0 {
			obj.Template.MaxInstanceRequestConcurrency = 80
		}
	}
	if len(obj.Traffic) == 0 {
		obj.Traffic = []*pb.TrafficTarget{
			{
				Type:    pb.TrafficTargetAllocationType_TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST,
				Percent: 100,
			},
		}
	}
	obj.Conditions = []*pb.Condition{
		{
			LastTransitionTime: timestamppb.Now(),
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "ConfigurationsReady",
		},
		{
			LastTransitionTime: timestamppb.Now(),
			State:              pb.Condition_CONDITION_SUCCEEDED,
			Type:               "RoutesReady",
		},
	}

	obj.Generation++
	obj.ObservedGeneration = obj.Generation

	templateChanged := !proto.Equal(oldTemplate, obj.Template)
	if templateChanged || obj.LatestCreatedRevision == "" {
		revID := fmt.Sprintf("%s-%05d-abc", name.Service, obj.Generation)
		revName := fmt.Sprintf("%s/revisions/%s", obj.Name, revID)
		obj.LatestCreatedRevision = revName
		obj.LatestReadyRevision = revName

		var trafficStatuses []*pb.TrafficTargetStatus
		for _, target := range obj.Traffic {
			rev := target.Revision
			if rev == "" {
				rev = revID
			}
			trafficStatuses = append(trafficStatuses, &pb.TrafficTargetStatus{
				Type:     target.Type,
				Revision: rev,
				Percent:  target.Percent,
				Tag:      target.Tag,
			})
		}
		if len(trafficStatuses) == 0 {
			trafficStatuses = []*pb.TrafficTargetStatus{
				{
					Type:     pb.TrafficTargetAllocationType_TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST,
					Revision: revID,
					Percent:  100,
				},
			}
		}
		obj.TrafficStatuses = trafficStatuses
	}

	if obj.Uri == "" {
		obj.Uri = fmt.Sprintf("https://%s-abcdef1234-uc.a.run.app", name.Service)
		obj.Urls = []string{
			fmt.Sprintf("https://%s-%d.%s.run.app", name.Service, name.Project.Number, name.Location),
			obj.Uri,
		}
	}

	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, lroPrefix, obj, func() (protoreflect.ProtoMessage, error) {
		return obj, nil
	})
}

func (s *ServicesV2) DeleteService(ctx context.Context, req *pb.DeleteServiceRequest) (*longrunning.Operation, error) {
	name, err := s.parseServiceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Service{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}
	if err := s.storage.Delete(ctx, fqn, &pb.Service{}); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, lroPrefix, obj, func() (protoreflect.ProtoMessage, error) {
		return obj, nil
	})
}

type serviceName struct {
	Project  *projects.ProjectData
	Location string
	Service  string
}

func (n *serviceName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/services/%s", n.Project.ID, n.Location, n.Service)
}

func (s *MockService) parseServiceName(name string) (*serviceName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "services" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		n := &serviceName{
			Project:  project,
			Location: tokens[3],
			Service:  tokens[5],
		}
		return n, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func hasExplicitUpdateMask(ctx context.Context, req *pb.UpdateServiceRequest) (bool, error) {
	if len(req.GetUpdateMask().GetPaths()) == 0 {
		return false, nil
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return true, nil
	}
	rawQueries := md.Get(httpmux.MetadataKeyHttpRequestQuery)
	if len(rawQueries) == 0 {
		return true, nil
	}

	// grpc-gateway synthesizes UpdateMask from the request body when updateMask is omitted
	// from the HTTP query string. Cloud Run v2 treats PATCH without updateMask as a full
	// replacement, so only treat the mask as explicit when passed in the query string.
	found := false
	for _, rawQuery := range rawQueries {
		q, err := url.ParseQuery(rawQuery)
		if err != nil {
			return false, status.Errorf(codes.InvalidArgument, "unable to parse query %q: %v", rawQuery, err)
		}
		if hasNonEmptyUpdateMaskParam(q) {
			found = true
		}
	}
	return found, nil
}

func hasNonEmptyUpdateMaskParam(q url.Values) bool {
	for _, key := range [...]string{"updateMask", "update_mask", "updateMask.paths", "update_mask.paths"} {
		for _, v := range q[key] {
			for _, part := range strings.Split(v, ",") {
				if strings.TrimSpace(part) != "" {
					return true
				}
			}
		}
	}
	return false
}
