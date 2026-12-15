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

package mockbigquery

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
)

var reCreateModel = regexp.MustCompile("(?i)CREATE\\s+(?:OR\\s+REPLACE\\s+)?MODEL\\s+(?:`?([a-zA-Z0-9_-]+)`?\\.)?`?([a-zA-Z0-9_-]+)`?")

type jobsServer struct {
	*MockService
	pb.UnimplementedJobsServerServer
}

func (s *jobsServer) GetJob(ctx context.Context, req *pb.GetJobRequest) (*pb.Job, error) {
	name, err := s.buildJobName(req.GetProjectId(), req.GetJobId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Job{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			location := req.GetLocation()
			if location != "" {
				return nil, status.Errorf(codes.NotFound, "Not found: Job %s:%s.%s", name.Project.ID, location, name.JobID)
			}
			return nil, status.Errorf(codes.NotFound, "Not found: Job %s:%s", name.Project.ID, name.JobID)
		}
		return nil, err
	}

	return obj, nil
}

func (s *jobsServer) InsertJob(ctx context.Context, req *pb.InsertJobRequest) (*pb.Job, error) {
	job := req.GetJob()
	if job == nil {
		return nil, status.Errorf(codes.InvalidArgument, "job is required")
	}

	jobRef := job.GetJobReference()
	jobID := ""
	if jobRef != nil {
		jobID = jobRef.GetJobId()
	}
	if jobID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "jobId is required")
	}

	projectID := req.GetProjectId()
	if projectID == "" && jobRef != nil {
		projectID = jobRef.GetProjectId()
	}

	name, err := s.buildJobName(projectID, jobID)
	if err != nil {
		return nil, err
	}

	location := ""
	if jobRef != nil {
		location = jobRef.GetLocation()
	}
	if location == "" {
		location = "US"
	}

	now := time.Now()
	obj := proto.CloneOf(job)

	if obj.JobReference == nil {
		obj.JobReference = &pb.JobReference{}
	}
	obj.JobReference.ProjectId = PtrTo(name.Project.ID)
	obj.JobReference.JobId = PtrTo(name.JobID)
	obj.JobReference.Location = PtrTo(location)

	obj.Kind = PtrTo("bigquery#job")
	obj.Id = PtrTo(fmt.Sprintf("%s:%s.%s", name.Project.ID, location, name.JobID))
	obj.SelfLink = PtrTo(fmt.Sprintf("https://bigquery.googleapis.com/bigquery/v2/projects/%s/jobs/%s?location=%s", name.Project.ID, name.JobID, location))
	obj.JobCreationReason = &pb.JobCreationReason{
		Code: PtrTo("REQUESTED"),
	}

	userEmail := fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Project.ID)
	obj.UserEmail = PtrTo(userEmail)
	obj.PrincipalSubject = PtrTo(fmt.Sprintf("serviceAccount:%s", userEmail))

	if obj.Status == nil {
		obj.Status = &pb.JobStatus{}
	}
	obj.Status.State = PtrTo("RUNNING")

	if obj.Configuration != nil && obj.Configuration.Query != nil {
		obj.Configuration.JobType = PtrTo("QUERY")

		queryStr := obj.Configuration.Query.GetQuery()
		if matches := reCreateModel.FindStringSubmatch(queryStr); len(matches) == 3 {
			datasetID := matches[1]
			if datasetID == "" && obj.Configuration.Query.DefaultDataset != nil {
				datasetID = obj.Configuration.Query.DefaultDataset.GetDatasetId()
			}
			modelID := matches[2]

			if datasetID != "" && modelID != "" {
				obj.Configuration.Query.DestinationTable = &pb.TableReference{
					ProjectId: PtrTo(name.Project.ID),
					DatasetId: PtrTo(datasetID),
					TableId:   PtrTo(modelID),
				}

				if obj.Statistics == nil {
					obj.Statistics = &pb.JobStatistics{}
				}
				obj.Statistics.CreationTime = PtrTo(now.UnixMilli())
				obj.Statistics.StartTime = PtrTo(now.UnixMilli())
				obj.Statistics.Query = &pb.JobStatistics2{
					StatementType: PtrTo("CREATE_MODEL"),
				}

				// Create the model in storage
				modelName, err := s.buildModelName(name.Project.ID, datasetID, modelID)
				if err == nil {
					model := &pb.Model{
						ModelReference: &pb.ModelReference{
							ProjectId: PtrTo(name.Project.ID),
							DatasetId: PtrTo(datasetID),
							ModelId:   PtrTo(modelID),
						},
						ModelType:        PtrTo("LINEAR_REGRESSION"),
						Location:         PtrTo(location),
						CreationTime:     PtrTo(now.UnixMilli()),
						LastModifiedTime: PtrTo(now.UnixMilli()),
						FeatureColumns: []*pb.StandardSqlField{
							{
								Name: PtrTo("f1"),
								Type: &pb.StandardSqlDataType{
									TypeKind: PtrTo("FLOAT64"),
								},
							},
						},
						LabelColumns: []*pb.StandardSqlField{
							{
								Name: PtrTo("predicted_label"),
								Type: &pb.StandardSqlDataType{
									TypeKind: PtrTo("FLOAT64"),
								},
							},
						},
					}
					model.Etag = PtrTo(computeEtag(model))
					existing := &pb.Model{}
					if err := s.storage.Get(ctx, modelName.String(), existing); err == nil {
						_ = s.storage.Update(ctx, modelName.String(), model)
					} else {
						_ = s.storage.Create(ctx, modelName.String(), model)
					}
				}
			}
		}
	}

	obj.Etag = PtrTo(computeEtag(obj))

	fqn := name.String()
	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

type jobName struct {
	Project *projects.ProjectData
	JobID   string
}

func (n *jobName) String() string {
	return "projects/" + n.Project.ID + "/jobs/" + n.JobID
}

func (s *MockService) buildJobName(projectName string, jobID string) (*jobName, error) {
	project, err := s.Projects.GetProjectByID(projectName)
	if err != nil {
		return nil, err
	}

	return &jobName{
		Project: project,
		JobID:   jobID,
	}, nil
}
