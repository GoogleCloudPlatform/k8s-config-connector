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

// +tool:fuzz-gen
// proto.message: google.cloud.binaryauthorization.v1.Attestor
// api.group: binaryauthorization.cnrm.cloud.google.com

package binaryauthorization

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
	api "google.golang.org/api/binaryauthorization/v1"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(binaryAuthorizationAttestorFuzzer())
}

func binaryAuthorizationAttestorFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.Attestor{},
		BinaryAuthorizationAttestorSpec_FromAPI,
		BinaryAuthorizationAttestorSpec_ToAPI,
		BinaryAuthorizationAttestorStatus_FromAPI,
		BinaryAuthorizationAttestorStatus_ToAPI,
	)

	// Fields comparison:
	// Spec:
	// - description -> Attestor.Description
	// - userOwnedDrydockNote -> Attestor.UserOwnedGrafeasNote
	//   - noteRef.external -> UserOwnedGrafeasNote.NoteReference
	//   - publicKeys -> UserOwnedGrafeasNote.PublicKeys
	//     - asciiArmoredPgpPublicKey -> AttestorPublicKey.AsciiArmoredPgpPublicKey
	//     - comment -> AttestorPublicKey.Comment
	//     - id -> AttestorPublicKey.Id
	//     - pkixPublicKey -> AttestorPublicKey.PkixPublicKey
	//       - publicKeyPem -> PkixPublicKey.PublicKeyPem
	//       - signatureAlgorithm -> PkixPublicKey.SignatureAlgorithm
	// Status:
	// - updateTime -> Attestor.UpdateTime
	// - userOwnedDrydockNote.delegationServiceAccountEmail -> UserOwnedGrafeasNote.DelegationServiceAccountEmail

	f.SpecField(".Description")
	f.SpecField(".UserOwnedGrafeasNote")
	f.SpecField(".UserOwnedGrafeasNote.NoteReference")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys[].AsciiArmoredPgpPublicKey")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys[].Comment")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys[].Id")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys[].PkixPublicKey")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys[].PkixPublicKey.PublicKeyPem")
	f.SpecField(".UserOwnedGrafeasNote.PublicKeys[].PkixPublicKey.SignatureAlgorithm")

	f.Unimplemented_NotYetTriaged(".UserOwnedGrafeasNote.PublicKeys[].PkixPublicKey.KeyId")

	f.StatusField(".UpdateTime")
	f.StatusField(".UserOwnedGrafeasNote.DelegationServiceAccountEmail")

	f.IdentityField(".Name")
	f.IdentityField(".Etag")
	f.IdentityField(".UpdateTime")

	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")
	f.Ignore_JSONBookkeeping(".UserOwnedGrafeasNote.ForceSendFields")
	f.Ignore_JSONBookkeeping(".UserOwnedGrafeasNote.NullFields")
	f.Ignore_JSONBookkeeping(".UserOwnedGrafeasNote.PublicKeys[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".UserOwnedGrafeasNote.PublicKeys[].NullFields")
	f.Ignore_JSONBookkeeping(".UserOwnedGrafeasNote.PublicKeys[].PkixPublicKey.ForceSendFields")
	f.Ignore_JSONBookkeeping(".UserOwnedGrafeasNote.PublicKeys[].PkixPublicKey.NullFields")

	return f
}
