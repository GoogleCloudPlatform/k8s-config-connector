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

package mockdeveloperconnect

import (
	"context"
	"net/url"
	"strings"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/developerconnect/apiv1/developerconnectpb"
)

func (s *DeveloperConnectServer) GetConnection(ctx context.Context, req *pb.GetConnectionRequest) (*pb.Connection, error) {
	name, err := s.parseConnectionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Connection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *DeveloperConnectServer) CreateConnection(ctx context.Context, req *pb.CreateConnectionRequest) (*longrunning.Operation, error) {
	connectionID := req.ConnectionId
	if connectionID == "" {
		tokens := strings.Split(req.GetConnection().GetName(), "/")
		connectionID = tokens[len(tokens)-1]
	}
	reqName := req.Parent + "/connections/" + connectionID
	name, err := s.parseConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.Connection).(*pb.Connection)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now
	obj.Uid = "0123456789abcdef"

	s.populateConnectionDefaults(name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "create")
	return s.operations.StartLRO(ctx, req.Parent, metadata, func() (proto.Message, error) {
		result := proto.Clone(obj).(*pb.Connection)
		metadata.EndTime = timestamppb.Now()
		return result, nil
	})
}

func (s *DeveloperConnectServer) UpdateConnection(ctx context.Context, req *pb.UpdateConnectionRequest) (*longrunning.Operation, error) {
	reqName := req.GetConnection().GetName()
	name, err := s.parseConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Connection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) > 0 {
		for _, path := range paths {
			switch path {
			case "annotations":
				obj.Annotations = req.GetConnection().GetAnnotations()
			case "labels":
				obj.Labels = req.GetConnection().GetLabels()
			case "disabled":
				obj.Disabled = req.GetConnection().GetDisabled()
			case "gitProxyConfig":
				obj.GitProxyConfig = req.GetConnection().GetGitProxyConfig()
			case "cryptoKeyConfig":
				obj.CryptoKeyConfig = req.GetConnection().GetCryptoKeyConfig()
			case "githubConfig":
				obj.ConnectionConfig = &pb.Connection_GithubConfig{
					GithubConfig: req.GetConnection().GetGithubConfig(),
				}
			case "githubEnterpriseConfig":
				obj.ConnectionConfig = &pb.Connection_GithubEnterpriseConfig{
					GithubEnterpriseConfig: req.GetConnection().GetGithubEnterpriseConfig(),
				}
			case "gitlabConfig":
				obj.ConnectionConfig = &pb.Connection_GitlabConfig{
					GitlabConfig: req.GetConnection().GetGitlabConfig(),
				}
			case "gitlabEnterpriseConfig":
				obj.ConnectionConfig = &pb.Connection_GitlabEnterpriseConfig{
					GitlabEnterpriseConfig: req.GetConnection().GetGitlabEnterpriseConfig(),
				}
			case "bitbucketDataCenterConfig":
				obj.ConnectionConfig = &pb.Connection_BitbucketDataCenterConfig{
					BitbucketDataCenterConfig: req.GetConnection().GetBitbucketDataCenterConfig(),
				}
			case "bitbucketCloudConfig":
				obj.ConnectionConfig = &pb.Connection_BitbucketCloudConfig{
					BitbucketCloudConfig: req.GetConnection().GetBitbucketCloudConfig(),
				}
			case "secureSourceManagerInstanceConfig":
				obj.ConnectionConfig = &pb.Connection_SecureSourceManagerInstanceConfig{
					SecureSourceManagerInstanceConfig: req.GetConnection().GetSecureSourceManagerInstanceConfig(),
				}
			case "httpConfig":
				obj.ConnectionConfig = &pb.Connection_HttpConfig{
					HttpConfig: req.GetConnection().GetHttpConfig(),
				}
			}
		}
	} else {
		obj.Annotations = req.GetConnection().GetAnnotations()
		obj.Labels = req.GetConnection().GetLabels()
		obj.Disabled = req.GetConnection().GetDisabled()
		obj.GitProxyConfig = req.GetConnection().GetGitProxyConfig()
		obj.CryptoKeyConfig = req.GetConnection().GetCryptoKeyConfig()
		if req.GetConnection().GetGithubConfig() != nil {
			obj.ConnectionConfig = &pb.Connection_GithubConfig{
				GithubConfig: req.GetConnection().GetGithubConfig(),
			}
		}
	}

	s.populateConnectionDefaults(name, obj)
	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "update")
	return s.operations.StartLRO(ctx, "projects/"+name.Project.ID+"/locations/"+name.Location, metadata, func() (proto.Message, error) {
		result := proto.Clone(obj).(*pb.Connection)
		metadata.EndTime = timestamppb.Now()
		return result, nil
	})
}

func (s *DeveloperConnectServer) DeleteConnection(ctx context.Context, req *pb.DeleteConnectionRequest) (*longrunning.Operation, error) {
	name, err := s.parseConnectionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Connection{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "delete")
	return s.operations.StartLRO(ctx, "projects/"+name.Project.ID+"/locations/"+name.Location, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *DeveloperConnectServer) ListConnections(ctx context.Context, req *pb.ListConnectionsRequest) (*pb.ListConnectionsResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ListConnections not implemented")
}

func (s *DeveloperConnectServer) populateConnectionDefaults(name *connectionName, obj *pb.Connection) {
	fqn := name.String()
	if obj.GetGithubConfig() != nil || obj.GetGithubEnterpriseConfig() != nil {
		if obj.InstallationState == nil {
			continueURL := "https://console.cloud.google.com/developer-connect/finish-setup?state=" + url.QueryEscape("{\"connection\": \""+fqn+"\"}")
			actionURI := "https://accounts.google.com/AccountChooser?continue=" + url.QueryEscape(continueURL)
			obj.InstallationState = &pb.InstallationState{
				Stage:     pb.InstallationState_PENDING_USER_OAUTH,
				Message:   "Please log in to https://github.com using a robot account and then follow this link to authorize Developer Connect to access that account. After authorization, your GitHub authorization token will be stored in Cloud Secret Manager.",
				ActionUri: actionURI,
			}
		}
	}

	if obj.GetGitProxyConfig() != nil {
		if obj.GetGitProxyConfig().GetEnabled() {
			obj.GitProxyConfig.HttpProxyBaseUri = "https://6gagsmvhwnf25jqwkaebpmc7j4aaaael4uwidmi-c-h-us-c1.developerconnect.dev"
		} else {
			obj.GitProxyConfig.HttpProxyBaseUri = ""
		}
	}
}
