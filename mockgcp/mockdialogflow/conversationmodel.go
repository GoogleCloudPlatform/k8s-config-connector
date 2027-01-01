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

package mockdialogflow

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"

	pb_v2 "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type conversationModelsServer struct {
	*MockService
	pb_v2.UnimplementedConversationModelsServer
}

type conversationModelName struct {
	Project           *projects.ProjectData
	Location          string
	ConversationModel string
}

func (n *conversationModelName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/conversationModels/%s", n.Project.ID, n.Location, n.ConversationModel)
}

func (s *MockService) parseConversationModelName(name string) (*conversationModelName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "conversationModels" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &conversationModelName{
			Project:           project,
			Location:          tokens[3],
			ConversationModel: tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/conversationModels/{conversationModel}", name)
}

func (s *MockService) parseConversationModelParent(parent string) (*conversationModelName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &conversationModelName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}", parent)
}

func (s *conversationModelsServer) GetConversationModel(ctx context.Context, req *pb_v2.GetConversationModelRequest) (*pb_v2.ConversationModel, error) {
	name, err := s.parseConversationModelName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb_v2.ConversationModel{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "ConversationModel %s not found in projects/%s/locations/%s.", name.ConversationModel, name.Project.ID, name.Location)
		}
		return nil, err
	}

	return obj, nil
}

func (s *conversationModelsServer) CreateConversationModel(ctx context.Context, req *pb_v2.CreateConversationModelRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseConversationModelParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	modelID := ""
	if req.GetConversationModel().GetName() != "" {
		parsedName, err := s.parseConversationModelName(req.GetConversationModel().GetName())
		if err == nil && parsedName.ConversationModel != "" {
			modelID = parsedName.ConversationModel
		}
	}
	if modelID == "" {
		n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "%v", err)
		}
		modelID = base64.RawURLEncoding.EncodeToString([]byte(n.String()))
	}

	parent.ConversationModel = modelID
	fqn := parent.String()

	obj := proto.Clone(req.GetConversationModel()).(*pb_v2.ConversationModel)
	obj.Name = fqn
	obj.CreateTime = timestamppb.Now()
	obj.State = pb_v2.ConversationModel_DEPLOYED
	obj.SatisfiesPzi = proto.Bool(false)
	obj.SatisfiesPzs = proto.Bool(false)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", parent.Project.ID, parent.Location)
	metadata := &pb_v2.CreateConversationModelOperationMetadata{
		ConversationModel: fqn,
		State:             pb_v2.CreateConversationModelOperationMetadata_SUCCEEDED,
		CreateTime:        obj.CreateTime,
		DoneTime:          obj.CreateTime,
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *conversationModelsServer) ListConversationModels(ctx context.Context, req *pb_v2.ListConversationModelsRequest) (*pb_v2.ListConversationModelsResponse, error) {
	parent, err := s.parseConversationModelParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%s/locations/%s/conversationModels/", parent.Project.ID, parent.Location)

	response := &pb_v2.ListConversationModelsResponse{}
	modelKind := (&pb_v2.ConversationModel{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, modelKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb_v2.ConversationModel)
		response.ConversationModels = append(response.ConversationModels, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *conversationModelsServer) DeleteConversationModel(ctx context.Context, req *pb_v2.DeleteConversationModelRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseConversationModelName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &pb_v2.ConversationModel{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "ConversationModel %s not found in projects/%s/locations/%s.", name.ConversationModel, name.Project.ID, name.Location)
		}
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb_v2.DeleteConversationModelOperationMetadata{
		ConversationModel: fqn,
		CreateTime:        timestamppb.Now(),
		DoneTime:          timestamppb.Now(),
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func RegisterConversationModelsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := pb_v2.NewConversationModelsClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	for _, prefix := range []string{"/v2", "/v2beta1"} {
		// POST {prefix}/{parent=projects/*/locations/*}/conversationModels
		createPath := prefix + "/{parent=projects/*/locations/*}/conversationModels"
		if err := mux.HandlePath("POST", createPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.CreateConversationModelRequest{}
			protoReq.Parent = pathParams["parent"]

			newReader, berr := utilities.IOReaderFactory(r.Body)
			if berr != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
				return
			}
			protoReq.ConversationModel = &pb_v2.ConversationModel{}
			if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.ConversationModel); err != nil && err != io.EOF {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
				return
			}

			op, err := client.CreateConversationModel(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, op, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// GET {prefix}/{name=projects/*/locations/*/conversationModels/*}
		getPath := prefix + "/{name=projects/*/locations/*/conversationModels/*}"
		if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.GetConversationModelRequest{
				Name: pathParams["name"],
			}

			obj, err := client.GetConversationModel(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, obj, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// GET {prefix}/{parent=projects/*/locations/*}/conversationModels
		listPath := prefix + "/{parent=projects/*/locations/*}/conversationModels"
		if err := mux.HandlePath("GET", listPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.ListConversationModelsRequest{
				Parent: pathParams["parent"],
			}

			resp, err := client.ListConversationModels(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, resp, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// DELETE {prefix}/{name=projects/*/locations/*/conversationModels/*}
		deletePath := prefix + "/{name=projects/*/locations/*/conversationModels/*}"
		if err := mux.HandlePath("DELETE", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.DeleteConversationModelRequest{
				Name: pathParams["name"],
			}

			op, err := client.DeleteConversationModel(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, op, forwardResponseOptions...)
		}); err != nil {
			return err
		}
	}

	return nil
}
