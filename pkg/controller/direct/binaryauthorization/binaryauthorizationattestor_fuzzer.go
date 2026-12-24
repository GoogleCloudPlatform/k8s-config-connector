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
	pb "cloud.google.com/go/binaryauthorization/apiv1/binaryauthorizationpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMSpecFuzzer(binaryAuthorizationAttestorFuzzer())
}

func binaryAuthorizationAttestorFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Attestor{},
		BinaryAuthorizationAttestorSpec_FromProto, BinaryAuthorizationAttestorSpec_ToProto,
	)

	// Comparison of KRM BinaryAuthorizationAttestorSpec fields with google.cloud.binaryauthorization.v1.Attestor proto fields:
	//
	// Mapped KRM Spec fields:
	// - Description (*string)                                                                  -> f.SpecField(".description")
	// - UserOwnedDrydockNote (*AttestorUserOwnedDrydockNote)                                   -> f.SpecField(".user_owned_grafeas_note")
	// - UserOwnedDrydockNote.NoteRef.External (AttestorNoteRef)                                -> f.SpecField(".user_owned_grafeas_note.note_reference")
	// - UserOwnedDrydockNote.PublicKeys ([]AttestorPublicKeys)                                 -> f.SpecField(".user_owned_grafeas_note.public_keys")
	// - UserOwnedDrydockNote.PublicKeys[].Comment (*string)                                    -> f.SpecField(".user_owned_grafeas_note.public_keys[].comment")
	// - UserOwnedDrydockNote.PublicKeys[].Id (*string)                                         -> f.SpecField(".user_owned_grafeas_note.public_keys[].id")
	// - UserOwnedDrydockNote.PublicKeys[].AsciiArmoredPgpPublicKey (*string)                   -> f.SpecField(".user_owned_grafeas_note.public_keys[].ascii_armored_pgp_public_key")
	// - UserOwnedDrydockNote.PublicKeys[].PkixPublicKey (*AttestorPkixPublicKey)               -> f.SpecField(".user_owned_grafeas_note.public_keys[].pkix_public_key")
	// - UserOwnedDrydockNote.PublicKeys[].PkixPublicKey.PublicKeyPem (*string)                 -> f.SpecField(".user_owned_grafeas_note.public_keys[].pkix_public_key.public_key_pem")
	// - UserOwnedDrydockNote.PublicKeys[].PkixPublicKey.SignatureAlgorithm (*string)           -> f.SpecField(".user_owned_grafeas_note.public_keys[].pkix_public_key.signature_algorithm")
	//
	// Unmapped KRM Spec fields:
	// - ProjectRef (refs.ProjectRef)                                                           -> Parent project, not in Attestor proto body
	// - ResourceID (*string)                                                                   -> Attestor name/ID, mapped to Identity
	//
	// Proto fields not mapped in Spec:
	// - .name                                                                                  -> f.Unimplemented_Identity(".name")
	// - .update_time                                                                           -> f.Unimplemented_NotYetTriaged(".update_time")
	// - .etag                                                                                  -> f.Unimplemented_Etag()
	// - .user_owned_grafeas_note.delegation_service_account_email                              -> f.Unimplemented_NotYetTriaged(".user_owned_grafeas_note.delegation_service_account_email")
	// - .user_owned_grafeas_note.public_keys[].pkix_public_key.key_id                          -> f.Unimplemented_NotYetTriaged(".user_owned_grafeas_note.public_keys[].pkix_public_key.key_id")

	f.SpecField(".description")
	f.SpecField(".user_owned_grafeas_note")
	f.SpecField(".user_owned_grafeas_note.note_reference")
	f.SpecField(".user_owned_grafeas_note.public_keys")
	f.SpecField(".user_owned_grafeas_note.public_keys[].comment")
	f.SpecField(".user_owned_grafeas_note.public_keys[].id")
	f.SpecField(".user_owned_grafeas_note.public_keys[].ascii_armored_pgp_public_key")
	f.SpecField(".user_owned_grafeas_note.public_keys[].pkix_public_key")
	f.SpecField(".user_owned_grafeas_note.public_keys[].pkix_public_key.public_key_pem")
	f.SpecField(".user_owned_grafeas_note.public_keys[].pkix_public_key.signature_algorithm")

	f.Unimplemented_Identity(".name")
	f.Unimplemented_Etag()
	f.Unimplemented_NotYetTriaged(".update_time")
	f.Unimplemented_NotYetTriaged(".user_owned_grafeas_note.delegation_service_account_email")
	f.Unimplemented_NotYetTriaged(".user_owned_grafeas_note.public_keys[].pkix_public_key.key_id")

	return f
}
