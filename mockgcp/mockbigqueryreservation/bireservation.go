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

package mockbigqueryreservation

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type biReservationName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *biReservationName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/biReservation", n.Project.Number, n.Location)
}

// parseBiReservationName parses a string into a biReservationName.
// The expected form is projects/<projectIdOrNumber>/locations/<location>/biReservation
func (s *MockService) parseBiReservationName(name string) (*biReservationName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "biReservation" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &biReservationName{
			Project:  project,
			Location: tokens[3],
		}
		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *ReservationV1) GetBiReservation(ctx context.Context, req *pb.GetBiReservationRequest) (*pb.BiReservation, error) {
	name, err := s.parseBiReservationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.BiReservation{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			now := time.Now()
			obj = &pb.BiReservation{
				Name:       fqn,
				UpdateTime: timestamppb.New(now),
				Size:       0,
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *ReservationV1) UpdateBiReservation(ctx context.Context, req *pb.UpdateBiReservationRequest) (*pb.BiReservation, error) {
	if req.GetBiReservation() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "bi_reservation is required")
	}

	name, err := s.parseBiReservationName(req.GetBiReservation().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	exists := true
	obj := &pb.BiReservation{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.BiReservation{
				Name: fqn,
				Size: 0,
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask is required")
	}

	for _, path := range paths {
		switch path {
		case "size":
			obj.Size = req.GetBiReservation().GetSize()
		case "preferred_tables", "preferredTables":
			var tables []*pb.TableReference
			for _, t := range req.GetBiReservation().GetPreferredTables() {
				tables = append(tables, proto.Clone(t).(*pb.TableReference))
			}
			obj.PreferredTables = tables
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported by mockgcp", path)
		}
	}

	if obj.Size == 0 && len(obj.PreferredTables) > 0 {
		return nil, status.Errorf(codes.InvalidArgument, "Cannot update preferred tables, current BI reservation size is zero.")
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	if obj.Size == 0 {
		return &pb.BiReservation{}, nil
	}

	return obj, nil
}
