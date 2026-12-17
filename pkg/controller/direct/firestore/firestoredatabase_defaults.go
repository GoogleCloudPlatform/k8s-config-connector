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

package firestore

import pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"

func applyDatabaseTypeDefaultForUpdate(desired, actual *pb.Database, configuredType *string) {
	if configuredType == nil {
		desired.Type = actual.Type
		return
	}
	if desired.Type == pb.Database_DATABASE_TYPE_UNSPECIFIED {
		desired.Type = pb.Database_FIRESTORE_NATIVE
	}
}

func applyDatabaseEditionDefaultForUpdate(expected, actual *pb.Database, configuredEdition *string) {
	if configuredEdition == nil {
		expected.DatabaseEdition = actual.DatabaseEdition
		return
	}
	if expected.DatabaseEdition == pb.Database_DATABASE_EDITION_UNSPECIFIED {
		expected.DatabaseEdition = pb.Database_STANDARD
	}
}

func ApplyServerSideDefaults(in *pb.Database) {
	// Set default values to make sure firestore database is "declarative-friendly".
	if in.DatabaseEdition == pb.Database_DATABASE_EDITION_UNSPECIFIED {
		in.DatabaseEdition = pb.Database_STANDARD
	}
	if in.Type == pb.Database_DATABASE_TYPE_UNSPECIFIED {
		in.Type = pb.Database_FIRESTORE_NATIVE
	}
	if in.AppEngineIntegrationMode == pb.Database_APP_ENGINE_INTEGRATION_MODE_UNSPECIFIED {
		in.AppEngineIntegrationMode = pb.Database_DISABLED
	}
	if in.DeleteProtectionState == pb.Database_DELETE_PROTECTION_STATE_UNSPECIFIED {
		in.DeleteProtectionState = pb.Database_DELETE_PROTECTION_DISABLED
	}
	if in.ConcurrencyMode == pb.Database_CONCURRENCY_MODE_UNSPECIFIED {
		if in.DatabaseEdition == pb.Database_ENTERPRISE {
			in.ConcurrencyMode = pb.Database_OPTIMISTIC
		} else {
			in.ConcurrencyMode = pb.Database_PESSIMISTIC
		}
	}
	if in.PointInTimeRecoveryEnablement == pb.Database_POINT_IN_TIME_RECOVERY_ENABLEMENT_UNSPECIFIED {
		in.PointInTimeRecoveryEnablement = pb.Database_POINT_IN_TIME_RECOVERY_DISABLED
	}
}
