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

package mockretail

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
)

type completionConfigName struct {
	Catalog *catalogName
}

func (n *completionConfigName) String() string {
	return fmt.Sprintf("%s/completionConfig", n.Catalog.String())
}

func (s *MockService) parseCompletionConfigName(name string) (*completionConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "catalogs" && tokens[6] == "completionConfig" {
		catalog, err := s.parseCatalogName(strings.Join(tokens[0:6], "/"))
		if err != nil {
			return nil, err
		}
		return &completionConfigName{
			Catalog: catalog,
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "relative resource name %q is not valid", name)
}

func (s *CatalogServer) GetCompletionConfig(ctx context.Context, req *pb.GetCompletionConfigRequest) (*pb.CompletionConfig, error) {
	name, err := s.parseCompletionConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.CompletionConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = &pb.CompletionConfig{
				Name:            fqn,
				MatchingOrder:   "exact-prefix",
				MaxSuggestions:  18,
				MinPrefixLength: 4,
				AutoLearning:    true,
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *CatalogServer) UpdateCompletionConfig(ctx context.Context, req *pb.UpdateCompletionConfigRequest) (*pb.CompletionConfig, error) {
	if req.GetCompletionConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "completion_config is required")
	}

	name, err := s.parseCompletionConfigName(req.GetCompletionConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.CompletionConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = &pb.CompletionConfig{
				Name:            fqn,
				MatchingOrder:   "exact-prefix",
				MaxSuggestions:  18,
				MinPrefixLength: 4,
				AutoLearning:    true,
			}
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.CompletionConfig)

	if req.GetUpdateMask() != nil && len(req.GetUpdateMask().GetPaths()) > 0 {
		if err := fields.UpdateByFieldMask(updated, req.GetCompletionConfig(), req.GetUpdateMask().GetPaths()); err != nil {
			return nil, err
		}
	} else {
		if req.GetCompletionConfig().GetMatchingOrder() != "" {
			updated.MatchingOrder = req.GetCompletionConfig().GetMatchingOrder()
		}
		if req.GetCompletionConfig().GetMaxSuggestions() != 0 {
			updated.MaxSuggestions = req.GetCompletionConfig().GetMaxSuggestions()
		}
		if req.GetCompletionConfig().GetMinPrefixLength() != 0 {
			updated.MinPrefixLength = req.GetCompletionConfig().GetMinPrefixLength()
		}
		updated.AutoLearning = req.GetCompletionConfig().GetAutoLearning()
	}

	updated.Name = fqn

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, updated); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return updated, nil
}
