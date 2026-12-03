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

package mockdlp

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type dlpJobName struct {
	Project  *projects.ProjectData
	Location string
	DlpJobID string
}

func (n *dlpJobName) String() string {
	if n.Location != "" {
		return "projects/" + n.Project.ID + "/locations/" + n.Location + "/dlpJobs/" + n.DlpJobID
	}
	return "projects/" + n.Project.ID + "/dlpJobs/" + n.DlpJobID
}

func (s *dlpServiceServer) parseDlpJobName(name string) (*dlpJobName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "dlpJobs" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &dlpJobName{
			Project:  project,
			Location: tokens[3],
			DlpJobID: tokens[5],
		}, nil
	}
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "dlpJobs" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &dlpJobName{
			Project:  project,
			Location: "",
			DlpJobID: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/dlpJobs/<jobID>",
		name,
	)
}

func (s *dlpServiceServer) CreateDlpJob(ctx context.Context, req *pb.CreateDlpJobRequest) (*pb.DlpJob, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	jobID := req.GetJobId()
	var jobType pb.DlpJobType
	switch {
	case req.GetInspectJob() != nil:
		jobType = pb.DlpJobType_INSPECT_JOB
		if jobID == "" {
			jobID = fmt.Sprintf("i-%d", time.Now().UnixNano())
		} else if !strings.HasPrefix(jobID, "i-") {
			jobID = "i-" + jobID
		}
	case req.GetRiskJob() != nil:
		jobType = pb.DlpJobType_RISK_ANALYSIS_JOB
		if jobID == "" {
			jobID = fmt.Sprintf("r-%d", time.Now().UnixNano())
		} else if !strings.HasPrefix(jobID, "r-") {
			jobID = "r-" + jobID
		}
	default:
		return nil, status.Errorf(codes.InvalidArgument, "either inspect_job or risk_job must be specified")
	}

	name := &dlpJobName{
		Project:  parent.Project,
		Location: parent.Location,
		DlpJobID: jobID,
	}
	fqn := name.String()

	obj := &pb.DlpJob{
		Name:  fqn,
		Type:  jobType,
		State: pb.DlpJob_PENDING,
	}

	if req.GetInspectJob() != nil {
		inspectJobConfig := proto.Clone(req.GetInspectJob()).(*pb.InspectJobConfig)
		obj.Details = &pb.DlpJob_InspectDetails{
			InspectDetails: &pb.InspectDataSourceDetails{
				RequestedOptions: &pb.InspectDataSourceDetails_RequestedOptions{
					JobConfig: inspectJobConfig,
				},
			},
		}
	} else if req.GetRiskJob() != nil {
		riskJobConfig := proto.Clone(req.GetRiskJob()).(*pb.RiskAnalysisJobConfig)
		obj.Details = &pb.DlpJob_RiskDetails{
			RiskDetails: &pb.AnalyzeDataSourceRiskDetails{
				RequestedOptions: &pb.AnalyzeDataSourceRiskDetails_RequestedRiskAnalysisOptions{
					JobConfig: riskJobConfig,
				},
			},
		}
	}

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.LastModified = now

	populateDefaultsForDlpJob(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *dlpServiceServer) GetDlpJob(ctx context.Context, req *pb.GetDlpJobRequest) (*pb.DlpJob, error) {
	name, err := s.parseDlpJobName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.DlpJob{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Job %s not found", fqn)
		}
		return nil, err
	}

	populateDefaultsForDlpJob(obj)
	return obj, nil
}

func (s *dlpServiceServer) DeleteDlpJob(ctx context.Context, req *pb.DeleteDlpJobRequest) (*emptypb.Empty, error) {
	name, err := s.parseDlpJobName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.DlpJob{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Job %s not found", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *dlpServiceServer) ListDlpJobs(ctx context.Context, req *pb.ListDlpJobsRequest) (*pb.ListDlpJobsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListDlpJobsResponse{}
	findPrefix := parent.String() + "/dlpJobs/"

	jobKind := (&pb.DlpJob{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, jobKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		job := obj.(*pb.DlpJob)
		populateDefaultsForDlpJob(job)
		response.Jobs = append(response.Jobs, job)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func populateDefaultsForDlpJob(obj *pb.DlpJob) {
	if obj.State == pb.DlpJob_JOB_STATE_UNSPECIFIED {
		obj.State = pb.DlpJob_PENDING
	}
	if inspectDetails := obj.GetInspectDetails(); inspectDetails != nil {
		if inspectDetails.RequestedOptions == nil {
			inspectDetails.RequestedOptions = &pb.InspectDataSourceDetails_RequestedOptions{}
		}
		if inspectDetails.RequestedOptions.SnapshotInspectTemplate == nil {
			inspectDetails.RequestedOptions.SnapshotInspectTemplate = &pb.InspectTemplate{}
		}
		if inspectDetails.Result == nil {
			inspectDetails.Result = &pb.InspectDataSourceDetails_Result{}
		}
		if inspectDetails.RequestedOptions.JobConfig != nil && inspectDetails.RequestedOptions.JobConfig.InspectConfig != nil {
			if inspectDetails.RequestedOptions.JobConfig.InspectConfig.Limits == nil {
				inspectDetails.RequestedOptions.JobConfig.InspectConfig.Limits = &pb.InspectConfig_FindingLimits{}
			}
		}
	}
}
