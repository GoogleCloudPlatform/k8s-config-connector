// Copyright 2024 Google LLC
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

package mockartifactregistry

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/artifactregistry/apiv1/artifactregistrypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type ArtifactRegistryV1 struct {
	*MockService
	pb.UnimplementedArtifactRegistryServer
}

func (s *ArtifactRegistryV1) GetRepository(ctx context.Context, req *pb.GetRepositoryRequest) (*pb.Repository, error) {
	name, err := s.parseArtifactRegistryName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Repository{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested entity was not found.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *ArtifactRegistryV1) CreateRepository(ctx context.Context, req *pb.CreateRepositoryRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/repositories/" + req.RepositoryId
	name, err := s.parseArtifactRegistryName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.Repository)
	obj.Name = fqn
	// disable_upstream_validation is input only: the API does not return it.
	if rc := obj.GetRemoteRepositoryConfig(); rc != nil {
		rc.DisableUpstreamValidation = false
	}

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now

	obj.RegistryUri = fmt.Sprintf("%s-docker.pkg.dev/%s/%s", name.Location, name.Project.ID, name.Repository)

	if err := s.populateDefaults(ctx, obj); err != nil {
		return nil, err
	}
	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		retObj := proto.CloneOf(obj)
		retObj.CreateTime = nil
		retObj.UpdateTime = nil
		retObj.RegistryUri = ""
		return retObj, nil
	})
}

func (s *ArtifactRegistryV1) populateDefaults(ctx context.Context, obj *pb.Repository) error {
	now := time.Now()

	if obj.Mode == pb.Repository_MODE_UNSPECIFIED {
		obj.Mode = pb.Repository_STANDARD_REPOSITORY
	}

	if obj.VulnerabilityScanningConfig == nil {
		if obj.Mode == pb.Repository_VIRTUAL_REPOSITORY {
			obj.VulnerabilityScanningConfig = &pb.Repository_VulnerabilityScanningConfig{
				EnablementState:       pb.Repository_VulnerabilityScanningConfig_SCANNING_UNSUPPORTED,
				EnablementStateReason: "Repository mode VIRTUAL_REPOSITORY is not supported.",
				LastEnableTime:        timestamppb.New(now),
			}
		} else {
			obj.VulnerabilityScanningConfig = &pb.Repository_VulnerabilityScanningConfig{
				EnablementState:       pb.Repository_VulnerabilityScanningConfig_SCANNING_DISABLED,
				EnablementStateReason: "API containerscanning.googleapis.com is not enabled.",
				LastEnableTime:        timestamppb.New(now),
			}
		}
	}

	obj.SatisfiesPzi = true

	return nil
}

func (s *ArtifactRegistryV1) UpdateRepository(ctx context.Context, req *pb.UpdateRepositoryRequest) (*pb.Repository, error) {
	reqName := req.GetRepository().GetName()

	name, err := s.parseArtifactRegistryName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Repository{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Required. A list of fields to be updated in this request.
	paths := req.GetUpdateMask().GetPaths()

	// TODO: Some sort of helper for fieldmask?
	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = req.Repository.GetDescription()
		case "labels":
			obj.Labels = req.Repository.GetLabels()
		case "cleanup_policies", "cleanupPolicies":
			obj.CleanupPolicies = req.Repository.GetCleanupPolicies()
		case "cleanup_policy_dry_run", "cleanupPolicyDryRun":
			obj.CleanupPolicyDryRun = req.Repository.GetCleanupPolicyDryRun()
		case "remote_repository_config.upstream_credentials.username_password_credentials.username",
			"remoteRepositoryConfig.upstreamCredentials.usernamePasswordCredentials.username":
			upstreamUsernamePasswordCredentials(obj).Username = req.Repository.GetRemoteRepositoryConfig().GetUpstreamCredentials().GetUsernamePasswordCredentials().GetUsername()
		case "remote_repository_config.upstream_credentials.username_password_credentials.password_secret_version",
			"remoteRepositoryConfig.upstreamCredentials.usernamePasswordCredentials.passwordSecretVersion":
			upstreamUsernamePasswordCredentials(obj).PasswordSecretVersion = req.Repository.GetRemoteRepositoryConfig().GetUpstreamCredentials().GetUsernamePasswordCredentials().GetPasswordSecretVersion()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported by mockgcp", path)
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	retObj := proto.CloneOf(obj)
	retObj.RegistryUri = ""
	return retObj, nil
}

func (s *ArtifactRegistryV1) DeleteRepository(ctx context.Context, req *pb.DeleteRepositoryRequest) (*longrunning.Operation, error) {
	name, err := s.parseArtifactRegistryName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &pb.Repository{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	// Also delete any rules in the repository
	ruleKind := (&pb.Rule{}).ProtoReflect().Descriptor()
	var rulesToDelete []string
	if err := s.storage.List(ctx, ruleKind, storage.ListOptions{Prefix: fqn + "/rules/"}, func(obj proto.Message) error {
		rule := obj.(*pb.Rule)
		rulesToDelete = append(rulesToDelete, rule.GetName())
		return nil
	}); err == nil {
		for _, r := range rulesToDelete {
			_ = s.storage.Delete(ctx, r, &pb.Rule{})
		}
	}

	// Also delete any attachments in the repository
	attachmentKind := (&pb.Attachment{}).ProtoReflect().Descriptor()
	var attachmentsToDelete []string
	if err := s.storage.List(ctx, attachmentKind, storage.ListOptions{Prefix: fqn + "/attachments/"}, func(obj proto.Message) error {
		attachment := obj.(*pb.Attachment)
		attachmentsToDelete = append(attachmentsToDelete, attachment.GetName())
		return nil
	}); err == nil {
		for _, a := range attachmentsToDelete {
			_ = s.storage.Delete(ctx, a, &pb.Attachment{})
		}
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

// upstreamUsernamePasswordCredentials returns obj's upstream username and
// password credentials, adding them to its remote repository config if absent.
func upstreamUsernamePasswordCredentials(obj *pb.Repository) *pb.RemoteRepositoryConfig_UpstreamCredentials_UsernamePasswordCredentials {
	rc := obj.GetRemoteRepositoryConfig()
	if rc == nil {
		rc = &pb.RemoteRepositoryConfig{}
		obj.ModeConfig = &pb.Repository_RemoteRepositoryConfig{RemoteRepositoryConfig: rc}
	}
	if rc.UpstreamCredentials == nil {
		rc.UpstreamCredentials = &pb.RemoteRepositoryConfig_UpstreamCredentials{}
	}
	upc := rc.UpstreamCredentials.GetUsernamePasswordCredentials()
	if upc == nil {
		upc = &pb.RemoteRepositoryConfig_UpstreamCredentials_UsernamePasswordCredentials{}
		rc.UpstreamCredentials.Credentials = &pb.RemoteRepositoryConfig_UpstreamCredentials_UsernamePasswordCredentials_{UsernamePasswordCredentials: upc}
	}
	return upc
}
