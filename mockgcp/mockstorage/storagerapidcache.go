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

// +tool:mockgcp-support
// proto.service: google.storage.control.v2.StorageControl
// proto.message: google.storage.control.v2.RapidCache

package mockstorage

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/storage/control/apiv2/controlpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	rapidCacheStateCreating = "creating"
	rapidCacheStateRunning  = "running"
	rapidCacheStateDisabled = "disabled"
)

func (s *StorageControlService) GetRapidCache(ctx context.Context, req *pb.GetRapidCacheRequest) (*pb.RapidCache, error) {
	fqn := req.GetName()
	ret := &pb.RapidCache{}
	if err := s.storage.Get(ctx, fqn, ret); err != nil {
		return nil, err
	}
	return ret, nil
}

func (s *StorageControlService) CreateRapidCache(ctx context.Context, req *pb.CreateRapidCacheRequest) (*longrunningpb.Operation, error) {
	zone := req.GetRapidCache().GetZone()
	rapidCacheID := zone
	if rapidCacheID == "" {
		rapidCacheID = "default"
	}
	fqn := fmt.Sprintf("%s/rapidCaches/%s", req.GetParent(), rapidCacheID)

	now := time.Now()

	obj := proto.CloneOf(req.GetRapidCache())
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = rapidCacheStateCreating

	if obj.AdmissionPolicy == "" {
		obj.AdmissionPolicy = "admit-on-first-miss"
	}
	if obj.CacheType == "" {
		obj.CacheType = "rapid-cache"
	}
	if obj.Ttl == nil {
		obj.Ttl = &durationpb.Duration{Seconds: 86400}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}
	metadata := &pb.CreateRapidCacheMetadata{
		RapidCacheId:    &rapidCacheID,
		Zone:            &obj.Zone,
		Ttl:             obj.Ttl,
		AdmissionPolicy: &obj.AdmissionPolicy,
		CacheType:       &obj.CacheType,
	}
	op, err := s.operations.StartLRO(ctx, fqn, metadata, func() (proto.Message, error) {
		result := proto.CloneOf(obj)
		result.State = rapidCacheStateRunning
		if err := s.storage.Update(ctx, fqn, result); err != nil {
			return nil, err
		}
		return result, nil
	})
	return op, err
}

func (s *StorageControlService) UpdateRapidCache(ctx context.Context, req *pb.UpdateRapidCacheRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetRapidCache().GetName()

	obj := &pb.RapidCache{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	paths := []string{"ttl", "admission_policy"}
	if mask := req.GetUpdateMask(); mask != nil && len(mask.GetPaths()) > 0 {
		paths = mask.GetPaths()
	}

	if patch := req.GetRapidCache(); patch != nil {
		for _, path := range paths {
			switch path {
			case "ttl":
				obj.Ttl = patch.Ttl
			case "admission_policy":
				obj.AdmissionPolicy = patch.AdmissionPolicy
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}
	rapidCacheID := obj.Zone
	metadata := &pb.UpdateRapidCacheMetadata{
		RapidCacheId:    &rapidCacheID,
		Zone:            &obj.Zone,
		Ttl:             obj.Ttl,
		AdmissionPolicy: &obj.AdmissionPolicy,
		CacheType:       &obj.CacheType,
	}
	op, err := s.operations.StartLRO(ctx, fqn, metadata, func() (proto.Message, error) {
		result := proto.CloneOf(obj)
		return result, nil
	})
	return op, err
}

func (s *StorageControlService) DisableRapidCache(ctx context.Context, req *pb.DisableRapidCacheRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetName()

	obj := &pb.RapidCache{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, &pb.RapidCache{}); err != nil {
		return nil, err
	}

	rapidCacheID := obj.Zone
	metadata := &pb.DisableRapidCacheMetadata{
		RapidCacheId: &rapidCacheID,
		Zone:         &obj.Zone,
		CacheType:    &obj.CacheType,
	}
	op, err := s.operations.StartLRO(ctx, fqn, metadata, func() (proto.Message, error) {
		result := proto.CloneOf(obj)
		result.State = rapidCacheStateDisabled
		return result, nil
	})
	return op, err
}

func (s *StorageControlService) ListRapidCaches(ctx context.Context, req *pb.ListRapidCachesRequest) (*pb.ListRapidCachesResponse, error) {
	var caches []*pb.RapidCache
	fqnParent := req.GetParent()

	cacheKind := (&pb.RapidCache{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, cacheKind, storage.ListOptions{Prefix: fqnParent}, func(obj proto.Message) error {
		cache := obj.(*pb.RapidCache)
		caches = append(caches, cache)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListRapidCachesResponse{
		RapidCaches: caches,
	}, nil
}
