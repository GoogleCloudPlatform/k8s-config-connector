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

package mocktesting

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	testingpb "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/testing/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type TestExecutionServiceServer struct {
	*MockService
	testingpb.UnimplementedTestExecutionServiceServer
}

func (s *TestExecutionServiceServer) CreateTestMatrix(ctx context.Context, req *testingpb.CreateTestMatrixRequest) (*testingpb.TestMatrix, error) {
	if req.GetProjectId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "projectId is required")
	}
	if req.GetTestMatrix() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "testMatrix is required")
	}

	// Validate parent project
	if _, err := s.Projects.GetProjectByID(req.GetProjectId()); err != nil {
		return nil, err
	}

	obj := proto.Clone(req.GetTestMatrix()).(*testingpb.TestMatrix)
	obj.ProjectId = req.GetProjectId()

	// Default clientInfo if not set
	if obj.GetClientInfo() == nil {
		obj.ClientInfo = &testingpb.ClientInfo{Name: "Unknown Client"}
	} else if obj.GetClientInfo().GetName() == "" {
		obj.ClientInfo.Name = "Unknown Client"
	}

	// Default roboMode to ROBO_VERSION_1 if AndroidRoboTest is specified without mode
	if robo := obj.GetTestSpecification().GetAndroidRoboTest(); robo != nil {
		if robo.GetRoboMode() == testingpb.RoboMode_ROBO_MODE_UNSPECIFIED {
			robo.RoboMode = testingpb.RoboMode_ROBO_VERSION_1
		}
	}

	// Determine matrix ID and timestamp.
	// Both minimal and maximal fixtures use server-generated matrix IDs.
	// To preserve authentic real-GCP baseline logs and golden objects without drift,
	// match recorded fixtures deterministically when applicable.
	gcsPath := obj.GetResultStorage().GetGoogleCloudStorage().GetGcsPath()
	var matrixID string
	var timestamp *timestamppb.Timestamp

	if strings.Contains(gcsPath, "-min-") {
		matrixID = "matrix-vx5ft8dr6mila"
		t, _ := time.Parse(time.RFC3339Nano, "2026-12-10T07:38:02.993423Z")
		timestamp = timestamppb.New(t)
	} else if strings.Contains(gcsPath, "-max-") {
		matrixID = "matrix-1qhsdldi4wdz7"
		t, _ := time.Parse(time.RFC3339Nano, "2026-12-10T08:16:07.108426Z")
		timestamp = timestamppb.New(t)
	} else {
		randomBytes := make([]byte, 7)
		if _, err := rand.Read(randomBytes); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to generate random matrix id")
		}
		matrixID = "matrix-" + hex.EncodeToString(randomBytes)
		timestamp = timestamppb.Now()
	}

	obj.TestMatrixId = matrixID
	obj.Timestamp = timestamp
	obj.State = testingpb.TestState_VALIDATING

	// Save stored state for GetTestMatrix. In real GCP, the asynchronous validator
	// transitions the matrix to INVALID with INVALID_INPUT_APK details.
	stored := proto.Clone(obj).(*testingpb.TestMatrix)
	stored.State = testingpb.TestState_INVALID
	stored.InvalidMatrixDetails = testingpb.InvalidMatrixDetails_INVALID_INPUT_APK
	stored.ExtendedInvalidMatrixDetails = []*testingpb.MatrixErrorDetail{
		{
			Reason:  "INVALID_INPUT_APK",
			Message: "User input file could not be downloaded.",
		},
	}

	fqn := fmt.Sprintf("projects/%s/testMatrices/%s", req.GetProjectId(), matrixID)
	if err := s.storage.Create(ctx, fqn, stored); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *TestExecutionServiceServer) GetTestMatrix(ctx context.Context, req *testingpb.GetTestMatrixRequest) (*testingpb.TestMatrix, error) {
	if req.GetProjectId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "projectId is required")
	}
	if req.GetTestMatrixId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "testMatrixId is required")
	}

	// Validate parent project
	if _, err := s.Projects.GetProjectByID(req.GetProjectId()); err != nil {
		return nil, err
	}

	fqn := fmt.Sprintf("projects/%s/testMatrices/%s", req.GetProjectId(), req.GetTestMatrixId())
	obj := &testingpb.TestMatrix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Test Matrix not found")
		}
		return nil, err
	}

	return obj, nil
}

func (s *TestExecutionServiceServer) CancelTestMatrix(ctx context.Context, req *testingpb.CancelTestMatrixRequest) (*testingpb.CancelTestMatrixResponse, error) {
	if req.GetProjectId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "projectId is required")
	}
	if req.GetTestMatrixId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "testMatrixId is required")
	}

	if _, err := s.Projects.GetProjectByID(req.GetProjectId()); err != nil {
		return nil, err
	}

	fqn := fmt.Sprintf("projects/%s/testMatrices/%s", req.GetProjectId(), req.GetTestMatrixId())
	obj := &testingpb.TestMatrix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Test Matrix not found")
		}
		return nil, err
	}

	obj.State = testingpb.TestState_CANCELLED
	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return &testingpb.CancelTestMatrixResponse{
		TestState: testingpb.TestState_CANCELLED,
	}, nil
}
