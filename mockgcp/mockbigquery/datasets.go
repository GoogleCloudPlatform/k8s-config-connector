// Copyright 2024 Google LLC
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
	"net/http"
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
	"github.com/golang/protobuf/ptypes/empty"
)

var defaultMaxTimeTravelHours = int64(168)

type datasetsServer struct {
	*MockService
	pb.UnimplementedDatasetsServerServer
}

func (s *datasetsServer) GetDataset(ctx context.Context, req *pb.GetDatasetRequest) (*pb.Dataset, error) {
	name, err := s.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Dataset{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Dataset %s:%s", name.Project.ID, name.DatasetID)
		}
		return nil, err
	}
	if obj.MaxTimeTravelHours == nil {
		obj.MaxTimeTravelHours = &defaultMaxTimeTravelHours
	}

	resp := proto.CloneOf(obj)
	view := req.GetDatasetView()
	if view != "FULL" && view != "BASIC_REPLICA_METADATA_VIEW" {
		resp.Replicas = nil
		resp.FailoverReservationId = nil
	}

	return resp, nil
}

func (s *datasetsServer) InsertDataset(ctx context.Context, req *pb.InsertDatasetRequest) (*pb.Dataset, error) {
	name, err := s.buildDatasetName(req.GetProjectId(), req.GetDataset().GetDatasetReference().GetDatasetId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.CloneOf(req.GetDataset())

	if obj.GetFailoverReservationId() != "" {
		return nil, status.Errorf(codes.InvalidArgument, "failover_reservation_id cannot be set during dataset creation; associate it via patch/update after replica backfill completes")
	}

	if obj.DatasetReference == nil {
		obj.DatasetReference = &pb.DatasetReference{}
	}
	if obj.GetDatasetReference().GetProjectId() == "" {
		obj.DatasetReference.ProjectId = req.ProjectId
	}
	obj.CreationTime = PtrTo(now.UnixMilli())
	obj.LastModifiedTime = PtrTo(now.UnixMilli())
	obj.Id = PtrTo(obj.GetDatasetReference().GetProjectId() + ":" + obj.GetDatasetReference().GetDatasetId())
	obj.Kind = PtrTo("bigquery#dataset")
	if obj.Location == nil {
		obj.Location = PtrTo("US")
	}
	if obj.Type == nil {
		obj.Type = PtrTo("DEFAULT")
	}
	if len(obj.Replicas) > 0 {
		populatedReplicas, err := populateReplicasOnCreate(obj.GetLocation(), obj.DefaultEncryptionConfiguration != nil, obj.Replicas, now)
		if err != nil {
			return nil, err
		}
		obj.Replicas = populatedReplicas
	}
	if len(obj.Access) == 0 {
		obj.Access = []*pb.DatasetAccess{
			{
				Role:         PtrTo("WRITER"),
				SpecialGroup: PtrTo("projectWriters"),
			},
			{
				Role:         PtrTo("OWNER"),
				SpecialGroup: PtrTo("projectOwners"),
			},
			{
				Role:        PtrTo("OWNER"),
				UserByEmail: PtrTo("me@example.com"),
			},
			{
				Role:         PtrTo("READER"),
				SpecialGroup: PtrTo("projectReaders"),
			},
		}
	}

	obj.SelfLink = PtrTo("https://bigquery.googleapis.com/bigquery/v2/" + name.String())

	sortAccess(obj)

	obj.Etag = PtrTo(computeEtag(obj))

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, status.Errorf(codes.Internal, "error creating dataset: %v", err)
	}

	return withSatisfiesPzs(obj), nil
}

func withSatisfiesPzs(obj *pb.Dataset) *pb.Dataset {
	if obj.GetLocation() != "" && !strings.EqualFold(obj.GetLocation(), "US") && !strings.EqualFold(obj.GetLocation(), "EU") {
		resp := proto.CloneOf(obj)
		resp.SatisfiesPzs = PtrTo(false)
		return resp
	}
	return obj
}

