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

package mocksql

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	sqlpb "cloud.google.com/go/sql/apiv1/sqlpb"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/sql/v1beta4"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/util/uuid"
)

type sqlSslCertsV1Server struct {
	*MockService
	sqlpb.UnimplementedSqlSslCertsServiceServer
}

var (
	listCertsRegex = regexp.MustCompile(`^/v1/projects/([^/]+)/instances/([^/]+)/customerManagedCertificates$`)
	itemCertRegex  = regexp.MustCompile(`^/v1/projects/([^/]+)/instances/([^/]+)/customerManagedCertificates/([^/]+)$`)
)

func (s *sqlSslCertsV1Server) UpdateCustomerManagedCertificate(ctx context.Context, req *sqlpb.UpdateCustomerManagedCertificateRequest) (*sqlpb.Operation, error) {
	projectID := req.GetProject()
	instanceID := req.GetInstance()
	bundle := req.GetCertificateBundle()

	if projectID == "" || instanceID == "" || bundle == "" {
		return nil, status.Errorf(codes.InvalidArgument, "project, instance, and certificateBundle are required")
	}

	instanceName, err := s.buildInstanceName(projectID, instanceID)
	if err != nil {
		return nil, err
	}
	var instance pb.DatabaseInstance
	if err := s.storage.Get(ctx, instanceName.String(), &instance); err != nil {
		return nil, status.Errorf(codes.NotFound, "The Cloud SQL instance does not exist.")
	}

	projectID = instanceName.Project.ID
	fqn := fmt.Sprintf("projects/%s/instances/%s/customerManagedCertificates/%s", projectID, instanceID, bundle)

	existing := &sqlpb.CustomerManagedCertificateConfig{}
	err = s.storage.Get(ctx, fqn, existing)
	if err != nil && status.Code(err) != codes.NotFound {
		return nil, err
	}

	now := time.Now()
	opName := string(uuid.NewUUID())

	if status.Code(err) == codes.NotFound {
		if !req.GetAllowMissing() {
			return nil, status.Errorf(codes.NotFound, "Customer managed certificate bundle %q not found", bundle)
		}
		obj := proto.Clone(req.GetCustomerManagedCertificateConfig()).(*sqlpb.CustomerManagedCertificateConfig)
		if obj == nil {
			obj = &sqlpb.CustomerManagedCertificateConfig{}
		}
		obj.Bundle = bundle
		for _, cert := range obj.GetCustomerManagedCertificates() {
			if cert.FilePath == "" {
				cert.FilePath = fmt.Sprintf("certs/%s/%s.pem", bundle, strings.ToLower(cert.GetCertificateType().String()))
			}
		}
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, status.Errorf(codes.Internal, "error storing CustomerManagedCertificateConfig: %v", err)
		}
	} else {
		// Existing config found, update it
		obj := existing
		if req.GetUpdateMask() != nil && len(req.GetUpdateMask().GetPaths()) > 0 {
			for _, path := range req.GetUpdateMask().GetPaths() {
				switch path {
				case "intent":
					obj.Intent = req.GetCustomerManagedCertificateConfig().GetIntent()
				case "primary_dns_record":
					obj.PrimaryDnsRecord = req.GetCustomerManagedCertificateConfig().GetPrimaryDnsRecord()
				case "customer_managed_certificates":
					obj.CustomerManagedCertificates = req.GetCustomerManagedCertificateConfig().GetCustomerManagedCertificates()
				}
			}
		} else if req.GetCustomerManagedCertificateConfig() != nil {
			obj.Intent = req.GetCustomerManagedCertificateConfig().GetIntent()
			obj.PrimaryDnsRecord = req.GetCustomerManagedCertificateConfig().GetPrimaryDnsRecord()
			obj.CustomerManagedCertificates = req.GetCustomerManagedCertificateConfig().GetCustomerManagedCertificates()
		}
		for _, cert := range obj.GetCustomerManagedCertificates() {
			if cert.FilePath == "" {
				cert.FilePath = fmt.Sprintf("certs/%s/%s.pem", bundle, strings.ToLower(cert.GetCertificateType().String()))
			}
		}
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, status.Errorf(codes.Internal, "error updating CustomerManagedCertificateConfig: %v", err)
		}
	}

	op := &sqlpb.Operation{
		Kind:          "sql#operation",
		Name:          opName,
		Status:        sqlpb.Operation_DONE,
		OperationType: sqlpb.Operation_UPDATE,
		TargetProject: projectID,
		TargetId:      instanceID,
		TargetLink:    fmt.Sprintf("https://sqladmin.googleapis.com/v1/projects/%s/instances/%s", projectID, instanceID),
		SelfLink:      fmt.Sprintf("https://sqladmin.googleapis.com/v1/projects/%s/operations/%s", projectID, opName),
		InsertTime:    timestamppb.New(now),
		StartTime:     timestamppb.New(now),
		EndTime:       timestamppb.New(now),
	}

	opFqn := fmt.Sprintf("projects/%s/operations/%s", projectID, opName)
	v1beta4Op := &pb.Operation{
		Kind:          "sql#operation",
		Name:          opName,
		OperationType: pb.Operation_UPDATE,
		Status:        pb.Operation_DONE,
		TargetId:      instanceID,
		TargetProject: projectID,
		TargetLink:    fmt.Sprintf("https://sqladmin.googleapis.com/sql/v1beta4/projects/%s/instances/%s", projectID, instanceID),
		User:          "user@example.com",
		SelfLink:      fmt.Sprintf("https://sqladmin.googleapis.com/sql/v1beta4/%s", opFqn),
		InsertTime:    timestamppb.New(now),
		StartTime:     timestamppb.New(now),
		EndTime:       timestamppb.New(now),
	}
	if err := s.storage.Create(ctx, opFqn, v1beta4Op); err != nil {
		_ = s.storage.Update(ctx, opFqn, v1beta4Op)
	}

	return op, nil
}

