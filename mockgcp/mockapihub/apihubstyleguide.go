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

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func (s *MockService) getOrCreateStyleGuide(ctx context.Context, name *styleGuideName) (*pb.StyleGuide, error) {
	fqn := name.String()
	obj := &pb.StyleGuide{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			if name.PluginName == "standard-linter" {
				obj = &pb.StyleGuide{
					Name:   fqn,
					Linter: pb.Linter_SPECTRAL,
					Contents: &pb.StyleGuideContents{
						Contents: []byte("extends: [spectral:oas]\nrules:\n  operation-description: error\n"),
						MimeType: "text/yaml",
					},
				}
				if err := s.storage.Create(ctx, fqn, obj); err != nil {
					return nil, err
				}
				return obj, nil
			}
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *ApiHubServer) GetStyleGuide(ctx context.Context, req *pb.GetStyleGuideRequest) (*pb.StyleGuide, error) {
	name, err := s.parseStyleGuideName(req.GetName())
	if err != nil {
		return nil, err
	}

	obj, err := s.getOrCreateStyleGuide(ctx, name)
	if err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) GetStyleGuideContents(ctx context.Context, req *pb.GetStyleGuideContentsRequest) (*pb.StyleGuideContents, error) {
	name, err := s.parseStyleGuideName(req.GetName())
	if err != nil {
		return nil, err
	}

	obj, err := s.getOrCreateStyleGuide(ctx, name)
	if err != nil {
		return nil, err
	}

	if obj.GetContents() == nil {
		return &pb.StyleGuideContents{}, nil
	}

	return obj.GetContents(), nil
}

func (s *ApiHubServer) UpdateStyleGuide(ctx context.Context, req *pb.UpdateStyleGuideRequest) (*pb.StyleGuide, error) {
	reqStyleGuide := req.GetStyleGuide()
	if reqStyleGuide == nil {
		return nil, status.Errorf(codes.InvalidArgument, "style_guide must be provided")
	}

	name, err := s.parseStyleGuideName(reqStyleGuide.GetName())
	if err != nil {
		return nil, err
	}

	obj, err := s.getOrCreateStyleGuide(ctx, name)
	if err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if reqStyleGuide.GetLinter() != pb.Linter_LINTER_UNSPECIFIED {
			obj.Linter = reqStyleGuide.GetLinter()
		}
		if reqStyleGuide.GetContents() != nil {
			obj.Contents = proto.Clone(reqStyleGuide.GetContents()).(*pb.StyleGuideContents)
		}
	} else {
		for _, path := range paths {
			switch path {
			case "contents":
				if reqStyleGuide.GetContents() != nil {
					obj.Contents = proto.Clone(reqStyleGuide.GetContents()).(*pb.StyleGuideContents)
				} else {
					obj.Contents = nil
				}
			case "linter":
				obj.Linter = reqStyleGuide.GetLinter()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q cannot be updated", path)
			}
		}
	}

	fqn := name.String()
	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}
