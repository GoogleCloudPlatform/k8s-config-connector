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

package mockdatalineage

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	configmanagementpb "cloud.google.com/go/datacatalog/lineage/configmanagement/apiv1/configmanagementpb"
)

type configManagementServer struct {
	*MockService
	configmanagementpb.UnimplementedConfigManagementServiceServer
}

func (s *configManagementServer) GetConfig(ctx context.Context, req *configmanagementpb.GetConfigRequest) (*configmanagementpb.Config, error) {
	name, err := s.parseConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &configmanagementpb.Config{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultConfig(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *configManagementServer) UpdateConfig(ctx context.Context, req *configmanagementpb.UpdateConfigRequest) (*configmanagementpb.Config, error) {
	reqConfig := req.GetConfig()
	if reqConfig == nil {
		return nil, status.Errorf(codes.InvalidArgument, "config is required")
	}

	name, err := s.parseConfigName(reqConfig.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &configmanagementpb.Config{}
	err = s.storage.Get(ctx, fqn, existing)
	if err != nil && status.Code(err) != codes.NotFound {
		return nil, err
	}

	obj := proto.Clone(reqConfig).(*configmanagementpb.Config)
	obj.Name = fqn
	obj.Etag = computeEtag(obj)

	if status.Code(err) == codes.NotFound {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return obj, nil
}

func (s *MockService) defaultConfig(name *configName) *configmanagementpb.Config {
	obj := &configmanagementpb.Config{
		Name: name.String(),
		Ingestion: &configmanagementpb.Config_Ingestion{
			Rules: []*configmanagementpb.Config_Ingestion_IngestionRule{
				{
					IntegrationSelector: &configmanagementpb.Config_Ingestion_IngestionRule_IntegrationSelector{
						Integration: configmanagementpb.Config_Ingestion_IngestionRule_IntegrationSelector_DATAPROC,
					},
					LineageEnablement: &configmanagementpb.Config_Ingestion_IngestionRule_LineageEnablement{
						Enabled: proto.Bool(true),
					},
				},
			},
		},
	}
	obj.Etag = computeEtag(obj)
	return obj
}

func computeEtag(obj proto.Message) string {
	b, err := proto.Marshal(obj)
	if err != nil {
		panic(fmt.Sprintf("converting to proto: %v", err))
	}
	hash := md5.Sum(b)
	return base64.URLEncoding.EncodeToString(hash[:])
}