func sortAccess(obj *pb.Dataset) {
	// I haven't found any docs on the actual sort order,
	// and it shouldn't actually matter, but it helps our golden testing.
	// This order seems to keep our test data happy

	getRoleKey := func(a *pb.DatasetAccess) string {
		roleKey := a.GetRole()
		switch roleKey {
		case "WRITER":
			roleKey = "roles/bigquery.dataEditor"
		case "OWNER":
			roleKey = "roles/bigquery.dataOwner"
		case "READER":
			roleKey = "roles/bigquery.dataViewer"
		}
		return roleKey
	}

	sort.SliceStable(obj.Access, func(i, j int) bool {
		l := obj.Access[i]
		r := obj.Access[j]

		if lv, rv := getRoleKey(l), getRoleKey(r); lv != rv {
			return lv < rv
		}

		if lv, rv := l.GetGroupByEmail(), r.GetGroupByEmail(); lv != rv {
			return lv < rv
		}

		if lv, rv := l.GetUserByEmail(), r.GetUserByEmail(); lv != rv {
			return lv < rv
		}

		if lv, rv := l.GetDomain(), r.GetDomain(); lv != rv {
			return lv < rv
		}

		if lv, rv := l.GetSpecialGroup(), r.GetSpecialGroup(); lv != rv {
			return lv < rv
		}

		if lv, rv := l.GetIamMember(), r.GetIamMember(); lv != rv {
			return lv < rv
		}

		return false
	})
}

