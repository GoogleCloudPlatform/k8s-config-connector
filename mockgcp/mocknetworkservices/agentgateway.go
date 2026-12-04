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
// proto.service: google.cloud.networkservices.v1.NetworkServices
// proto.message: google.cloud.networkservices.v1.AgentGateway

package mocknetworkservices

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

func (s *MockService) RegisterAgentGatewayHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := pb.NewNetworkServicesClient(conn)

	writeError := func(w http.ResponseWriter, err error) {
		st := status.Convert(err)
		httpStatusCode := runtime.HTTPStatusFromCode(st.Code())
		w.Header().Set("Content-Type", "application/json; charset=UTF-8")
		w.WriteHeader(httpStatusCode)
		statusStr := st.Code().String()
		if st.Code() == codes.NotFound {
			statusStr = "NOT_FOUND"
		} else if st.Code() == codes.InvalidArgument {
			statusStr = "INVALID_ARGUMENT"
		}
		resp := map[string]any{
			"error": map[string]any{
				"code":    httpStatusCode,
				"message": st.Message(),
				"status":  statusStr,
			},
		}
		b, _ := json.Marshal(resp)
		w.Write(b)
	}

	if err := mux.HandlePath("GET", "/v1/{name=projects/*/locations/*/agentGateways/*}", func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		name := pathParams["name"]
		req := &pb.GetAgentGatewayRequest{Name: name}
		resp, err := client.GetAgentGateway(ctx, req)
		if err != nil {
			writeError(w, err)
			return
		}
		b, err := httpmux.MarshalAsJSONReq(r, resp)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(b)
	}); err != nil {
		return err
	}

	if err := mux.HandlePath("POST", "/v1/{parent=projects/*/locations/*}/agentGateways", func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		parent := pathParams["parent"]
		agentGatewayID := r.URL.Query().Get("agentGatewayId")

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ag := &pb.AgentGateway{}
		if len(body) > 0 {
			if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, ag); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		req := &pb.CreateAgentGatewayRequest{
			Parent:         parent,
			AgentGatewayId: agentGatewayID,
			AgentGateway:   ag,
		}
		op, err := client.CreateAgentGateway(ctx, req)
		if err != nil {
			writeError(w, err)
			return
		}
		b, err := httpmux.MarshalAsJSONReq(r, op)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(b)
	}); err != nil {
		return err
	}

	if err := mux.HandlePath("PATCH", "/v1/{name=projects/*/locations/*/agentGateways/*}", func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		name := pathParams["name"]
		updateMaskStr := r.URL.Query().Get("updateMask")
		var updateMask *fieldmaskpb.FieldMask
		if updateMaskStr != "" {
			updateMask = &fieldmaskpb.FieldMask{Paths: strings.Split(updateMaskStr, ",")}
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ag := &pb.AgentGateway{}
		if len(body) > 0 {
			if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, ag); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		if ag.Name == "" {
			ag.Name = name
		}
		req := &pb.UpdateAgentGatewayRequest{
			UpdateMask:   updateMask,
			AgentGateway: ag,
		}
		op, err := client.UpdateAgentGateway(ctx, req)
		if err != nil {
			writeError(w, err)
			return
		}
		b, err := httpmux.MarshalAsJSONReq(r, op)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(b)
	}); err != nil {
		return err
	}

	if err := mux.HandlePath("DELETE", "/v1/{name=projects/*/locations/*/agentGateways/*}", func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		name := pathParams["name"]
		req := &pb.DeleteAgentGatewayRequest{Name: name}
		op, err := client.DeleteAgentGateway(ctx, req)
		if err != nil {
			writeError(w, err)
			return
		}
		b, err := httpmux.MarshalAsJSONReq(r, op)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(b)
	}); err != nil {
		return err
	}

	return nil
}

