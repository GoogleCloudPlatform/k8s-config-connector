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

package bigquerydataset

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"sort"
	"strings"

	bigqueryv2 "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/googleapi"
)

// parseDatasetFullID splits a BigQuery dataset FullID, which the API returns in
// the form "projectID:datasetID", into its project and dataset parts.
//
// The project ID can itself contain a colon, so the split has to be on the
// *last* one rather than on every one. Two project ID forms do this:
//
//	example.com:my-project     domain-scoped (legacy)
//	my-universe:my-project     universe-qualified
//
// For those, "projectID:datasetID" has two colons, and splitting on all of them
// yields three parts — losing the dataset. Splitting on the last colon is
// correct for every form, including plain "my-project".
//
// ok is false when fullID is not in the expected form, including when either
// part would be empty.
func parseDatasetFullID(fullID string) (projectID, datasetID string, ok bool) {
	i := strings.LastIndex(fullID, ":")
	if i <= 0 || i == len(fullID)-1 {
		return "", "", false
	}
	return fullID[:i], fullID[i+1:], true
}

func cloneBigQueryDataset(in *bigqueryv2.Dataset) *bigqueryv2.Dataset {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.Dataset{
		CreationTime:                 in.CreationTime,
		DefaultCollation:             in.DefaultCollation,
		DefaultPartitionExpirationMs: in.DefaultPartitionExpirationMs,
		DefaultTableExpirationMs:     in.DefaultTableExpirationMs,
		Description:                  in.Description,
		Etag:                         in.Etag,
		FailoverReservationId:        in.FailoverReservationId,
		FriendlyName:                 in.FriendlyName,
		Id:                           in.Id,
		IsCaseInsensitive:            in.IsCaseInsensitive,
		Labels:                       maps.Clone(in.Labels),
		LastModifiedTime:             in.LastModifiedTime,
		Location:                     in.Location,
		MaxTimeTravelHours:           in.MaxTimeTravelHours,
		SelfLink:                     in.SelfLink,
		StorageBillingModel:          in.StorageBillingModel,
	}
	if in.DatasetReference != nil {
		out.DatasetReference = &bigqueryv2.DatasetReference{
			DatasetId: in.DatasetReference.DatasetId,
			ProjectId: in.DatasetReference.ProjectId,
		}
	}
	if in.DefaultEncryptionConfiguration != nil {
		out.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{
			KmsKeyName: in.DefaultEncryptionConfiguration.KmsKeyName,
		}
	}
	if in.Access != nil {
		out.Access = make([]*bigqueryv2.DatasetAccess, 0, len(in.Access))
		for _, access := range in.Access {
			if access == nil {
				continue
			}
			curAccess := &bigqueryv2.DatasetAccess{
				Role:         access.Role,
				Domain:       access.Domain,
				GroupByEmail: access.GroupByEmail,
				UserByEmail:  access.UserByEmail,
				SpecialGroup: access.SpecialGroup,
				IamMember:    access.IamMember,
			}
			if access.View != nil {
				curAccess.View = &bigqueryv2.TableReference{
					ProjectId: access.View.ProjectId,
					DatasetId: access.View.DatasetId,
					TableId:   access.View.TableId,
				}
			}
			if access.Routine != nil {
				curAccess.Routine = &bigqueryv2.RoutineReference{
					ProjectId: access.Routine.ProjectId,
					DatasetId: access.Routine.DatasetId,
					RoutineId: access.Routine.RoutineId,
				}
			}
			if access.Dataset != nil {
				curEntry := &bigqueryv2.DatasetAccessEntry{
					TargetTypes: append([]string{}, access.Dataset.TargetTypes...),
				}
				if access.Dataset.Dataset != nil {
					curEntry.Dataset = &bigqueryv2.DatasetReference{
						ProjectId: access.Dataset.Dataset.ProjectId,
						DatasetId: access.Dataset.Dataset.DatasetId,
					}
				}
				curAccess.Dataset = curEntry
			}
			out.Access = append(out.Access, curAccess)
		}
	}
	out.Replicas = cloneReplicas(in.Replicas)
	return out
}

