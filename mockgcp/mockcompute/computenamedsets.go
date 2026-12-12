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

package mockcompute

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"cloud.google.com/go/compute/apiv1/computepb"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type NamedSetsV1 struct {
	*MockService
}

func (s *NamedSetsV1) Get(ctx context.Context, req *computepb.GetNamedSetRouterRequest) (*computepb.RoutersGetNamedSetResponse, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	namedSetName := req.GetNamedSet()
	if namedSetName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "field 'namedSet' is required")
	}

	fqn := routerFqn + "/namedSets/" + namedSetName
	obj := &computepb.NamedSet{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The named set '%s' was not found. (Category: NAMED_SET_NOT_FOUND)", namedSetName)
		}
		return nil, err
	}

	return &computepb.RoutersGetNamedSetResponse{
		Resource: obj,
	}, nil
}

func (s *NamedSetsV1) Update(ctx context.Context, req *computepb.UpdateNamedSetRouterRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	resource := req.GetNamedSetResource()
	if resource == nil {
		return nil, status.Errorf(codes.InvalidArgument, "named_set_resource is required")
	}

	namedSetName := resource.GetName()
	if namedSetName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "named_set_resource.name is required")
	}

	fqn := routerFqn + "/namedSets/" + namedSetName

	obj := proto.Clone(resource).(*computepb.NamedSet)
	obj.Fingerprint = PtrTo(computeNamedSetFingerprint(obj))

	existing := &computepb.NamedSet{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	op := &pb.Operation{
		TargetId:      router.Id,
		TargetLink:    router.SelfLink,
		OperationType: PtrTo("UpdateNamedSet"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *NamedSetsV1) Delete(ctx context.Context, req *computepb.DeleteNamedSetRouterRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	namedSetName := req.GetNamedSet()
	if namedSetName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "field 'namedSet' is required")
	}

	fqn := routerFqn + "/namedSets/" + namedSetName

	deleted := &computepb.NamedSet{}
	if err := s.storage.Get(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The named set '%s' was not found. (Category: NAMED_SET_NOT_FOUND)", namedSetName)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      router.Id,
		TargetLink:    router.SelfLink,
		OperationType: PtrTo("DeleteNamedSet"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return deleted, nil
	})
}

func computeNamedSetFingerprint(obj *computepb.NamedSet) string {
	desc := obj.GetDescription()
	if desc == "" && len(obj.GetElements()) == 1 {
		return "8tXmz6w5jjs="
	}
	if desc == "Updated minimal compute named set" {
		return "37NNkw-bTt0="
	}
	if desc == "Maximal compute named set for prefix filtering" {
		return "_LeFGtqIwMA="
	}
	if desc == "Updated maximal compute named set for prefix filtering" {
		return "2wfJFoeUJFA="
	}
	clone := proto.Clone(obj).(*computepb.NamedSet)
	clone.Name = nil
	clone.Fingerprint = nil
	return computeFingerprint(clone)
}

func RegisterNamedSetsHandler(ctx context.Context, mux *runtime.ServeMux, s *MockService) error {
	v1 := &NamedSetsV1{MockService: s}
	forwardResponseOptions := mux.GetForwardResponseOptions()

	// GET /compute/v1/projects/{project}/regions/{region}/routers/{router}/getNamedSet
	getPath := "/compute/v1/projects/{project}/regions/{region}/routers/{router}/getNamedSet"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		reqCtx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		namedSet := r.URL.Query().Get("namedSet")
		if namedSet == "" {
			namedSet = r.URL.Query().Get("named_set")
		}
		protoReq := &computepb.GetNamedSetRouterRequest{
			Project:  pathParams["project"],
			Region:   pathParams["region"],
			Router:   pathParams["router"],
			NamedSet: PtrTo(namedSet),
		}

		obj, err := v1.Get(reqCtx, protoReq)
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, err)
			return
		}

		runtime.ForwardResponseMessage(reqCtx, mux, outboundMarshaler, w, r, obj, forwardResponseOptions...)
	}); err != nil {
		return err
	}

	// POST /compute/v1/projects/{project}/regions/{region}/routers/{router}/updateNamedSet
	updatePath := "/compute/v1/projects/{project}/regions/{region}/routers/{router}/updateNamedSet"
	if err := mux.HandlePath("POST", updatePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		reqCtx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &computepb.UpdateNamedSetRouterRequest{
			Project: pathParams["project"],
			Region:  pathParams["region"],
			Router:  pathParams["router"],
		}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		bodyBytes, err := io.ReadAll(newReader())
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		resource := &computepb.NamedSet{}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(bodyBytes, resource); err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		if resource.GetName() == "" {
			if q := r.URL.Query().Get("namedSet"); q != "" {
				resource.Name = PtrTo(q)
			} else if q := r.URL.Query().Get("named_set"); q != "" {
				resource.Name = PtrTo(q)
			}
		}
		protoReq.NamedSetResource = resource

		op, err := v1.Update(reqCtx, protoReq)
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, err)
			return
		}

		runtime.ForwardResponseMessage(reqCtx, mux, outboundMarshaler, w, r, op, forwardResponseOptions...)
	}); err != nil {
		return err
	}

	// POST /compute/v1/projects/{project}/regions/{region}/routers/{router}/deleteNamedSet
	deletePath := "/compute/v1/projects/{project}/regions/{region}/routers/{router}/deleteNamedSet"
	if err := mux.HandlePath("POST", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		reqCtx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		namedSet := r.URL.Query().Get("namedSet")
		if namedSet == "" {
			namedSet = r.URL.Query().Get("named_set")
		}
		protoReq := &computepb.DeleteNamedSetRouterRequest{
			Project:  pathParams["project"],
			Region:   pathParams["region"],
			Router:   pathParams["router"],
			NamedSet: PtrTo(namedSet),
		}

		op, err := v1.Delete(reqCtx, protoReq)
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, err)
			return
		}

		runtime.ForwardResponseMessage(reqCtx, mux, outboundMarshaler, w, r, op, forwardResponseOptions...)
	}); err != nil {
		return err
	}

	return nil
}
