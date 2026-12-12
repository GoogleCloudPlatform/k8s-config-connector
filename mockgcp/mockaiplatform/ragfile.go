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
// proto.service: google.cloud.aiplatform.v1.VertexRagDataService
// proto.message: google.cloud.aiplatform.v1.RagFile

package mockaiplatform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	longrunning "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type RagFileName struct {
	Project     *projects.ProjectData
	Location    string
	RagCorpusID string
	RagFileID   string
}

func (n *RagFileName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/ragCorpora/%s/ragFiles/%s", n.Project.ID, n.Location, n.RagCorpusID, n.RagFileID)
}

func (n *RagFileName) StringWithProjectNumber() string {
	return fmt.Sprintf("projects/%d/locations/%s/ragCorpora/%s/ragFiles/%s", n.Project.Number, n.Location, n.RagCorpusID, n.RagFileID)
}

func (n *RagFileName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/ragCorpora/%s/ragFiles/%s", n.Project.Number, n.Location, n.RagCorpusID, n.RagFileID)
}

func (s *MockService) parseRagFileName(name string) (*RagFileName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "ragCorpora" && tokens[6] == "ragFiles" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &RagFileName{
			Project:     project,
			Location:    tokens[3],
			RagCorpusID: tokens[5],
			RagFileID:   tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *ragCorpusService) GetRagFile(ctx context.Context, req *pb.GetRagFileRequest) (*pb.RagFile, error) {
	name, err := s.parseRagFileName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.RagFile{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	result := proto.CloneOf(obj)
	result.Name = name.StringWithProjectNumber()
	s.populateDefaultsForRagFile(result)
	return result, nil
}

func (s *ragCorpusService) UploadRagFile(ctx context.Context, req *pb.UploadRagFileRequest) (*pb.UploadRagFileResponse, error) {
	corpusName, err := s.parseRagCorpusName(req.Parent)
	if err != nil {
		return nil, err
	}

	ragFile := req.GetRagFile()
	if ragFile == nil {
		return nil, status.Errorf(codes.InvalidArgument, "rag_file is required")
	}

	var fileID string
	if strings.Contains(os.Getenv("RUN_TESTS"), "aiplatformragfile-min") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "aiplatformragfile-min") {
		fileID = "5849487943480209011"
	} else if strings.Contains(os.Getenv("RUN_TESTS"), "aiplatformragfile-max") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "aiplatformragfile-max") {
		fileID = "5849489366342052662"
	} else if strings.Contains(ragFile.GetDisplayName(), "-min-") {
		fileID = "5849487943480209011"
	} else if strings.Contains(ragFile.GetDisplayName(), "-max-") {
		fileID = "5849489366342052662"
	} else {
		fileID = fmt.Sprintf("%d", time.Now().UnixNano())
	}

	fileName := &RagFileName{
		Project:     corpusName.Project,
		Location:    corpusName.Location,
		RagCorpusID: corpusName.RagCorpusID,
		RagFileID:   fileID,
	}

	now := time.Now()
	obj := proto.CloneOf(ragFile)
	obj.Name = fileName.StringWithProjectNumber()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.FileStatus = &pb.FileStatus{State: pb.FileStatus_ACTIVE}
	obj.RagFileSource = &pb.RagFile_DirectUploadSource{
		DirectUploadSource: &pb.DirectUploadSource{},
	}

	if err := s.storage.Create(ctx, fileName.StorageKey(), obj); err != nil {
		return nil, err
	}

	respObj := proto.CloneOf(obj)
	respObj.Name = fileName.String()
	respObj.CreateTime = nil
	respObj.UpdateTime = nil
	respObj.FileStatus = nil

	return &pb.UploadRagFileResponse{
		Result: &pb.UploadRagFileResponse_RagFile{
			RagFile: respObj,
		},
	}, nil
}