func cloneReplicas(in []*bigqueryv2.Replica) []*bigqueryv2.Replica {
	if in == nil {
		return nil
	}
	out := make([]*bigqueryv2.Replica, 0, len(in))
	for _, r := range in {
		if r == nil {
			continue
		}
		cp := &bigqueryv2.Replica{
			Id:                              r.Id,
			Location:                        r.Location,
			ReplicaState:                    r.ReplicaState,
			CreationTime:                    r.CreationTime,
			BackfillCompletionTime:          r.BackfillCompletionTime,
			PrimaryAssignmentTime:           r.PrimaryAssignmentTime,
			PrimaryAssignmentCompletionTime: r.PrimaryAssignmentCompletionTime,
			FailoverReservationUri:          r.FailoverReservationUri,
		}
		if r.ReplicaOptions != nil {
			cp.ReplicaOptions = &bigqueryv2.ReplicaOptions{
				DefaultKmsKeyName: r.ReplicaOptions.DefaultKmsKeyName,
			}
		}
		out = append(out, cp)
	}
	return out
}

func foundDiffDatasetAccessEntry(a1, a2 []*bigqueryv2.DatasetAccess) bool {
	if len(a1) != len(a2) {
		return true
	}
	s1 := append([]*bigqueryv2.DatasetAccess(nil), a1...)
	s2 := append([]*bigqueryv2.DatasetAccess(nil), a2...)
	sortAccessEntries(s1)
	sortAccessEntries(s2)
	for i := range s1 {
		if !accessEntryEqual(s1[i], s2[i]) {
			return true
		}
	}
	return false
}

func accessEntryEqual(a, b *bigqueryv2.DatasetAccess) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Role != b.Role ||
		a.Domain != b.Domain ||
		a.GroupByEmail != b.GroupByEmail ||
		a.UserByEmail != b.UserByEmail ||
		a.SpecialGroup != b.SpecialGroup ||
		a.IamMember != b.IamMember {
		return false
	}
	if (a.View == nil) != (b.View == nil) {
		return false
	}
	if a.View != nil && (a.View.ProjectId != b.View.ProjectId || a.View.DatasetId != b.View.DatasetId || a.View.TableId != b.View.TableId) {
		return false
	}
	if (a.Routine == nil) != (b.Routine == nil) {
		return false
	}
	if a.Routine != nil && (a.Routine.ProjectId != b.Routine.ProjectId || a.Routine.DatasetId != b.Routine.DatasetId || a.Routine.RoutineId != b.Routine.RoutineId) {
		return false
	}
	if (a.Dataset == nil) != (b.Dataset == nil) {
		return false
	}
	if a.Dataset != nil {
		if !reflect.DeepEqual(a.Dataset.TargetTypes, b.Dataset.TargetTypes) {
			return false
		}
		if (a.Dataset.Dataset == nil) != (b.Dataset.Dataset == nil) {
			return false
		}
		if a.Dataset.Dataset != nil && (a.Dataset.Dataset.ProjectId != b.Dataset.Dataset.ProjectId || a.Dataset.Dataset.DatasetId != b.Dataset.Dataset.DatasetId) {
			return false
		}
	}
	return true
}

func accessEntrySortKey(a *bigqueryv2.DatasetAccess) string {
	if a == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(a.Role)
	b.WriteByte('|')
	b.WriteString(a.Domain)
	b.WriteByte('|')
	b.WriteString(a.GroupByEmail)
	b.WriteByte('|')
	b.WriteString(a.UserByEmail)
	b.WriteByte('|')
	b.WriteString(a.SpecialGroup)
	b.WriteByte('|')
	b.WriteString(a.IamMember)
	b.WriteByte('|')
	if a.View != nil {
		b.WriteString(a.View.ProjectId)
		b.WriteByte(':')
		b.WriteString(a.View.DatasetId)
		b.WriteByte('.')
		b.WriteString(a.View.TableId)
	}
	b.WriteByte('|')
	if a.Routine != nil {
		b.WriteString(a.Routine.ProjectId)
		b.WriteByte(':')
		b.WriteString(a.Routine.DatasetId)
		b.WriteByte('.')
		b.WriteString(a.Routine.RoutineId)
	}
	b.WriteByte('|')
	if a.Dataset != nil {
		if a.Dataset.Dataset != nil {
			b.WriteString(a.Dataset.Dataset.ProjectId)
			b.WriteByte(':')
			b.WriteString(a.Dataset.Dataset.DatasetId)
		}
		b.WriteByte(':')
		b.WriteString(strings.Join(a.Dataset.TargetTypes, ","))
	}
	return b.String()
}

