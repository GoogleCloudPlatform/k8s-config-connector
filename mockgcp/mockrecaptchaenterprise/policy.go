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
// proto.service: google.cloud.recaptchaenterprise.v1.RecaptchaEnterpriseService
// proto.message: google.cloud.recaptchaenterprise.v1.Policy

package mockrecaptchaenterprise

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"

	// Note: we use the "real" proto (not mockgcp), because the client uses GRPC.
	pb "cloud.google.com/go/recaptchaenterprise/v2/apiv1/recaptchaenterprisepb"
)

type policyName struct {
	Project *projects.ProjectData
	Key     string
}

func (n *policyName) String() string {
	return fmt.Sprintf("projects/%s/keys/%s/policy", n.Project.ID, n.Key)
}

// parsePolicyName parses a string into a Policy name.
// The expected form is `projects/*/keys/*/policy`.
func (s *MockService) parsePolicyName(name string) (*policyName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "keys" && tokens[4] == "policy" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &policyName{
			Project: project,
			Key:     tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *recaptchaEnterpriseService) GetPolicy(ctx context.Context, req *pb.GetPolicyRequest) (*pb.Policy, error) {
	name, err := s.parsePolicyName(req.GetName())
	if err != nil {
		return nil, err
	}

	keyFQN := fmt.Sprintf("projects/%s/keys/%s", name.Project.ID, name.Key)
	keyObj := &pb.Key{}
	if err := s.storage.Get(ctx, keyFQN, keyObj); err != nil {
		return nil, err
	}
	if keyObj.GetUniversalSettings() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "Policy is only supported for keys with universal settings")
	}

	fqn := name.String()

	obj := &pb.Policy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return &pb.Policy{
				Name:           fqn,
				ClientSettings: &pb.ClientSettings{},
			}, nil
		}
		return nil, err
	}

	return proto.CloneOf(obj), nil
}

func (s *recaptchaEnterpriseService) UpdatePolicy(ctx context.Context, req *pb.UpdatePolicyRequest) (*pb.Policy, error) {
	policy := req.GetPolicy()
	if policy == nil {
		return nil, status.Errorf(codes.InvalidArgument, "policy must be provided")
	}

	name, err := s.parsePolicyName(policy.GetName())
	if err != nil {
		return nil, err
	}

	keyFQN := fmt.Sprintf("projects/%s/keys/%s", name.Project.ID, name.Key)
	keyObj := &pb.Key{}
	if err := s.storage.Get(ctx, keyFQN, keyObj); err != nil {
		return nil, err
	}
	if keyObj.GetUniversalSettings() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "Policy is only supported for keys with universal settings")
	}

	fqn := name.String()

	obj := &pb.Policy{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.Policy{
				Name:           fqn,
				ClientSettings: &pb.ClientSettings{},
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.ClientSettings = proto.CloneOf(policy.GetClientSettings())
		if policy.GetChallengeRuleGroups() != nil {
			obj.ChallengeRuleGroups = nil
			for _, group := range policy.GetChallengeRuleGroups() {
				obj.ChallengeRuleGroups = append(obj.ChallengeRuleGroups, proto.CloneOf(group))
			}
		} else {
			obj.ChallengeRuleGroups = nil
		}
	} else {
		for _, path := range paths {
			switch {
			case path == "client_settings" || path == "clientSettings" || strings.HasPrefix(path, "client_settings.") || strings.HasPrefix(path, "clientSettings."):
				obj.ClientSettings = proto.CloneOf(policy.GetClientSettings())
			case path == "challenge_rule_groups" || path == "challengeRuleGroups" || strings.HasPrefix(path, "challenge_rule_groups.") || strings.HasPrefix(path, "challengeRuleGroups."):
				if policy.GetChallengeRuleGroups() != nil {
					obj.ChallengeRuleGroups = nil
					for _, group := range policy.GetChallengeRuleGroups() {
						obj.ChallengeRuleGroups = append(obj.ChallengeRuleGroups, proto.CloneOf(group))
					}
				} else {
					obj.ChallengeRuleGroups = nil
				}
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid/supported", path)
			}
		}
	}

	obj.Name = fqn

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return proto.CloneOf(obj), nil
}