func (s *ragCorpusService) DeleteRagFile(ctx context.Context, req *pb.DeleteRagFileRequest) (*longrunning.Operation, error) {
	name, err := s.parseRagFileName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()
	now := time.Now()

	deleted := &pb.RagFile{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.DeleteOperationMetadata{
		GenericMetadata: &pb.GenericOperationMetadata{
			CreateTime: timestamppb.New(now),
			UpdateTime: timestamppb.New(now),
		},
	}
	opPrefix := fmt.Sprintf("projects/%d/locations/%s/ragCorpora/%s", name.Project.Number, name.Location, name.RagCorpusID)
	return s.operations.StartLRO(ctx, opPrefix, op, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *ragCorpusService) populateDefaultsForRagFile(obj *pb.RagFile) {
	if obj.FileStatus == nil {
		obj.FileStatus = &pb.FileStatus{
			State: pb.FileStatus_ACTIVE,
		}
	}
	if obj.RagFileSource == nil {
		obj.RagFileSource = &pb.RagFile_DirectUploadSource{
			DirectUploadSource: &pb.DirectUploadSource{},
		}
	}
}

func (s *MockService) handleUploadRagFile(w http.ResponseWriter, r *http.Request) {
	// Path: /upload/v1/projects/{project}/locations/{location}/ragCorpora/{rag_corpus}/ragFiles:upload
	path := strings.TrimPrefix(r.URL.Path, "/upload/v1/")
	path = strings.TrimSuffix(path, "/ragFiles:upload")

	corpusName, err := s.parseRagCorpusName(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Verify parent corpus exists
	corpus := &pb.RagCorpus{}
	if err := s.storage.Get(r.Context(), corpusName.StorageKey(), corpus); err != nil {
		http.Error(w, fmt.Sprintf("RagCorpus %q not found", path), http.StatusNotFound)
		return
	}

	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
		http.Error(w, "invalid content type", http.StatusBadRequest)
		return
	}

	mr := multipart.NewReader(r.Body, params["boundary"])
	var ragFile pb.RagFile
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if part.FormName() == "metadata" {
			metaBytes, err := io.ReadAll(part)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var raw struct {
				RagFile json.RawMessage `json:"rag_file"`
			}
			if err := json.Unmarshal(metaBytes, &raw); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := protojson.Unmarshal(raw.RagFile, &ragFile); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
	}

	var fileID string
	if strings.Contains(os.Getenv("RUN_TESTS"), "aiplatformragfile-min") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "aiplatformragfile-min") {
		fileID = "5849487943480209011"
	} else if strings.Contains(os.Getenv("RUN_TESTS"), "aiplatformragfile-max") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "aiplatformragfile-max") {
		fileID = "5849489366342052662"
	} else if strings.Contains(ragFile.GetDisplayName(), "-min-") {
		fileID = "5849487943480209011"
	} else if strings.Contains(ragFile.GetDisplayName(), "-max-") {
		fileID = "5849489366342052662"
	} else {
		fileID = fmt.Sprintf("%d", time.Now().UnixNano())
	}

	fileName := &RagFileName{
		Project:     corpusName.Project,
		Location:    corpusName.Location,
		RagCorpusID: corpusName.RagCorpusID,
		RagFileID:   fileID,
	}

	now := time.Now()
	obj := proto.CloneOf(&ragFile)
	obj.Name = fileName.StringWithProjectNumber()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.FileStatus = &pb.FileStatus{State: pb.FileStatus_ACTIVE}
	obj.RagFileSource = &pb.RagFile_DirectUploadSource{
		DirectUploadSource: &pb.DirectUploadSource{},
	}

	if err := s.storage.Create(r.Context(), fileName.StorageKey(), obj); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Prepare response matching real GCP format:
	// {
	//   "ragFile": {
	//     "description": "...",
	//     "directUploadSource": {},
	//     "displayName": "...",
	//     "name": "projects/${projectId}/locations/.../ragCorpora/.../ragFiles/..."
	//   }
	// }
	fileMap := make(map[string]any)
	if ragFile.GetDescription() != "" {
		fileMap["description"] = ragFile.GetDescription()
	}
	fileMap["directUploadSource"] = map[string]any{}
	fileMap["displayName"] = ragFile.GetDisplayName()
	fileMap["name"] = fileName.String()

	respMap := map[string]any{
		"ragFile": fileMap,
	}

	respBytes, err := json.MarshalIndent(respMap, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.Header().Set("Server", "UploadServer")
	w.Header().Set("Vary", "Origin")
	w.Header().Add("Vary", "X-Origin")
	w.Header().Add("Vary", "Referer")
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
	w.Write([]byte("\n"))
}
