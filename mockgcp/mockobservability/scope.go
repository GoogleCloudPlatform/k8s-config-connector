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

package mockobservability

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/observability/apiv1/observabilitypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type scopeName struct {
	Project  *projects.ProjectData
	Location string
	ScopeID  string
}

func (n *scopeName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/scopes/" + n.ScopeID
}

func (s *observabilityServer) parseScopeName(name string) (*scopeName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "scopes" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &scopeName{
			Project:  project,
			Location: tokens[3],
			ScopeID:  tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/scopes/<scopeID>",
		name,
	)
}

func populateDefaultsForScope(obj *pb.Scope) {
}

func (s *observabilityServer) GetScope(ctx context.Context, req *pb.GetScopeRequest) (*pb.Scope, error) {
	name, err := s.parseScopeName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Scope{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			if name.ScopeID == "_Default" {
				obj = &pb.Scope{
					Name:       fqn,
					LogScope:   fmt.Sprintf("logging.googleapis.com/projects/%s/locations/%s/logScopes/_Default", name.Project.ID, name.Location),
					TraceScope: fmt.Sprintf("projects/%s/locations/%s/traceScopes/_Default", name.Project.ID, name.Location),
				}
				return proto.Clone(obj).(*pb.Scope), nil
			}
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.Scope)
	populateDefaultsForScope(res)
	return res, nil
}

func (s *observabilityServer) UpdateScope(ctx context.Context, req *pb.UpdateScopeRequest) (*pb.Scope, error) {
	if req.GetScope() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "scope is required")
	}

	name, err := s.parseScopeName(req.GetScope().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Scope{}
	foundInStorage := true
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			foundInStorage = false
			if name.ScopeID == "_Default" {
				existing = &pb.Scope{
					Name:       fqn,
					LogScope:   fmt.Sprintf("logging.googleapis.com/projects/%s/locations/%s/logScopes/_Default", name.Project.ID, name.Location),
					TraceScope: fmt.Sprintf("projects/%s/locations/%s/traceScopes/_Default", name.Project.ID, name.Location),
				}
			} else {
				return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
			}
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.Scope)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated = proto.Clone(req.GetScope()).(*pb.Scope)
		updated.Name = fqn
	} else {
		for _, path := range paths {
			switch path {
			case "log_scope", "logScope":
				updated.LogScope = req.GetScope().GetLogScope()
			case "trace_scope", "traceScope":
				updated.TraceScope = req.GetScope().GetTraceScope()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}

	populateDefaultsForScope(updated)

	if foundInStorage {
		if err := s.storage.Update(ctx, fqn, updated); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, updated); err != nil {
			return nil, err
		}
	}

	return proto.Clone(updated).(*pb.Scope), nil
}
