// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v1beta1

import "testing"

func TestTagsTagBindingIdentityEncodedParent(t *testing.T) {
	externalRef := "tagBindings/%2F%2Fsecretmanager.googleapis.com%2Fprojects%2F123%2Fsecrets%2Fsecret-1/tagValues/456"

	id := &TagsTagBindingIdentity{}
	if err := id.FromExternal(externalRef); err != nil {
		t.Fatalf("FromExternal(%q): %v", externalRef, err)
	}

	if got, want := id.Parent, "%2F%2Fsecretmanager.googleapis.com%2Fprojects%2F123%2Fsecrets%2Fsecret-1"; got != want {
		t.Errorf("Parent = %q, want %q", got, want)
	}
	if got, want := id.TagValue, "456"; got != want {
		t.Errorf("TagValue = %q, want %q", got, want)
	}
	if got := id.String(); got != externalRef {
		t.Errorf("String() = %q, want %q", got, externalRef)
	}
}
