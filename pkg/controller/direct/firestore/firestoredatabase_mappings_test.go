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

package firestore

import (
	"testing"

	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestFirestoreDatabaseDefaultType(t *testing.T) {
	mapCtx := &direct.MapContext{}
	proto := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, &krm.FirestoreDatabaseSpec{})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase spec to proto: %v", err)
	}

	ApplyServerSideDefaults(proto)

	if got, want := proto.GetType(), pb.Database_FIRESTORE_NATIVE; got != want {
		t.Errorf("default database type is %v, want %v", got, want)
	}
}

func TestFirestoreDatabaseOmittedTypePreservesDatastoreMode(t *testing.T) {
	mapCtx := &direct.MapContext{}
	desired := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, &krm.FirestoreDatabaseSpec{})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase spec to proto: %v", err)
	}
	actual := &pb.Database{Type: pb.Database_DATASTORE_MODE}

	applyDatabaseTypeDefaultForUpdate(desired, actual, nil)

	if got, want := desired.GetType(), pb.Database_DATASTORE_MODE; got != want {
		t.Errorf("database type after update defaulting is %v, want %v", got, want)
	}
}

func TestFirestoreDatabaseTypeMapping(t *testing.T) {
	databaseType := "DATASTORE_MODE"
	mapCtx := &direct.MapContext{}

	proto := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, &krm.FirestoreDatabaseSpec{Type: &databaseType})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase spec to proto: %v", err)
	}
	if got, want := proto.GetType(), pb.Database_DATASTORE_MODE; got != want {
		t.Errorf("database type mapped to proto as %v, want %v", got, want)
	}

	mapCtx = &direct.MapContext{}
	spec := FirestoreDatabaseSpec_v1beta1_FromProto(mapCtx, &pb.Database{Type: pb.Database_DATASTORE_MODE})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase proto to spec: %v", err)
	}
	if spec.Type == nil || *spec.Type != databaseType {
		t.Errorf("database type mapped from proto as %v, want %q", spec.Type, databaseType)
	}
}

func TestFirestoreDatabaseNewFieldsMapping(t *testing.T) {
	edition := "ENTERPRISE"
	appEngineMode := "ENABLED"
	firestoreAccess := "DATA_ACCESS_MODE_DISABLED"
	mongodbAccess := "DATA_ACCESS_MODE_ENABLED"
	realtimeMode := "REALTIME_UPDATES_MODE_DISABLED"
	tags := map[string]string{"env": "prod", "team": "backend"}
	kmsKey := "projects/test-project/locations/us-central1/keyRings/my-kr/cryptoKeys/my-key"

	spec := &krm.FirestoreDatabaseSpec{
		DatabaseEdition:                 &edition,
		AppEngineIntegrationMode:        &appEngineMode,
		FirestoreDataAccessMode:         &firestoreAccess,
		MongodbCompatibleDataAccessMode: &mongodbAccess,
		RealtimeUpdatesMode:             &realtimeMode,
		Tags:                            tags,
		CmekConfig: &krm.FirestoreDatabaseCmekConfig{
			KMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: kmsKey},
		},
	}

	mapCtx := &direct.MapContext{}
	proto := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, spec)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping spec to proto: %v", err)
	}

	if got, want := proto.GetDatabaseEdition(), pb.Database_ENTERPRISE; got != want {
		t.Errorf("databaseEdition = %v, want %v", got, want)
	}
	if got, want := proto.GetAppEngineIntegrationMode(), pb.Database_ENABLED; got != want {
		t.Errorf("appEngineIntegrationMode = %v, want %v", got, want)
	}
	if got, want := proto.GetFirestoreDataAccessMode(), pb.Database_DATA_ACCESS_MODE_DISABLED; got != want {
		t.Errorf("firestoreDataAccessMode = %v, want %v", got, want)
	}
	if got, want := proto.GetMongodbCompatibleDataAccessMode(), pb.Database_DATA_ACCESS_MODE_ENABLED; got != want {
		t.Errorf("mongodbCompatibleDataAccessMode = %v, want %v", got, want)
	}
	if got, want := proto.GetRealtimeUpdatesMode(), pb.RealtimeUpdatesMode_REALTIME_UPDATES_MODE_DISABLED; got != want {
		t.Errorf("realtimeUpdatesMode = %v, want %v", got, want)
	}
	if got, want := proto.GetTags()["env"], "prod"; got != want {
		t.Errorf("tags[env] = %v, want %v", got, want)
	}
	if got, want := proto.GetCmekConfig().GetKmsKeyName(), kmsKey; got != want {
		t.Errorf("cmekConfig.kmsKeyName = %v, want %v", got, want)
	}

	// Round-trip back from proto to spec
	mapCtx = &direct.MapContext{}
	outSpec := FirestoreDatabaseSpec_v1beta1_FromProto(mapCtx, proto)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping proto to spec: %v", err)
	}
	if outSpec.DatabaseEdition == nil || *outSpec.DatabaseEdition != edition {
		t.Errorf("roundtrip DatabaseEdition = %v, want %v", outSpec.DatabaseEdition, edition)
	}
	if outSpec.AppEngineIntegrationMode == nil || *outSpec.AppEngineIntegrationMode != appEngineMode {
		t.Errorf("roundtrip AppEngineIntegrationMode = %v, want %v", outSpec.AppEngineIntegrationMode, appEngineMode)
	}
	if outSpec.FirestoreDataAccessMode == nil || *outSpec.FirestoreDataAccessMode != firestoreAccess {
		t.Errorf("roundtrip FirestoreDataAccessMode = %v, want %v", outSpec.FirestoreDataAccessMode, firestoreAccess)
	}
	if outSpec.MongodbCompatibleDataAccessMode == nil || *outSpec.MongodbCompatibleDataAccessMode != mongodbAccess {
		t.Errorf("roundtrip MongodbCompatibleDataAccessMode = %v, want %v", outSpec.MongodbCompatibleDataAccessMode, mongodbAccess)
	}
	if outSpec.RealtimeUpdatesMode == nil || *outSpec.RealtimeUpdatesMode != realtimeMode {
		t.Errorf("roundtrip RealtimeUpdatesMode = %v, want %v", outSpec.RealtimeUpdatesMode, realtimeMode)
	}
	if outSpec.Tags["team"] != "backend" {
		t.Errorf("roundtrip Tags[team] = %v, want backend", outSpec.Tags["team"])
	}
	if outSpec.CmekConfig == nil || outSpec.CmekConfig.KMSKeyRef == nil || outSpec.CmekConfig.KMSKeyRef.External != kmsKey {
		t.Errorf("roundtrip CmekConfig.KMSKeyRef = %v, want %v", outSpec.CmekConfig, kmsKey)
	}
}

