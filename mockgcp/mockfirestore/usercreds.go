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
// proto.service: google.firestore.admin.v1.FirestoreAdmin
// proto.message: google.firestore.admin.v1.UserCreds

package mockfirestore

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *firestoreAdminServer) CreateUserCreds(ctx context.Context, req *pb.CreateUserCredsRequest) (*pb.UserCreds, error) {
	userCredsID := req.GetUserCredsId()
	if userCredsID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "user_creds_id is required")
	}

	name, err := s.parseUserCredsName(req.GetParent() + "/userCreds/" + userCredsID)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	now := time.Now()

	obj := req.GetUserCreds()
	if obj == nil {
		obj = &pb.UserCreds{}
	} else {
		obj = proto.Clone(obj).(*pb.UserCreds)
	}

	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Name = fqn
	s.populateUserCredsDefaults(name, obj)

	// In GCP Firestore API, the plaintext password is only returned in responses
	// for CreateUserCreds and ResetUserPassword, and is not stored or returned in GetUserCreds.
	storedObj := proto.Clone(obj).(*pb.UserCreds)
	storedObj.SecurePassword = ""

	if err := s.storage.Create(ctx, fqn, storedObj); err != nil {
		return nil, err
	}

	obj.SecurePassword = "mockSecurePasswordPlaceholder"

	return obj, nil
}

func (s *firestoreAdminServer) GetUserCreds(ctx context.Context, req *pb.GetUserCredsRequest) (*pb.UserCreds, error) {
	name, err := s.parseUserCredsName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.UserCreds{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested user creds were not found.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *firestoreAdminServer) ListUserCreds(ctx context.Context, req *pb.ListUserCredsRequest) (*pb.ListUserCredsResponse, error) {
	parent, err := s.parseDatabaseName(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := parent.String() + "/userCreds/"

	response := &pb.ListUserCredsResponse{}

	userCredsKind := (&pb.UserCreds{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, userCredsKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		response.UserCreds = append(response.UserCreds, obj.(*pb.UserCreds))
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *firestoreAdminServer) EnableUserCreds(ctx context.Context, req *pb.EnableUserCredsRequest) (*pb.UserCreds, error) {
	name, err := s.parseUserCredsName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.UserCreds{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested user creds were not found.")
		}
		return nil, err
	}

	obj.State = pb.UserCreds_ENABLED
	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *firestoreAdminServer) DisableUserCreds(ctx context.Context, req *pb.DisableUserCredsRequest) (*pb.UserCreds, error) {
	name, err := s.parseUserCredsName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.UserCreds{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested user creds were not found.")
		}
		return nil, err
	}

	obj.State = pb.UserCreds_DISABLED
	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *firestoreAdminServer) ResetUserPassword(ctx context.Context, req *pb.ResetUserPasswordRequest) (*pb.UserCreds, error) {
	name, err := s.parseUserCredsName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.UserCreds{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested user creds were not found.")
		}
		return nil, err
	}

	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	resp := proto.Clone(obj).(*pb.UserCreds)
	resp.SecurePassword = "mockSecurePasswordPlaceholder"
	return resp, nil
}

func (s *firestoreAdminServer) DeleteUserCreds(ctx context.Context, req *pb.DeleteUserCredsRequest) (*emptypb.Empty, error) {
	name, err := s.parseUserCredsName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	if err := s.storage.Delete(ctx, fqn, &pb.UserCreds{}); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested user creds were not found.")
		}
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *firestoreAdminServer) populateUserCredsDefaults(name *userCredsName, obj *pb.UserCreds) {
	if obj.State == pb.UserCreds_STATE_UNSPECIFIED {
		obj.State = pb.UserCreds_ENABLED
	}
	if obj.UserCredsIdentity == nil {
		obj.UserCredsIdentity = &pb.UserCreds_ResourceIdentity_{
			ResourceIdentity: &pb.UserCreds_ResourceIdentity{
				Principal: fmt.Sprintf("principal://firestore.googleapis.com/projects/%d/name/databases/%s/userCreds/%s", name.Project.Number, name.DatabaseID, name.UserCredsID),
			},
		}
	}
}

type userCredsName struct {
	Project     *projects.ProjectData
	DatabaseID  string
	UserCredsID string
}

func (n *userCredsName) String() string {
	return "projects/" + n.Project.ID + "/databases/" + n.DatabaseID + "/userCreds/" + n.UserCredsID
}

func (s *firestoreAdminServer) parseUserCredsName(name string) (*userCredsName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "databases" && tokens[4] == "userCreds" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &userCredsName{
			Project:     project,
			DatabaseID:  tokens[3],
			UserCredsID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