func (s *NetworkServicesServer) GetAgentGateway(ctx context.Context, req *pb.GetAgentGatewayRequest) (*pb.AgentGateway, error) {
	name, err := s.parseAgentGatewayName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.AgentGateway{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *NetworkServicesServer) CreateAgentGateway(ctx context.Context, req *pb.CreateAgentGatewayRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/agentGateways/" + req.AgentGatewayId
	name, err := s.parseAgentGatewayName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.Clone(req.AgentGateway).(*pb.AgentGateway)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = "abcdef0123A="

	if obj.GetGoogleManaged() != nil {
		obj.AgentGatewayCard = &pb.AgentGateway_AgentGatewayOutputCard{
			MtlsEndpoint: fmt.Sprintf("projects/b7ff43a2c47dbc2efp-tp/regions/%s/serviceAttachments/unitkind1-swp-mtls-psc-sa", name.Location),
			RootCertificates: []string{
				"-----BEGIN CERTIFICATE-----\nMIIDwzCCAqugAwIBAgITOPuJNql/ecfN7SOwIgerLUiXEjANBgkqhkiG9w0BAQsF\nADBfMSUwIwYDVQQKExxHb29nbGUgQ2xvdWQgTWFuYWdlZCBTZXJ2aWNlMTYwNAYD\nVQQDEy1BZ2VudCBHYXRld2F5IFRMUyBJbnNwZWN0aW9uIENBICh1cy1jZW50cmFs\nMSkwHhcNMjYxMTI5MTE1MTEwWhcNMzYxMTI2MTE1MTA5WjBfMSUwIwYDVQQKExxH\nb29nbGUgQ2xvdWQgTWFuYWdlZCBTZXJ2aWNlMTYwNAYDVQQDEy1BZ2VudCBHYXRl\nd2F5IFRMUyBJbnNwZWN0aW9uIENBICh1cy1jZW50cmFsMSkwggEiMA0GCSqGSIb3\nDQEBAQUAA4IBDwAwggEKAoIBAQDAaoJqVONccDxE+tRAlLPF79LiUGlESHx08+tq\n0JujjnD6zHfILgBV8JMAF32yicq3Twf7/kihk5Ycw4n9uwKYS440BZ1HiGMWg6sK\nsnT5Dvzad2MInCwmCJxgYdK2n9fgFvS/LuaYiP929WLTTM9ufulSnRhHbwE4q5Ao\nCwrqEEQwRFUT1kq//a/0+g7gcFb/aa0k3NywXcIGE2l6GO0NB5AdKnTvQxUEGnax\nfpCHIQ+EvviCjtwo/72o+cpChOuWZJ03Q863HDaL7HGxV/UpLZM2iRF5ZLUoNl7Q\nuARQXmxZRhLZL3KWcglaJCszAxkhEkdFmHUpl/5pYYiMrpolAgMBAAGjeDB2MA4G\nA1UdDwEB/wQEAwIBJjATBgNVHSUEDDAKBggrBgEFBQcDATAPBgNVHRMBAf8EBTAD\nAQH/MB0GA1UdDgQWBBTJeSGP8gMNYFfWgbLecA+Y/8idDzAfBgNVHSMEGDAWgBTJ\neSGP8gMNYFfWgbLecA+Y/8idDzANBgkqhkiG9w0BAQsFAAOCAQEAbH4ONDJvoy8g\nhU7a9OpD5yVCx93eS3G8euTTbYopS5bUK7VUCQbEBlVXHKJ7DFWtWkfcj+JFY6FJ\nC5JQSCrUIqrnRB8tnnT0UqZbh8rVJRQVZnt09qY6gd3tj/X8w5jRKtusuz4ki1D6\niqzbo48tYIPX323p8TI6VJ+w0wIYKkcEeZ+0A00vBwyKS1HHkKyN6+UW1KIJ7sfG\nEbUChzXbP3lJvVofT2PzgfpbNINmWIKgIbR948rttaaZRcA21cGiOdNO8yxcNh8E\nqA304XWUoCo/0IqeEsCDoV7ntViUJjvURy0UaqB94q01a4HN/4GQwK4O4U/qw7mq\nSgzMrwFhhw==\n-----END CERTIFICATE-----\n",
			},
			ServiceExtensionsServiceAccount: "service-136301643790@gcp-sa-dep.iam.gserviceaccount.com",
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		result := proto.Clone(obj)
		return result, nil
	})
}

func (s *NetworkServicesServer) UpdateAgentGateway(ctx context.Context, req *pb.UpdateAgentGatewayRequest) (*longrunningpb.Operation, error) {
	reqName := req.GetAgentGateway().GetName()

	name, err := s.parseAgentGatewayName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AgentGateway{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		now := time.Now()
		req.AgentGateway.CreateTime = obj.CreateTime
		req.AgentGateway.UpdateTime = timestamppb.New(now)
		req.AgentGateway.Name = obj.Name
		req.AgentGateway.AgentGatewayCard = obj.AgentGatewayCard
		obj = req.AgentGateway
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = req.GetAgentGateway().GetLabels()
			case "description":
				obj.Description = req.GetAgentGateway().GetDescription()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
			}
		}
		obj.UpdateTime = timestamppb.New(time.Now())
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		result := proto.Clone(obj)
		return result, nil
	})
}

func (s *NetworkServicesServer) DeleteAgentGateway(ctx context.Context, req *pb.DeleteAgentGatewayRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseAgentGatewayName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.AgentGateway{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := time.Now()
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v1",
	}
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())

		result := &emptypb.Empty{}
		return result, nil
	})
}

type agentGatewayName struct {
	Project          *projects.ProjectData
	Location         string
	AgentGatewayName string
}

func (n *agentGatewayName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/agentGateways/" + n.AgentGatewayName
}

func (s *NetworkServicesServer) parseAgentGatewayName(name string) (*agentGatewayName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agentGateways" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &agentGatewayName{
			Project:          project,
			Location:         tokens[3],
			AgentGatewayName: tokens[5],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
