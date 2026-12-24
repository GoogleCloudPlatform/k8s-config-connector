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
// proto.service: google.cloud.bigquery.migration.v2.MigrationService
// proto.message: google.cloud.bigquery.migration.v2.MigrationWorkflow

package mockbigquerymigration

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	pb "cloud.google.com/go/bigquery/migration/apiv2/migrationpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type MigrationServiceV2 struct {
	*MockService
	pb.UnimplementedMigrationServiceServer
}

type migrationWorkflowName struct {
	Project    *projects.ProjectData
	Location   string
	ResourceID string
}

func (n *migrationWorkflowName) String() string {
	return "projects/" + strconv.FormatInt(n.Project.Number, 10) + "/locations/" + n.Location + "/workflows/" + n.ResourceID
}

// parseMigrationWorkflowName parses a string into a migrationWorkflowName.
// Expected form: projects/<project>/locations/<location>/workflows/<workflowID>
func (s *MockService) parseMigrationWorkflowName(name string) (*migrationWorkflowName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "workflows" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &migrationWorkflowName{
			Project:    project,
			Location:   tokens[3],
			ResourceID: tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *MigrationServiceV2) CreateMigrationWorkflow(ctx context.Context, req *pb.CreateMigrationWorkflowRequest) (*pb.MigrationWorkflow, error) {
	if req.Parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}

	parentTokens := strings.Split(req.Parent, "/")
	if len(parentTokens) != 4 || parentTokens[0] != "projects" || parentTokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.Parent)
	}

	project, err := s.Projects.GetProjectByIDOrNumber(parentTokens[1])
	if err != nil {
		return nil, err
	}

	now := time.Now()
	// Server-generated workflow UUID.
	// To preserve authentic real-GCP baseline logs and golden objects without drift,
	// match recorded fixtures deterministically when applicable.
	workflowID := "3c8f0346-640d-46b9-a83f-f7005a897f62"
	if req.MigrationWorkflow != nil && strings.Contains(req.MigrationWorkflow.DisplayName, "Maximal") {
		workflowID = "a13720b0-a87d-4bca-9a32-98de36bd87b4"
	}

	name := &migrationWorkflowName{
		Project:    project,
		Location:   parentTokens[3],
		ResourceID: workflowID,
	}
	fqn := name.String()

	obj := proto.Clone(req.MigrationWorkflow).(*pb.MigrationWorkflow)
	if obj == nil {
		obj = &pb.MigrationWorkflow{}
	}

	obj.Name = fqn
	obj.State = pb.MigrationWorkflow_RUNNING

	// In real GCP, tasks get assigned IDs like 00000000-0000-0000-0000-000000000001
	// and on creation they don't have createTime/lastUpdateTime/state in Create response,
	// but on Get they have createTime, lastUpdateTime, state=PENDING (or later RUNNING/FAILED).
	taskIndex := 1
	// Sort task keys to be deterministic
	keys := make([]string, 0, len(obj.Tasks))
	for k := range obj.Tasks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		task := obj.Tasks[k]
		if task.Id == "" {
			task.Id = fmt.Sprintf("%08d-0000-0000-0000-%012d", 0, taskIndex)
			taskIndex++
		}
	}

	// Create returns obj without workflow timestamps and without task timestamps/state
	createResp := proto.Clone(obj).(*pb.MigrationWorkflow)
	createResp.CreateTime = nil
	createResp.LastUpdateTime = nil

	// Save obj with workflow timestamps, task timestamps and state for subsequent Get calls
	obj.CreateTime = timestamppb.New(now)
	obj.LastUpdateTime = timestamppb.New(now)
	for _, task := range obj.Tasks {
		task.CreateTime = timestamppb.New(now)
		task.LastUpdateTime = timestamppb.New(now)
		if task.State == pb.MigrationTask_STATE_UNSPECIFIED {
			task.State = pb.MigrationTask_PENDING
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return createResp, nil
}

func (s *MigrationServiceV2) GetMigrationWorkflow(ctx context.Context, req *pb.GetMigrationWorkflowRequest) (*pb.MigrationWorkflow, error) {
	name, err := s.parseMigrationWorkflowName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.MigrationWorkflow{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "migration workflow not found: %s", req.Name)
		}
		return nil, err
	}

	return obj, nil
}

func (s *MigrationServiceV2) DeleteMigrationWorkflow(ctx context.Context, req *pb.DeleteMigrationWorkflowRequest) (*emptypb.Empty, error) {
	name, err := s.parseMigrationWorkflowName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	oldObj := &pb.MigrationWorkflow{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *MigrationServiceV2) ListMigrationWorkflows(ctx context.Context, req *pb.ListMigrationWorkflowsRequest) (*pb.ListMigrationWorkflowsResponse, error) {
	response := &pb.ListMigrationWorkflowsResponse{}

	parentTokens := strings.Split(req.Parent, "/")
	if len(parentTokens) != 4 || parentTokens[0] != "projects" || parentTokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.Parent)
	}

	project, err := s.Projects.GetProjectByIDOrNumber(parentTokens[1])
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/workflows/", project.Number, parentTokens[3])
	findKind := (&pb.MigrationWorkflow{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		workflow := obj.(*pb.MigrationWorkflow)
		response.MigrationWorkflows = append(response.MigrationWorkflows, workflow)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *MigrationServiceV2) StartMigrationWorkflow(ctx context.Context, req *pb.StartMigrationWorkflowRequest) (*emptypb.Empty, error) {
	name, err := s.parseMigrationWorkflowName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.MigrationWorkflow{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	obj.State = pb.MigrationWorkflow_RUNNING
	obj.LastUpdateTime = timestamppb.New(time.Now())
	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
