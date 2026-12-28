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
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func populateDefaultsForOdbNetwork(obj *pb.OdbNetwork, id string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.State == pb.OdbNetwork_STATE_UNSPECIFIED {
		obj.State = pb.OdbNetwork_AVAILABLE
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = fmt.Sprintf("entitlement-%s", id)
	}
}

func (s *oracleDatabaseServer) GetOdbNetwork(ctx context.Context, req *pb.GetOdbNetworkRequest) (*pb.OdbNetwork, error) {
	name, err := s.parseOdbNetworkName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.OdbNetwork{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *oracleDatabaseServer) CreateOdbNetwork(ctx context.Context, req *pb.CreateOdbNetworkRequest) (*longrunning.Operation, error) {
	reqName := req.GetParent() + "/odbNetworks/" + req.GetOdbNetworkId()
	name, err := s.parseOdbNetworkName(reqName)
	if err != nil {
		return nil, err
	}

	if req.GetOdbNetwork() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "odbNetwork is required")
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetOdbNetwork()).(*pb.OdbNetwork)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	populateDefaultsForOdbNetwork(obj, name.OdbNetwork)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *oracleDatabaseServer) UpdateOdbNetwork(ctx context.Context, req *pb.UpdateOdbNetworkRequest) (*longrunning.Operation, error) {
	if req.GetOdbNetwork() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "odbNetwork is required")
	}

	name, err := s.parseOdbNetworkName(req.GetOdbNetwork().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.OdbNetwork{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if req.GetOdbNetwork().GetLabels() != nil {
			obj.Labels = req.GetOdbNetwork().GetLabels()
		}
		if req.GetOdbNetwork().GetServiceConnectivityConfig() != nil {
			obj.ServiceConnectivityConfig = req.GetOdbNetwork().GetServiceConnectivityConfig()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = req.GetOdbNetwork().GetLabels()
			case "service_connectivity_config", "serviceConnectivityConfig":
				obj.ServiceConnectivityConfig = req.GetOdbNetwork().GetServiceConnectivityConfig()
			case "service_connectivity_config.psc_interface_config", "serviceConnectivityConfig.pscInterfaceConfig":
				if obj.ServiceConnectivityConfig == nil {
					obj.ServiceConnectivityConfig = &pb.ServiceConnectivityConfig{}
				}
				if req.GetOdbNetwork().GetServiceConnectivityConfig() != nil {
					obj.ServiceConnectivityConfig.PscInterfaceConfig = req.GetOdbNetwork().GetServiceConnectivityConfig().GetPscInterfaceConfig()
				} else {
					obj.ServiceConnectivityConfig.PscInterfaceConfig = nil
				}
			case "service_connectivity_config.psc_interface_config.network_attachment", "serviceConnectivityConfig.pscInterfaceConfig.networkAttachment":
				if obj.ServiceConnectivityConfig == nil {
					obj.ServiceConnectivityConfig = &pb.ServiceConnectivityConfig{}
				}
				if obj.ServiceConnectivityConfig.PscInterfaceConfig == nil {
					obj.ServiceConnectivityConfig.PscInterfaceConfig = &pb.PscInterfaceConfig{}
				}
				if req.GetOdbNetwork().GetServiceConnectivityConfig() != nil && req.GetOdbNetwork().GetServiceConnectivityConfig().GetPscInterfaceConfig() != nil {
					obj.ServiceConnectivityConfig.PscInterfaceConfig.NetworkAttachment = req.GetOdbNetwork().GetServiceConnectivityConfig().GetPscInterfaceConfig().GetNetworkAttachment()
				} else {
					obj.ServiceConnectivityConfig.PscInterfaceConfig.NetworkAttachment = ""
				}
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if obj.Labels == nil {
						obj.Labels = make(map[string]string)
					}
					if req.GetOdbNetwork().GetLabels() != nil {
						obj.Labels[key] = req.GetOdbNetwork().GetLabels()[key]
					} else {
						delete(obj.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q is not updatable", path)
				}
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *oracleDatabaseServer) DeleteOdbNetwork(ctx context.Context, req *pb.DeleteOdbNetworkRequest) (*longrunning.Operation, error) {
	name, err := s.parseOdbNetworkName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	oldObj := &pb.OdbNetwork{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *oracleDatabaseServer) ListOdbNetworks(ctx context.Context, req *pb.ListOdbNetworksRequest) (*pb.ListOdbNetworksResponse, error) {
	parent, err := s.parseOdbNetworkParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s/odbNetworks/", parent.Project.ID, parent.Location)
	var items []*pb.OdbNetwork

	findKind := (&pb.OdbNetwork{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.OdbNetwork)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListOdbNetworksResponse{
		OdbNetworks: items,
	}, nil
}
