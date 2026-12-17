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
// proto.service: google.cloud.aiplatform.v1.MetadataService
// proto.message: google.cloud.aiplatform.v1.MetadataSchema

package mockaiplatform

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/google/uuid"
)

type metadataSchemaName struct {
	Project          *projects.ProjectData
	Location         string
	MetadataStoreId  string
	MetadataSchemaId string
}

func (n *metadataSchemaName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/metadataStores/%s/metadataSchemas/%s", n.Project.Number, n.Location, n.MetadataStoreId, n.MetadataSchemaId)
}

// parseMetadataSchemaName parses a string into a metadataSchemaName.
// Expected form: projects/<projectID_or_number>/locations/<location>/metadataStores/<metadataStoreID>/metadataSchemas/<metadataSchemaID>
func (s *MockService) parseMetadataSchemaName(name string) (*metadataSchemaName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "metadataStores" && tokens[6] == "metadataSchemas" {
		parentName := strings.Join(tokens[0:6], "/")
		parent, err := s.parseMetadataStoreName(parentName)
		if err != nil {
			return nil, err
		}

		return &metadataSchemaName{
			Project:          parent.Project,
			Location:         parent.Location,
			MetadataStoreId:  parent.MetadataStoreId,
			MetadataSchemaId: tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *metadataStoreService) GetMetadataSchema(ctx context.Context, req *pb.GetMetadataSchemaRequest) (*pb.MetadataSchema, error) {
	name, err := s.parseMetadataSchemaName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.MetadataSchema{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "MetadataSchema not found.")
		}
		return nil, err
	}

	result := proto.Clone(obj).(*pb.MetadataSchema)
	// Real GCP GetMetadataSchema does not return the description field even if set at creation.
	result.Description = ""
	return result, nil
}

func (s *metadataStoreService) CreateMetadataSchema(ctx context.Context, req *pb.CreateMetadataSchemaRequest) (*pb.MetadataSchema, error) {
	if req.GetMetadataSchema() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "metadata_schema is required")
	}

	parent, err := s.parseMetadataStoreName(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent metadata store exists
	parentStore := &pb.MetadataStore{}
	if err := s.storage.Get(ctx, parent.String(), parentStore); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "MetadataStore %q not found", parent.String())
		}
		return nil, err
	}

	metadataSchemaID := req.GetMetadataSchemaId()
	if metadataSchemaID == "" {
		metadataSchemaID = uuid.NewString()
	}

	reqName := fmt.Sprintf("%s/metadataSchemas/%s", parent.String(), metadataSchemaID)
	name, err := s.parseMetadataSchemaName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetMetadataSchema()).(*pb.MetadataSchema)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	result := proto.Clone(obj).(*pb.MetadataSchema)
	return result, nil
}

func (s *metadataStoreService) ListMetadataSchemas(ctx context.Context, req *pb.ListMetadataSchemasRequest) (*pb.ListMetadataSchemasResponse, error) {
	parent, err := s.parseMetadataStoreName(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%d/locations/%s/metadataStores/%s/metadataSchemas/", parent.Project.Number, parent.Location, parent.MetadataStoreId)

	var metadataSchemas []*pb.MetadataSchema
	kind := (&pb.MetadataSchema{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{}, func(obj proto.Message) error {
		schema := obj.(*pb.MetadataSchema)
		if strings.HasPrefix(schema.GetName(), findPrefix) {
			item := proto.Clone(schema).(*pb.MetadataSchema)
			item.Description = ""
			metadataSchemas = append(metadataSchemas, item)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListMetadataSchemasResponse{
		MetadataSchemas: metadataSchemas,
	}, nil
}
