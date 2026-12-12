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

package mockapihub

import (
	"context"
	"encoding/json"
	"strings"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type parsedOpenAPI struct {
	OpenAPI string `json:"openapi"`
	Swagger string `json:"swagger"`
	Info    struct {
		Title   string `json:"title"`
		Version string `json:"version"`
	} `json:"info"`
}

func parseSpecDetails(content []byte) *pb.SpecDetails {
	var oapi parsedOpenAPI
	if err := json.Unmarshal(content, &oapi); err != nil {
		return nil
	}
	format := pb.OpenApiSpecDetails_FORMAT_UNSPECIFIED
	if strings.HasPrefix(oapi.OpenAPI, "3.0") {
		format = pb.OpenApiSpecDetails_OPEN_API_SPEC_3_0
	} else if strings.HasPrefix(oapi.OpenAPI, "3.1") {
		format = pb.OpenApiSpecDetails_OPEN_API_SPEC_3_1
	} else if strings.HasPrefix(oapi.Swagger, "2.0") {
		format = pb.OpenApiSpecDetails_OPEN_API_SPEC_2_0
	}

	if format == pb.OpenApiSpecDetails_FORMAT_UNSPECIFIED && oapi.Info.Version == "" {
		return nil
	}

	return &pb.SpecDetails{
		Details: &pb.SpecDetails_OpenApiSpecDetails{
			OpenApiSpecDetails: &pb.OpenApiSpecDetails{
				Format:  format,
				Version: oapi.Info.Version,
			},
		},
	}
}

func (s *ApiHubServer) enrichSpec(obj *pb.Spec) {
	if obj == nil || obj.Name == "" {
		return
	}
	name, err := s.parseSpecName(obj.Name)
	if err != nil {
		return
	}
	projectID := name.Project.ID
	location := name.Location

	if obj.SpecType != nil {
		obj.SpecType.Attribute = "projects/" + projectID + "/locations/" + location + "/attributes/system-spec-type"
		if ev := obj.SpecType.GetEnumValues(); ev != nil {
			for _, val := range ev.Values {
				if val.Id == "openapi" {
					val.DisplayName = "OpenAPI Spec"
					val.Description = "OpenAPI Spec"
					val.Immutable = true
				}
			}
		}
	}

	for k, v := range obj.Attributes {
		if v != nil {
			v.Attribute = k
		}
	}
}

func (s *ApiHubServer) GetSpec(ctx context.Context, req *pb.GetSpecRequest) (*pb.Spec, error) {
	name, err := s.parseSpecName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Spec{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if obj.Details == nil {
		obj.Details = &pb.SpecDetails{}
	}

	s.enrichSpec(obj)

	response := proto.Clone(obj).(*pb.Spec)
	response.Contents = nil
	return response, nil
}

func (s *ApiHubServer) CreateSpec(ctx context.Context, req *pb.CreateSpecRequest) (*pb.Spec, error) {
	parent, err := s.parseVersionName(req.GetParent())
	if err != nil {
		return nil, err
	}

	if err := s.storage.Get(ctx, parent.String(), &pb.Version{}); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parent.String())
		}
		return nil, err
	}

	reqName := req.Parent + "/specs/" + req.SpecId
	name, err := s.parseSpecName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.Spec).(*pb.Spec)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now

	if obj.Contents != nil && len(obj.Contents.Contents) > 0 {
		obj.Details = parseSpecDetails(obj.Contents.Contents)
	}

	s.enrichSpec(obj)

	response := proto.Clone(obj).(*pb.Spec)
	response.Contents = nil

	if obj.Details == nil {
		obj.Details = &pb.SpecDetails{}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ApiHubServer) UpdateSpec(ctx context.Context, req *pb.UpdateSpecRequest) (*pb.Spec, error) {
	specName := req.GetSpec().GetName()

	name, err := s.parseSpecName(specName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Spec{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	updateMask := req.GetUpdateMask()
	paths := updateMask.GetPaths()
	if len(paths) == 0 {
		paths = []string{
			"display_name", "spec_type", "contents", "source_uri", "attributes", "lint_response", "documentation", "parsing_mode",
		}
	}

	for _, path := range paths {
		switch path {
		case "display_name", "displayName":
			obj.DisplayName = req.GetSpec().GetDisplayName()
		case "spec_type", "specType":
			obj.SpecType = req.GetSpec().GetSpecType()
		case "contents":
			obj.Contents = req.GetSpec().GetContents()
			if obj.Contents != nil && len(obj.Contents.Contents) > 0 {
				obj.Details = parseSpecDetails(obj.Contents.Contents)
			}
		case "source_uri", "sourceUri":
			obj.SourceUri = req.GetSpec().GetSourceUri()
		case "attributes":
			obj.Attributes = req.GetSpec().GetAttributes()
		case "lint_response", "lintResponse":
			obj.LintResponse = req.GetSpec().GetLintResponse()
		case "documentation":
			obj.Documentation = req.GetSpec().GetDocumentation()
		case "parsing_mode", "parsingMode":
			obj.ParsingMode = req.GetSpec().GetParsingMode()
		}
	}

	obj.UpdateTime = timestamppb.Now()

	if obj.Details == nil {
		obj.Details = &pb.SpecDetails{}
	}

	s.enrichSpec(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	response := proto.Clone(obj).(*pb.Spec)
	response.Contents = nil
	return response, nil
}

func (s *ApiHubServer) DeleteSpec(ctx context.Context, req *pb.DeleteSpecRequest) (*emptypb.Empty, error) {
	name, err := s.parseSpecName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Spec{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *ApiHubServer) ListSpecs(ctx context.Context, req *pb.ListSpecsRequest) (*pb.ListSpecsResponse, error) {
	name, err := s.parseVersionName(req.Parent)
	if err != nil {
		return nil, err
	}

	response := &pb.ListSpecsResponse{}
	findPrefix := name.String() + "/specs/"

	specKind := (&pb.Spec{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, specKind, storage.ListOptions{}, func(obj proto.Message) error {
		spec := obj.(*pb.Spec)
		if strings.HasPrefix(spec.GetName(), findPrefix) {
			s.enrichSpec(spec)
			cloned := proto.Clone(spec).(*pb.Spec)
			cloned.Contents = nil
			response.Specs = append(response.Specs, cloned)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ApiHubServer) GetSpecContents(ctx context.Context, req *pb.GetSpecContentsRequest) (*pb.SpecContents, error) {
	name, err := s.parseSpecName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Spec{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if obj.Contents == nil {
		return &pb.SpecContents{}, nil
	}
	return obj.Contents, nil
}