func TestFirestoreDatabaseServerSideDefaults(t *testing.T) {
	// Standard edition defaults
	stdProto := &pb.Database{}
	ApplyServerSideDefaults(stdProto)

	if got, want := stdProto.GetDatabaseEdition(), pb.Database_STANDARD; got != want {
		t.Errorf("default DatabaseEdition = %v, want %v", got, want)
	}
	if got, want := stdProto.GetConcurrencyMode(), pb.Database_PESSIMISTIC; got != want {
		t.Errorf("default Standard ConcurrencyMode = %v, want %v", got, want)
	}
	if got, want := stdProto.GetAppEngineIntegrationMode(), pb.Database_DISABLED; got != want {
		t.Errorf("default AppEngineIntegrationMode = %v, want %v", got, want)
	}

	// Enterprise edition defaults
	entProto := &pb.Database{DatabaseEdition: pb.Database_ENTERPRISE}
	ApplyServerSideDefaults(entProto)

	if got, want := entProto.GetConcurrencyMode(), pb.Database_OPTIMISTIC; got != want {
		t.Errorf("default Enterprise ConcurrencyMode = %v, want %v", got, want)
	}
}

func TestCmekConfigEqual(t *testing.T) {
	desired := &pb.Database_CmekConfig{
		KmsKeyName: "projects/p/locations/l/keyRings/r/cryptoKeys/k",
	}
	actualSame := &pb.Database_CmekConfig{
		KmsKeyName:       "projects/p/locations/l/keyRings/r/cryptoKeys/k",
		ActiveKeyVersion: []string{"projects/p/locations/l/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1"},
	}
	actualDiff := &pb.Database_CmekConfig{
		KmsKeyName:       "projects/p/locations/l/keyRings/r/cryptoKeys/k2",
		ActiveKeyVersion: []string{"projects/p/locations/l/keyRings/r/cryptoKeys/k2/cryptoKeyVersions/1"},
	}

	if !cmekConfigEqual(desired, actualSame) {
		t.Errorf("cmekConfigEqual should return true when only ActiveKeyVersion differs")
	}
	if cmekConfigEqual(desired, actualDiff) {
		t.Errorf("cmekConfigEqual should return false when KmsKeyName differs")
	}
	if !cmekConfigEqual(nil, nil) {
		t.Errorf("cmekConfigEqual should return true when both are nil")
	}
	if cmekConfigEqual(desired, nil) || cmekConfigEqual(nil, actualSame) {
		t.Errorf("cmekConfigEqual should return false when only one is nil")
	}
}
