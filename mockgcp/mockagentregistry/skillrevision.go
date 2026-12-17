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

package mockagentregistry

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"sigs.k8s.io/yaml"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/agentregistry/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type skillRevisionName struct {
	Project  *projects.ProjectData
	Location string
	SkillID  string
	Revision string
}

func (s *AgentRegistryServer) parseSkillRevisionName(name string) (*skillRevisionName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}
	parts := strings.Split(name, "/")
	if len(parts) != 8 || parts[0] != "projects" || parts[2] != "locations" || parts[4] != "skills" || parts[6] != "revisions" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid skill revision name %q", name)
	}
	project, err := s.Projects.GetProjectByIDOrNumber(parts[1])
	if err != nil {
		return nil, err
	}
	return &skillRevisionName{
		Project:  project,
		Location: parts[3],
		SkillID:  parts[5],
		Revision: parts[7],
	}, nil
}

func (n *skillRevisionName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/skills/%s/revisions/%s", n.Project.ID, n.Location, n.SkillID, n.Revision)
}

func (s *AgentRegistryServer) GetSkillRevision(ctx context.Context, req *pb.GetSkillRevisionRequest) (*pb.SkillRevision, error) {
	name, err := s.parseSkillRevisionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.SkillRevision{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	// On subsequent reads, if scanning policy is disabled, real GCP populates scanTime.
	if obj.GetScanResult() != nil && obj.GetScanResult().GetScanState() == pb.SkillRevision_ScanResult_DISABLED && obj.GetScanResult().GetScanTime() == nil {
		obj.ScanResult.ScanTime = obj.GetCreateTime()
	}

	return obj, nil
}

func (s *AgentRegistryServer) CreateSkillRevision(ctx context.Context, req *pb.CreateSkillRevisionRequest) (*longrunningpb.Operation, error) {
	parentSkill, err := s.parseSkillName(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent skill exists
	parentSkillObj := &pb.Skill{}
	if err := s.storage.Get(ctx, parentSkill.String(), parentSkillObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", parentSkill.String())
		}
		return nil, err
	}

	revisionID := req.GetSkillRevisionId()
	if revisionID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "skill_revision_id must be provided")
	}
	if req.GetSkillRevision() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "skill_revision must be provided")
	}

	reqName := parentSkill.String() + "/revisions/" + revisionID
	name, err := s.parseSkillRevisionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GetSkillRevision()).(*pb.SkillRevision)
	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.State = pb.SkillRevision_ACTIVE
	obj.Uid = "111111111111111111111"

	if archiveSource := obj.GetArchiveUploadSource(); archiveSource != nil && len(archiveSource.GetArchiveContent()) > 0 {
		archiveBytes := archiveSource.GetArchiveContent()
		obj.SizeBytes = int64(len(archiveBytes))
		hash := sha256.Sum256(archiveBytes)
		obj.Sha256Hash = hex.EncodeToString(hash[:])

		if frontmatter, err := extractFrontmatter(archiveBytes); err == nil && frontmatter != nil {
			obj.Frontmatter = frontmatter
		}
	}
	// archiveUploadSource is input-only and not stored or returned on read
	obj.Source = nil

	obj.ScanResult = &pb.SkillRevision_ScanResult{}
	if parentSkillObj.GetScanningConfig().GetPolicy() == pb.ScanningConfig_DISABLED {
		obj.ScanResult.ScanState = pb.SkillRevision_ScanResult_DISABLED
	} else {
		obj.ScanResult.ScanState = pb.SkillRevision_ScanResult_RUNNING
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *AgentRegistryServer) DeleteSkillRevision(ctx context.Context, req *pb.DeleteSkillRevisionRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseSkillRevisionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.SkillRevision{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, &pb.SkillRevision{}); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(time.Now()),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *AgentRegistryServer) ListSkillRevisions(ctx context.Context, req *pb.ListSkillRevisionsRequest) (*pb.ListSkillRevisionsResponse, error) {
	parentSkill, err := s.parseSkillName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListSkillRevisionsResponse{}
	findPrefix := parentSkill.String() + "/revisions/"
	kind := (&pb.SkillRevision{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		item := obj.(*pb.SkillRevision)
		response.SkillRevisions = append(response.SkillRevisions, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func extractFrontmatter(archiveBytes []byte) (*pb.Frontmatter, error) {
	zr, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == "SKILL.md" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, err
			}
			return parseSkillFrontmatter(string(data))
		}
	}
	return nil, nil
}

func parseSkillFrontmatter(content string) (*pb.Frontmatter, error) {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, nil
	}
	endIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			endIdx = i
			break
		}
	}
	if endIdx == -1 {
		return nil, nil
	}
	yamlStr := strings.Join(lines[1:endIdx], "\n")
	var raw struct {
		Name          string            `json:"name"`
		Description   string            `json:"description"`
		License       string            `json:"license"`
		Compatibility string            `json:"compatibility"`
		Metadata      map[string]string `json:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(yamlStr), &raw); err != nil {
		return nil, err
	}
	return &pb.Frontmatter{
		Name:          raw.Name,
		Description:   raw.Description,
		License:       raw.License,
		Compatibility: raw.Compatibility,
		Metadata:      raw.Metadata,
	}, nil
}
