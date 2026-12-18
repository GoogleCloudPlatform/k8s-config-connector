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
	"google.golang.org/protobuf/proto"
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

func TestFirestoreDatabaseOmittedEditionPreservesEnterprise(t *testing.T) {
	mapCtx := &direct.MapContext{}
	desired := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, &krm.FirestoreDatabaseSpec{})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase spec to proto: %v", err)
	}
	actual := &pb.Database{
		DatabaseEdition: pb.Database_ENTERPRISE,
		ConcurrencyMode: pb.Database_OPTIMISTIC,
	}

	expected := proto.Clone(desired).(*pb.Database)
	applyDatabaseEditionDefaultForUpdate(expected, actual, nil)

	if got, want := desired.GetDatabaseEdition(), pb.Database_DATABASE_EDITION_UNSPECIFIED; got != want {
		t.Errorf("desired database edition should remain unspecified, got %v", got)
	}
	if got, want := expected.GetDatabaseEdition(), pb.Database_ENTERPRISE; got != want {
		t.Errorf("database edition after update defaulting is %v, want %v", got, want)
	}

	ApplyServerSideDefaults(expected)

	if got, want := expected.GetDatabaseEdition(), pb.Database_ENTERPRISE; got != want {
		t.Errorf("expected edition after server side defaults is %v, want %v", got, want)
	}
	if got, want := expected.GetConcurrencyMode(), pb.Database_OPTIMISTIC; got != want {
		t.Errorf("expected concurrency mode after server side defaults is %v, want %v", got, want)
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

func TestFirestoreDatabaseAppEngineIntegrationModeMapping(t *testing.T) {
	appEngineIntegrationMode := "DISABLED"
	mapCtx := &direct.MapContext{}

	proto := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, &krm.FirestoreDatabaseSpec{AppEngineIntegrationMode: &appEngineIntegrationMode})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase spec to proto: %v", err)
	}
	if got, want := proto.GetAppEngineIntegrationMode(), pb.Database_DISABLED; got != want {
		t.Errorf("appEngineIntegrationMode mapped to proto as %v, want %v", got, want)
	}

	mapCtx = &direct.MapContext{}
	spec := FirestoreDatabaseSpec_v1beta1_FromProto(mapCtx, &pb.Database{AppEngineIntegrationMode: pb.Database_DISABLED})
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase proto to spec: %v", err)
	}
	if spec.AppEngineIntegrationMode == nil || *spec.AppEngineIntegrationMode != appEngineIntegrationMode {
		t.Errorf("appEngineIntegrationMode mapped from proto as %v, want %q", spec.AppEngineIntegrationMode, appEngineIntegrationMode)
	}
}

func TestFirestoreDatabaseNewFieldsMapping(t *testing.T) {
	edition := "ENTERPRISE"
	firestoreAccess := "DATA_ACCESS_MODE_DISABLED"
	mongodbAccess := "DATA_ACCESS_MODE_ENABLED"
	realtimeMode := "REALTIME_UPDATES_MODE_DISABLED"

	spec := &krm.FirestoreDatabaseSpec{
		DatabaseEdition:                 &edition,
		FirestoreDataAccessMode:         &firestoreAccess,
		MongodbCompatibleDataAccessMode: &mongodbAccess,
		RealtimeUpdatesMode:             &realtimeMode,
	}

	mapCtx := &direct.MapContext{}
	proto := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, spec)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping spec to proto: %v", err)
	}

	if got, want := proto.GetDatabaseEdition(), pb.Database_ENTERPRISE; got != want {
		t.Errorf("databaseEdition = %v, want %v", got, want)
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

	// Round-trip back from proto to spec
	mapCtx = &direct.MapContext{}
	outSpec := FirestoreDatabaseSpec_v1beta1_FromProto(mapCtx, proto)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping proto to spec: %v", err)
	}
	if outSpec.DatabaseEdition == nil || *outSpec.DatabaseEdition != edition {
		t.Errorf("roundtrip DatabaseEdition = %v, want %v", outSpec.DatabaseEdition, edition)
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

func TestFirestoreDatabaseCmekConfigMapping(t *testing.T) {
	kmsKey := "projects/test-project/locations/nam5/keyRings/test-ring/cryptoKeys/test-key"
	mapCtx := &direct.MapContext{}

	spec := &krm.FirestoreDatabaseSpec{
		CmekConfig: &krm.Database_CmekConfig{
			KMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
				External: kmsKey,
			},
		},
	}

	proto := FirestoreDatabaseSpec_v1beta1_ToProto(mapCtx, spec)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase spec to proto: %v", err)
	}
	if proto.GetCmekConfig() == nil || proto.GetCmekConfig().GetKmsKeyName() != kmsKey {
		t.Errorf("cmekConfig.kmsKeyName = %v, want %q", proto.GetCmekConfig(), kmsKey)
	}

	mapCtx = &direct.MapContext{}
	fromProtoSpec := FirestoreDatabaseSpec_v1beta1_FromProto(mapCtx, proto)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase proto to spec: %v", err)
	}
	if fromProtoSpec.CmekConfig == nil || fromProtoSpec.CmekConfig.KMSKeyRef == nil || fromProtoSpec.CmekConfig.KMSKeyRef.External != kmsKey {
		t.Errorf("fromProtoSpec.CmekConfig.KMSKeyRef = %v, want %q", fromProtoSpec.CmekConfig, kmsKey)
	}

	// Test ObservedState
	observedProto := &pb.Database{
		CmekConfig: &pb.Database_CmekConfig{
			KmsKeyName:       kmsKey,
			ActiveKeyVersion: []string{kmsKey + "/cryptoKeyVersions/1"},
		},
	}
	mapCtx = &direct.MapContext{}
	observedState := FirestoreDatabaseObservedState_FromProto(mapCtx, observedProto)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("mapping FirestoreDatabase observed state from proto: %v", err)
	}
	if observedState.CmekConfig == nil || len(observedState.CmekConfig.ActiveKeyVersion) != 1 || observedState.CmekConfig.ActiveKeyVersion[0] != kmsKey+"/cryptoKeyVersions/1" {
		t.Errorf("observedState.CmekConfig = %v, want activeKeyVersion %v", observedState.CmekConfig, kmsKey+"/cryptoKeyVersions/1")
	}
}