func (s *datasetsServer) UpdateDataset(ctx context.Context, req *pb.UpdateDatasetRequest) (*pb.Dataset, error) {
	name, err := s.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Dataset{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()

	updated := proto.CloneOf(req.GetDataset())
	updated.DatasetReference = existing.DatasetReference

	updated.CreationTime = existing.CreationTime
	updated.LastModifiedTime = PtrTo(now.UnixMilli())
	updated.Id = PtrTo(existing.GetDatasetReference().GetProjectId() + ":" + existing.GetDatasetReference().GetDatasetId())
	updated.Kind = PtrTo("bigquery#dataset")
	updated.Location = existing.Location
	if updated.IsCaseInsensitive == nil {
		updated.IsCaseInsensitive = existing.IsCaseInsensitive
	}
	updated.Type = existing.Type
	updated.SelfLink = PtrTo("https://bigquery.googleapis.com/bigquery/v2/" + name.String())

	if updated.FailoverReservationId != nil && *updated.FailoverReservationId == "" {
		updated.FailoverReservationId = nil
	}
	if len(updated.Replicas) == 0 {
		updated.Replicas = existing.Replicas
	} else {
		mergedReplicas, err := mergeReplicasOnUpdate(existing, updated.Replicas, updated.DefaultEncryptionConfiguration != nil, now)
		if err != nil {
			return nil, err
		}
		if updated.GetFailoverReservationId() != "" && (len(mergedReplicas) < 2 || droppedAnyExistingReplica(existing.Replicas, mergedReplicas)) {
			return nil, status.Errorf(codes.InvalidArgument, "cannot drop replicas while failover_reservation_id %q is associated; disassociate it first", updated.GetFailoverReservationId())
		}
		updated.Replicas = mergedReplicas
	}
	if updated.GetFailoverReservationId() != "" && len(updated.Replicas) < 2 {
		return nil, status.Errorf(codes.InvalidArgument, "failover_reservation_id requires at least 2 replicas")
	}
	if err := applyFailoverReservationURIs(updated.Replicas, updated.GetFailoverReservationId()); err != nil {
		return nil, err
	}

	sortAccess(updated)

	updated.Etag = PtrTo(computeEtag(updated))

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return withSatisfiesPzs(updated), err
}

func (s *datasetsServer) PatchDataset(ctx context.Context, req *pb.PatchDatasetRequest) (*pb.Dataset, error) {
	name, err := s.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Dataset{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()

	updated := proto.CloneOf(req.GetDataset())
	updated.DatasetReference = existing.DatasetReference

	updated.CreationTime = existing.CreationTime
	updated.LastModifiedTime = PtrTo(now.UnixMilli())
	updated.Id = PtrTo(existing.GetDatasetReference().GetProjectId() + ":" + existing.GetDatasetReference().GetDatasetId())
	updated.Kind = PtrTo("bigquery#dataset")
	updated.Location = existing.Location
	if updated.FriendlyName == nil {
		updated.FriendlyName = existing.FriendlyName
	}
	if updated.DefaultCollation == nil {
		updated.DefaultCollation = existing.DefaultCollation
	}
	if updated.DefaultEncryptionConfiguration == nil {
		updated.DefaultEncryptionConfiguration = existing.DefaultEncryptionConfiguration
	}
	if updated.DefaultPartitionExpirationMs == nil {
		updated.DefaultPartitionExpirationMs = existing.DefaultPartitionExpirationMs
	}
	if updated.DefaultRoundingMode == nil {
		updated.DefaultRoundingMode = existing.DefaultRoundingMode
	}
	if updated.DefaultTableExpirationMs == nil {
		updated.DefaultTableExpirationMs = existing.DefaultTableExpirationMs
	}
	if updated.Description == nil {
		updated.Description = existing.Description
	}
	if updated.ExternalCatalogDatasetOptions == nil {
		updated.ExternalCatalogDatasetOptions = existing.ExternalCatalogDatasetOptions
	}
	if updated.ExternalDatasetReference == nil {
		updated.ExternalDatasetReference = existing.ExternalDatasetReference
	}
	if updated.MaxTimeTravelHours == nil {
		if existing.MaxTimeTravelHours != nil {
			updated.MaxTimeTravelHours = existing.MaxTimeTravelHours
		} else {
			updated.MaxTimeTravelHours = &defaultMaxTimeTravelHours
		}
	}
	if updated.IsCaseInsensitive == nil {
		updated.IsCaseInsensitive = existing.IsCaseInsensitive
	}
	if updated.StorageBillingModel == nil {
		updated.StorageBillingModel = existing.StorageBillingModel
	}
	if updated.Labels == nil {
		updated.Labels = existing.Labels
	}
	if updated.ResourceTags == nil {
		updated.ResourceTags = existing.ResourceTags
	}
	if updated.Type == nil {
		updated.Type = existing.Type
	}
	updated.SelfLink = PtrTo("https://bigquery.googleapis.com/bigquery/v2/" + name.String())

	if len(updated.Access) == 0 {
		updated.Access = existing.Access
	}

	if updated.FailoverReservationId == nil {
		updated.FailoverReservationId = existing.FailoverReservationId
	} else if *updated.FailoverReservationId == "" {
		updated.FailoverReservationId = nil
	}

	if len(updated.Replicas) == 0 {
		updated.Replicas = existing.Replicas
	} else {
		mergedReplicas, err := mergeReplicasOnUpdate(existing, updated.Replicas, updated.DefaultEncryptionConfiguration != nil, now)
		if err != nil {
			return nil, err
		}
		if updated.GetFailoverReservationId() != "" && (len(mergedReplicas) < 2 || droppedAnyExistingReplica(existing.Replicas, mergedReplicas)) {
			return nil, status.Errorf(codes.InvalidArgument, "cannot drop replicas while failover_reservation_id %q is associated; disassociate it first", updated.GetFailoverReservationId())
		}
		updated.Replicas = mergedReplicas
	}

	if updated.GetFailoverReservationId() != "" && len(updated.Replicas) < 2 {
		return nil, status.Errorf(codes.InvalidArgument, "failover_reservation_id requires at least 2 replicas")
	}
	if err := applyFailoverReservationURIs(updated.Replicas, updated.GetFailoverReservationId()); err != nil {
		return nil, err
	}

	sortAccess(updated)

	updated.Etag = PtrTo(computeEtag(updated))

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return withSatisfiesPzs(updated), err
}

func (s *datasetsServer) DeleteDataset(ctx context.Context, req *pb.DeleteDatasetRequest) (*empty.Empty, error) {
	name, err := s.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Dataset{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Dataset %s:%s", name.Project.ID, name.DatasetID)
		}
		return nil, err
	}
	if existing.GetFailoverReservationId() != "" {
		return nil, status.Errorf(codes.FailedPrecondition, "cannot delete dataset %s while failover_reservation_id %q is associated", name.DatasetID, existing.GetFailoverReservationId())
	}
	if len(existing.Replicas) > 1 {
		return nil, status.Errorf(codes.FailedPrecondition, "cannot delete dataset %s while secondary replicas exist; drop secondary replicas first", name.DatasetID)
	}

	deleted := &pb.Dataset{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	httpmux.SetStatusCode(ctx, http.StatusNoContent)

	return &empty.Empty{}, nil
}

func canonicalReplicaLocation(loc string) string {
	switch strings.ToUpper(loc) {
	case "US":
		return "US"
	case "EU":
		return "EU"
	default:
		return strings.ToLower(loc)
	}
}

func computeFailoverReservationURI(failoverReservationID, replicaLocation string) (string, error) {
	adminProject, reservation, ok := strings.Cut(failoverReservationID, ".")
	if !ok || adminProject == "" || reservation == "" {
		return "", status.Errorf(codes.InvalidArgument, "invalid failover_reservation_id %q: expected format {admin_project}.{failover_reservation}", failoverReservationID)
	}
	return fmt.Sprintf("projects/%s/locations/%s/reservations/%s", adminProject, canonicalReplicaLocation(replicaLocation), reservation), nil
}

func findPrimaryReplica(ds *pb.Dataset) *pb.Replica {
	if ds == nil {
		return nil
	}
	for _, r := range ds.Replicas {
		if r.GetReplicaState() == "PRIMARY" {
			return r
		}
	}
	for _, r := range ds.Replicas {
		if r.GetReplicaState() == "ASSIGNED_PRIMARY" {
			return r
		}
	}
	for _, r := range ds.Replicas {
		if strings.EqualFold(r.GetLocation(), ds.GetLocation()) {
			return r
		}
	}
	return nil
}

func sortReplicas(replicas []*pb.Replica) {
	sort.SliceStable(replicas, func(i, j int) bool {
		li, lj := replicas[i], replicas[j]
		iPrimary := li.GetReplicaState() == "PRIMARY" || li.GetReplicaState() == "ASSIGNED_PRIMARY"
		jPrimary := lj.GetReplicaState() == "PRIMARY" || lj.GetReplicaState() == "ASSIGNED_PRIMARY"
		if iPrimary != jPrimary {
			return iPrimary
		}
		if li.GetCreationTime() != nil && lj.GetCreationTime() != nil {
			if li.GetCreationTime().AsTime().Before(lj.GetCreationTime().AsTime()) {
				return true
			}
			if li.GetCreationTime().AsTime().After(lj.GetCreationTime().AsTime()) {
				return false
			}
		}
		return li.GetId() < lj.GetId()
	})
}

func populateReplicasOnCreate(datasetLocation string, hasCMEK bool, replicas []*pb.Replica, now time.Time) ([]*pb.Replica, error) {
	seenIDs := make(map[string]bool, len(replicas))
	seenLocs := make(map[string]bool, len(replicas))
	hasPrimary := false
	ts := timestamppb.New(now)

	out := make([]*pb.Replica, 0, len(replicas))
	for _, r := range replicas {
		id := r.GetId()
		loc := r.GetLocation()
		if id == "" {
			return nil, status.Errorf(codes.InvalidArgument, "replica id is required")
		}
		if loc == "" {
			return nil, status.Errorf(codes.InvalidArgument, "replica location is required for replica %q", id)
		}
		if seenIDs[id] {
			return nil, status.Errorf(codes.InvalidArgument, "duplicate replica id %q", id)
		}
		seenIDs[id] = true

		lowerLoc := strings.ToLower(loc)
		if seenLocs[lowerLoc] {
			return nil, status.Errorf(codes.InvalidArgument, "duplicate replica location %q", loc)
		}
		seenLocs[lowerLoc] = true

		if hasCMEK && len(replicas) > 1 && r.GetReplicaOptions().GetDefaultKmsKeyName() == "" {
			return nil, status.Errorf(codes.InvalidArgument, "replica %q requires replicaOptions.defaultKmsKeyName when dataset has defaultEncryptionConfiguration", id)
		}

		canonLoc := canonicalReplicaLocation(loc)
		clone := &pb.Replica{
			Id:           PtrTo(id),
			Location:     PtrTo(canonLoc),
			CreationTime: ts,
		}
		if strings.EqualFold(canonLoc, datasetLocation) {
			hasPrimary = true
			clone.ReplicaState = PtrTo("PRIMARY")
			clone.PrimaryAssignmentTime = ts
			clone.PrimaryAssignmentCompletionTime = ts
			clone.BackfillCompletionTime = ts
		} else {
			clone.ReplicaState = PtrTo("SECONDARY")
			clone.BackfillCompletionTime = ts
		}
		out = append(out, clone)
	}

	if !hasPrimary {
		return nil, status.Errorf(codes.InvalidArgument, "replicas must include the primary replica matching dataset location %q", datasetLocation)
	}

	sortReplicas(out)
	return out, nil
}

func mergeReplicasOnUpdate(existing *pb.Dataset, incoming []*pb.Replica, hasCMEK bool, now time.Time) ([]*pb.Replica, error) {
	seenIDs := make(map[string]bool, len(incoming))
	seenLocs := make(map[string]bool, len(incoming))

	primary := findPrimaryReplica(existing)
	existingByLoc := make(map[string]*pb.Replica, len(existing.Replicas))
	for _, r := range existing.Replicas {
		existingByLoc[strings.ToLower(r.GetLocation())] = r
	}

	ts := timestamppb.New(now)
	foundPrimary := false

	out := make([]*pb.Replica, 0, len(incoming))
	for _, r := range incoming {
		id := r.GetId()
		loc := r.GetLocation()
		if id == "" {
			return nil, status.Errorf(codes.InvalidArgument, "replica id is required")
		}
		if loc == "" {
			return nil, status.Errorf(codes.InvalidArgument, "replica location is required for replica %q", id)
		}
		if seenIDs[id] {
			return nil, status.Errorf(codes.InvalidArgument, "duplicate replica id %q", id)
		}
		seenIDs[id] = true

		lowerLoc := strings.ToLower(loc)
		if seenLocs[lowerLoc] {
			return nil, status.Errorf(codes.InvalidArgument, "duplicate replica location %q", loc)
		}
		seenLocs[lowerLoc] = true

		canonLoc := canonicalReplicaLocation(loc)
		if primary != nil && strings.EqualFold(canonLoc, primary.GetLocation()) {
			if id != primary.GetId() {
				return nil, status.Errorf(codes.InvalidArgument, "cannot change primary replica id from %q to %q", primary.GetId(), id)
			}
			foundPrimary = true
		} else if primary == nil && strings.EqualFold(canonLoc, existing.GetLocation()) {
			foundPrimary = true
		}

		if prev, ok := existingByLoc[lowerLoc]; ok && prev.GetId() == id {
			preserved := proto.CloneOf(prev)
			preserved.ReplicaOptions = nil
			out = append(out, preserved)
			continue
		}

		// Newly added replica.
		if len(existing.Replicas) == 0 && strings.EqualFold(canonLoc, existing.GetLocation()) {
			creationTS := ts
			if existing.CreationTime != nil {
				creationTS = timestamppb.New(time.UnixMilli(existing.GetCreationTime()))
			}
			out = append(out, &pb.Replica{
				Id:                              PtrTo(id),
				Location:                        PtrTo(canonLoc),
				ReplicaState:                    PtrTo("PRIMARY"),
				CreationTime:                    creationTS,
				PrimaryAssignmentTime:           creationTS,
				PrimaryAssignmentCompletionTime: creationTS,
			})
			continue
		}

		if hasCMEK && r.GetReplicaOptions().GetDefaultKmsKeyName() == "" {
			return nil, status.Errorf(codes.InvalidArgument, "new replica %q requires replicaOptions.defaultKmsKeyName when dataset has defaultEncryptionConfiguration", id)
		}
		out = append(out, &pb.Replica{
			Id:                     PtrTo(id),
			Location:               PtrTo(canonLoc),
			ReplicaState:           PtrTo("SECONDARY"),
			CreationTime:           ts,
			BackfillCompletionTime: ts,
		})
	}

	if !foundPrimary {
		if primary != nil {
			return nil, status.Errorf(codes.InvalidArgument, "cannot drop primary replica %q in location %q", primary.GetId(), primary.GetLocation())
		}
		return nil, status.Errorf(codes.InvalidArgument, "replicas must include the primary replica matching dataset location %q", existing.GetLocation())
	}

	sortReplicas(out)
	return out, nil
}

func droppedAnyExistingReplica(existing, merged []*pb.Replica) bool {
	mergedKeys := make(map[string]bool, len(merged))
	for _, r := range merged {
		mergedKeys[r.GetId()+"|"+strings.ToLower(r.GetLocation())] = true
	}
	for _, r := range existing {
		if !mergedKeys[r.GetId()+"|"+strings.ToLower(r.GetLocation())] {
			return true
		}
	}
	return false
}

func applyFailoverReservationURIs(replicas []*pb.Replica, failoverReservationID string) error {
	for _, r := range replicas {
		if failoverReservationID == "" {
			r.FailoverReservationUri = nil
			continue
		}
		uri, err := computeFailoverReservationURI(failoverReservationID, r.GetLocation())
		if err != nil {
			return err
		}
		r.FailoverReservationUri = PtrTo(uri)
	}
	return nil
}

type datasetName struct {
	Project   *projects.ProjectData
	DatasetID string
}

func (n *datasetName) String() string {
	return "projects/" + n.Project.ID + "/datasets/" + n.DatasetID
}

// parseDatasetName parses a string into a datasetName.
// The expected form is projects/<projectID>/datasets/<DatasetID>
func (s *MockService) parseDatasetName(name string) (*datasetName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "datasets" {
		return s.buildDatasetName(tokens[1], tokens[3])
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

func (s *MockService) buildDatasetName(projectName string, datasetID string) (*datasetName, error) {
	project, err := s.Projects.GetProjectByID(projectName)
	if err != nil {
		return nil, err
	}

	name := &datasetName{
		Project:   project,
		DatasetID: datasetID,
	}

	return name, nil
}