func sortAccessEntries(entries []*bigqueryv2.DatasetAccess) {
	if entries == nil {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		return accessEntrySortKey(entries[i]) < accessEntrySortKey(entries[j])
	})
}

// normalizeReplicaIDs defaults empty replica IDs to the lowercase replica location.
func normalizeReplicaIDs(replicas []*bigqueryv2.Replica) {
	for _, r := range replicas {
		if r != nil && r.Id == "" && r.Location != "" {
			r.Id = strings.ToLower(r.Location)
		}
	}
}

// findPrimaryReplica returns the currently active primary replica from a dataset.
// It checks PRIMARY first, then ASSIGNED_PRIMARY (during an in-progress failover),
// then falls back to matching the dataset's top-level location case-insensitively.
func findPrimaryReplica(ds *bigqueryv2.Dataset) *bigqueryv2.Replica {
	if ds == nil {
		return nil
	}
	for _, r := range ds.Replicas {
		if r != nil && r.ReplicaState == "PRIMARY" {
			return r
		}
	}
	for _, r := range ds.Replicas {
		if r != nil && r.ReplicaState == "ASSIGNED_PRIMARY" {
			return r
		}
	}
	for _, r := range ds.Replicas {
		if r != nil && strings.EqualFold(r.Location, ds.Location) {
			return r
		}
	}
	return nil
}

// findPrimaryLocation returns the geographic location of the active primary replica,
// falling back to ds.Location for non-replicated datasets.
func findPrimaryLocation(ds *bigqueryv2.Dataset) string {
	if ds == nil {
		return ""
	}
	if primary := findPrimaryReplica(ds); primary != nil && primary.Location != "" {
		return primary.Location
	}
	return ds.Location
}

func hasReplicaAtLocation(replicas []*bigqueryv2.Replica, loc string) bool {
	if loc == "" {
		return false
	}
	for _, r := range replicas {
		if r != nil && strings.EqualFold(r.Location, loc) {
			return true
		}
	}
	return false
}

// findReplicaDefaultKMSKeyName returns the default KMS key configured in
// replicaOptions for the replica matching loc (case-insensitively), or "".
func findReplicaDefaultKMSKeyName(replicas []*bigqueryv2.Replica, loc string) string {
	if loc == "" {
		return ""
	}
	for _, r := range replicas {
		if r != nil && strings.EqualFold(r.Location, loc) && r.ReplicaOptions != nil {
			return r.ReplicaOptions.DefaultKmsKeyName
		}
	}
	return ""
}

func hasBackfillingReplica(replicas []*bigqueryv2.Replica) bool {
	for _, r := range replicas {
		if r != nil && r.ReplicaState == "BACKFILLING" {
			return true
		}
	}
	return false
}

func hasAnyFailoverReservationURI(replicas []*bigqueryv2.Replica) bool {
	for _, r := range replicas {
		if r != nil && r.FailoverReservationUri != "" {
			return true
		}
	}
	return false
}

func isBackfillInProgressError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) {
		msg := strings.ToLower(apiErr.Message)
		return apiErr.Code == http.StatusBadRequest &&
			(strings.Contains(msg, "has not finished backfill") ||
				strings.Contains(msg, "recently been assigned as the primary") ||
				strings.Contains(msg, "is currently being promoted") ||
				strings.Contains(msg, "is read-only because it's not the primary replica"))
	}
	return false
}

func replicaIdentityKey(r *bigqueryv2.Replica) string {
	if r == nil {
		return ""
	}
	return r.Id + "|" + strings.ToLower(r.Location)
}

// replicasEqual compares desired and actual replica slices as sets keyed by
// (id, strings.ToLower(location)), ignoring output-only fields and write-only
// replicaOptions.defaultKmsKeyName.
func replicasEqual(desired, actual []*bigqueryv2.Replica) bool {
	if len(desired) != len(actual) {
		return false
	}
	counts := make(map[string]int, len(desired))
	for _, r := range desired {
		counts[replicaIdentityKey(r)]++
	}
	for _, r := range actual {
		k := replicaIdentityKey(r)
		if counts[k] == 0 {
			return false
		}
		counts[k]--
	}
	return true
}

