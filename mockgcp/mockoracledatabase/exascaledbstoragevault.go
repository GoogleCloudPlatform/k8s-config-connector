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
)

type oracleDatabaseServer struct {
	*MockService
	pb.UnimplementedOracleDatabaseServer
}

func (s *oracleDatabaseServer) GetExascaleDbStorageVault(ctx context.Context, req *pb.GetExascaleDbStorageVaultRequest) (*pb.ExascaleDbStorageVault, error) {
	name, err := s.parseExascaleDbStorageVaultName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.ExascaleDbStorageVault{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *oracleDatabaseServer) CreateExascaleDbStorageVault(ctx context.Context, req *pb.CreateExascaleDbStorageVaultRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/exascaleDbStorageVaults/" + req.ExascaleDbStorageVaultId
	name, err := s.parseExascaleDbStorageVaultName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.ExascaleDbStorageVault).(*pb.ExascaleDbStorageVault)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	if obj.Properties == nil {
		obj.Properties = &pb.ExascaleDbStorageVaultProperties{}
	}
	obj.Properties.State = pb.ExascaleDbStorageVaultProperties_AVAILABLE
	if obj.Properties.ExascaleDbStorageDetails != nil {
		obj.Properties.ExascaleDbStorageDetails.AvailableSizeGbs = obj.Properties.ExascaleDbStorageDetails.TotalSizeGbs
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.exascaledbstoragevault.oc1..%s", req.ExascaleDbStorageVaultId)
	}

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

func (s *oracleDatabaseServer) UpdateExascaleDbStorageVault(ctx context.Context, req *pb.UpdateExascaleDbStorageVaultRequest) (*longrunning.Operation, error) {
	name, err := s.parseExascaleDbStorageVaultName(req.ExascaleDbStorageVault.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.ExascaleDbStorageVault{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj = proto.Clone(req.ExascaleDbStorageVault).(*pb.ExascaleDbStorageVault)
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = req.ExascaleDbStorageVault.Labels
			case "display_name":
				obj.DisplayName = req.ExascaleDbStorageVault.DisplayName
			case "properties.description":
				if obj.Properties == nil {
					obj.Properties = &pb.ExascaleDbStorageVaultProperties{}
				}
				if req.ExascaleDbStorageVault.Properties != nil {
					obj.Properties.Description = req.ExascaleDbStorageVault.Properties.Description
				} else {
					obj.Properties.Description = ""
				}
			case "properties.additional_flash_cache_percent":
				if obj.Properties == nil {
					obj.Properties = &pb.ExascaleDbStorageVaultProperties{}
				}
				if req.ExascaleDbStorageVault.Properties != nil {
					obj.Properties.AdditionalFlashCachePercent = req.ExascaleDbStorageVault.Properties.AdditionalFlashCachePercent
				} else {
					obj.Properties.AdditionalFlashCachePercent = 0
				}
			case "properties.exascale_db_storage_details.total_size_gbs":
				if obj.Properties == nil {
					obj.Properties = &pb.ExascaleDbStorageVaultProperties{}
				}
				if obj.Properties.ExascaleDbStorageDetails == nil {
					obj.Properties.ExascaleDbStorageDetails = &pb.ExascaleDbStorageDetails{}
				}
				if req.ExascaleDbStorageVault.Properties != nil && req.ExascaleDbStorageVault.Properties.ExascaleDbStorageDetails != nil {
					obj.Properties.ExascaleDbStorageDetails.TotalSizeGbs = req.ExascaleDbStorageVault.Properties.ExascaleDbStorageDetails.TotalSizeGbs
					obj.Properties.ExascaleDbStorageDetails.AvailableSizeGbs = req.ExascaleDbStorageVault.Properties.ExascaleDbStorageDetails.TotalSizeGbs
				}
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if obj.Labels == nil {
						obj.Labels = make(map[string]string)
					}
					if req.ExascaleDbStorageVault.Labels != nil {
						obj.Labels[key] = req.ExascaleDbStorageVault.Labels[key]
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

func (s *oracleDatabaseServer) DeleteExascaleDbStorageVault(ctx context.Context, req *pb.DeleteExascaleDbStorageVaultRequest) (*longrunning.Operation, error) {
	name, err := s.parseExascaleDbStorageVaultName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	oldObj := &pb.ExascaleDbStorageVault{}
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