func (s *sqlSslCertsV1Server) DeleteCustomerManagedCertificate(ctx context.Context, req *sqlpb.DeleteCustomerManagedCertificateRequest) (*sqlpb.Operation, error) {
	projectID := req.GetProject()
	instanceID := req.GetInstance()
	bundle := req.GetCertificateBundle()

	instanceName, err := s.buildInstanceName(projectID, instanceID)
	if err != nil {
		return nil, err
	}
	projectID = instanceName.Project.ID
	fqn := fmt.Sprintf("projects/%s/instances/%s/customerManagedCertificates/%s", projectID, instanceID, bundle)

	existing := &sqlpb.CustomerManagedCertificateConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Customer managed certificate bundle %q not found", bundle)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()
	opName := string(uuid.NewUUID())
	op := &sqlpb.Operation{
		Kind:          "sql#operation",
		Name:          opName,
		Status:        sqlpb.Operation_DONE,
		OperationType: sqlpb.Operation_DELETE,
		TargetProject: projectID,
		TargetId:      instanceID,
		TargetLink:    fmt.Sprintf("https://sqladmin.googleapis.com/v1/projects/%s/instances/%s", projectID, instanceID),
		SelfLink:      fmt.Sprintf("https://sqladmin.googleapis.com/v1/projects/%s/operations/%s", projectID, opName),
		InsertTime:    timestamppb.New(now),
		StartTime:     timestamppb.New(now),
		EndTime:       timestamppb.New(now),
	}

	opFqn := fmt.Sprintf("projects/%s/operations/%s", projectID, opName)
	v1beta4Op := &pb.Operation{
		Kind:          "sql#operation",
		Name:          opName,
		OperationType: pb.Operation_DELETE,
		Status:        pb.Operation_DONE,
		TargetId:      instanceID,
		TargetProject: projectID,
		TargetLink:    fmt.Sprintf("https://sqladmin.googleapis.com/sql/v1beta4/projects/%s/instances/%s", projectID, instanceID),
		User:          "user@example.com",
		SelfLink:      fmt.Sprintf("https://sqladmin.googleapis.com/sql/v1beta4/%s", opFqn),
		InsertTime:    timestamppb.New(now),
		StartTime:     timestamppb.New(now),
		EndTime:       timestamppb.New(now),
	}
	if err := s.storage.Create(ctx, opFqn, v1beta4Op); err != nil {
		_ = s.storage.Update(ctx, opFqn, v1beta4Op)
	}

	return op, nil
}