func isDroppingReplica(desired, actual []*bigqueryv2.Replica) bool {
	desiredKeys := make(map[string]bool, len(desired))
	for _, r := range desired {
		desiredKeys[replicaIdentityKey(r)] = true
	}
	for _, r := range actual {
		if !desiredKeys[replicaIdentityKey(r)] {
			return true
		}
	}
	return false
}

// sortReplicasForRequest builds a clean, deterministically ordered slice of replicas
// for Insert/Patch requests, stripping all output-only fields.
func sortReplicasForRequest(replicas []*bigqueryv2.Replica, primaryLocation string) []*bigqueryv2.Replica {
	if len(replicas) == 0 {
		return nil
	}
	out := make([]*bigqueryv2.Replica, 0, len(replicas))
	for _, r := range replicas {
		if r == nil {
			continue
		}
		reqReplica := &bigqueryv2.Replica{
			Id:       r.Id,
			Location: r.Location,
		}
		if r.ReplicaOptions != nil && r.ReplicaOptions.DefaultKmsKeyName != "" {
			reqReplica.ReplicaOptions = &bigqueryv2.ReplicaOptions{
				DefaultKmsKeyName: r.ReplicaOptions.DefaultKmsKeyName,
			}
		}
		out = append(out, reqReplica)
	}
	sort.SliceStable(out, func(i, j int) bool {
		iPrimary := primaryLocation != "" && strings.EqualFold(out[i].Location, primaryLocation)
		jPrimary := primaryLocation != "" && strings.EqualFold(out[j].Location, primaryLocation)
		if iPrimary != jPrimary {
			return iPrimary
		}
		if out[i].Id != out[j].Id {
			return out[i].Id < out[j].Id
		}
		return strings.ToLower(out[i].Location) < strings.ToLower(out[j].Location)
	})
	return out
}

func validateReplicasCommon(replicas []*bigqueryv2.Replica) error {
	seenIDs := make(map[string]bool, len(replicas))
	seenLocs := make(map[string]bool, len(replicas))
	for _, r := range replicas {
		if r == nil {
			return fmt.Errorf("replica entry cannot be nil")
		}
		if r.Location == "" {
			return fmt.Errorf("replica location is required")
		}
		if r.Id == "" {
			return fmt.Errorf("replica id is required for location %q", r.Location)
		}
		if seenIDs[r.Id] {
			return fmt.Errorf("duplicate replica id %q", r.Id)
		}
		seenIDs[r.Id] = true

		lowerLoc := strings.ToLower(r.Location)
		if seenLocs[lowerLoc] {
			return fmt.Errorf("duplicate replica location %q", r.Location)
		}
		seenLocs[lowerLoc] = true
	}
	return nil
}

func validateReplicasForCreate(datasetLocation string, replicas []*bigqueryv2.Replica) error {
	if len(replicas) == 0 {
		return nil
	}
	if err := validateReplicasCommon(replicas); err != nil {
		return err
	}
	effectiveLoc := datasetLocation
	if effectiveLoc == "" {
		effectiveLoc = "US"
	}
	if !hasReplicaAtLocation(replicas, effectiveLoc) {
		return fmt.Errorf("spec.replicas must include the primary replica matching dataset location %q", effectiveLoc)
	}
	return nil
}

func validateReplicasForUpdate(desiredReplicas []*bigqueryv2.Replica, actual *bigqueryv2.Dataset) error {
	if len(desiredReplicas) == 0 {
		return nil
	}
	if err := validateReplicasCommon(desiredReplicas); err != nil {
		return err
	}
	livePrimary := findPrimaryReplica(actual)
	if livePrimary != nil {
		for _, r := range desiredReplicas {
			if strings.EqualFold(r.Location, livePrimary.Location) {
				if r.Id != livePrimary.Id {
					return fmt.Errorf("cannot change active primary replica id from %q to %q", livePrimary.Id, r.Id)
				}
				return nil
			}
		}
		return fmt.Errorf("cannot drop active primary replica %q in location %q", livePrimary.Id, livePrimary.Location)
	}
	effectiveLoc := actual.Location
	if effectiveLoc == "" {
		effectiveLoc = "US"
	}
	if !hasReplicaAtLocation(desiredReplicas, effectiveLoc) {
		return fmt.Errorf("spec.replicas must include the primary replica matching dataset location %q", effectiveLoc)
	}
	return nil
}