func (s *sqlSslCertsV1Server) ListCustomerManagedCertificates(ctx context.Context, req *sqlpb.ListCustomerManagedCertificatesRequest) (*sqlpb.ListCustomerManagedCertificatesResponse, error) {
	projectID := req.GetProject()
	instanceID := req.GetInstance()

	instanceName, err := s.buildInstanceName(projectID, instanceID)
	if err != nil {
		return nil, err
	}
	var instance pb.DatabaseInstance
	if err := s.storage.Get(ctx, instanceName.String(), &instance); err != nil {
		return nil, status.Errorf(codes.NotFound, "The Cloud SQL instance does not exist.")
	}

	projectID = instanceName.Project.ID
	prefix := fmt.Sprintf("projects/%s/instances/%s/customerManagedCertificates/", projectID, instanceID)
	var items []*sqlpb.CustomerManagedCertificateConfig
	kind := (&sqlpb.CustomerManagedCertificateConfig{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		items = append(items, obj.(*sqlpb.CustomerManagedCertificateConfig))
		return nil
	}); err != nil {
		return nil, err
	}

	return &sqlpb.ListCustomerManagedCertificatesResponse{
		CustomerManagedCertificates: items,
	}, nil
}

func (s *MockService) handleCustomerManagedCertificates(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	server := &sqlSslCertsV1Server{MockService: s}

	if matches := itemCertRegex.FindStringSubmatch(path); len(matches) == 4 {
		project := matches[1]
		instance := matches[2]
		bundle := matches[3]

		switch r.Method {
		case http.MethodPatch:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeJSONError(w, status.Errorf(codes.InvalidArgument, "reading body: %v", err))
				return
			}
			req := &sqlpb.UpdateCustomerManagedCertificateRequest{}
			unm := protojson.UnmarshalOptions{DiscardUnknown: true}
			if err := unm.Unmarshal(body, req); err != nil || req.GetCustomerManagedCertificateConfig() == nil {
				cfg := &sqlpb.CustomerManagedCertificateConfig{}
				if err2 := unm.Unmarshal(body, cfg); err2 == nil {
					req.CustomerManagedCertificateConfig = cfg
				}
			}
			req.Project = project
			req.Instance = instance
			req.CertificateBundle = bundle
			if r.URL.Query().Get("allowMissing") == "true" {
				req.AllowMissing = true
			}
			if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
				paths := strings.Split(maskStr, ",")
				req.UpdateMask = &fieldmaskpb.FieldMask{Paths: paths}
			}
			op, err := server.UpdateCustomerManagedCertificate(r.Context(), req)
			if err != nil {
				writeJSONError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			resBytes, _ := protojson.Marshal(op)
			w.Write(resBytes)
			return

		case http.MethodDelete:
			req := &sqlpb.DeleteCustomerManagedCertificateRequest{
				Project:           project,
				Instance:          instance,
				CertificateBundle: bundle,
			}
			op, err := server.DeleteCustomerManagedCertificate(r.Context(), req)
			if err != nil {
				writeJSONError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			resBytes, _ := protojson.Marshal(op)
			w.Write(resBytes)
			return

		case http.MethodGet:
			fqn := fmt.Sprintf("projects/%s/instances/%s/customerManagedCertificates/%s", project, instance, bundle)
			obj := &sqlpb.CustomerManagedCertificateConfig{}
			if err := s.storage.Get(r.Context(), fqn, obj); err != nil {
				writeJSONError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			resBytes, _ := protojson.Marshal(obj)
			w.Write(resBytes)
			return

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
	}

	if matches := listCertsRegex.FindStringSubmatch(path); len(matches) == 3 {
		project := matches[1]
		instance := matches[2]

		if r.Method == http.MethodGet {
			req := &sqlpb.ListCustomerManagedCertificatesRequest{
				Project:  project,
				Instance: instance,
			}
			resp, err := server.ListCustomerManagedCertificates(r.Context(), req)
			if err != nil {
				writeJSONError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			resBytes, _ := protojson.Marshal(resp)
			w.Write(resBytes)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.WriteHeader(http.StatusNotFound)
}

func writeJSONError(w http.ResponseWriter, err error) {
	s, ok := status.FromError(err)
	code := http.StatusInternalServerError
	message := err.Error()
	statusText := "INTERNAL"
	if ok {
		message = s.Message()
		switch s.Code() {
		case codes.NotFound:
			code = http.StatusNotFound
			statusText = "NOT_FOUND"
		case codes.InvalidArgument:
			code = http.StatusBadRequest
			statusText = "INVALID_ARGUMENT"
		case codes.AlreadyExists:
			code = http.StatusConflict
			statusText = "ALREADY_EXISTS"
		case codes.PermissionDenied:
			code = http.StatusForbidden
			statusText = "PERMISSION_DENIED"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	resp := map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
			"status":  statusText,
		},
	}
	_ = json.NewEncoder(w).Encode(resp)
}
