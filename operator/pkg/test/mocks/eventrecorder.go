// Copyright 2022 Google LLC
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

package mocks

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/reference"
)

type eventParams struct {
	object    *v1.ObjectReference
	eventtype string
	reason    string
	message   string
}

type MockEventRecorder struct {
	mu     sync.Mutex
	t      *testing.T
	scheme *runtime.Scheme
	events []*eventParams
}

func NewMockEventRecorder(t *testing.T, scheme *runtime.Scheme) *MockEventRecorder {
	return &MockEventRecorder{t: t, scheme: scheme}
}

func (r *MockEventRecorder) Event(object runtime.Object, eventtype, reason, message string) {
	r.addEvent(object, eventtype, reason, message)
}

func (r *MockEventRecorder) Eventf(object runtime.Object, eventtype, reason, messageFmt string, args ...interface{}) {
	r.addEvent(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

func (r *MockEventRecorder) PastEventf(object runtime.Object, _ metav1.Time, eventtype, reason, messageFmt string, args ...interface{}) {
	r.addEvent(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

func (r *MockEventRecorder) AnnotatedEventf(object runtime.Object, _ map[string]string, eventtype, reason, messageFmt string, args ...interface{}) {
	r.addEvent(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

func (r *MockEventRecorder) addEvent(object runtime.Object, eventtype, reason, message string) {
	ref, err := reference.GetReference(r.scheme, object)
	if err != nil {
		r.t.Fatalf("could not get ObjectReference to Object %v: %v", object, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, &eventParams{
		object:    ref,
		eventtype: eventtype,
		reason:    reason,
		message:   message,
	})
}

func (r *MockEventRecorder) AssertEventRecorded(kind string, nn types.NamespacedName, eventtype, reason, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.object.Kind == kind &&
			e.object.Namespace == nn.Namespace &&
			e.object.Name == nn.Name &&
			e.eventtype == eventtype &&
			e.reason == reason &&
			e.message == message {
			return
		}
	}
	r.t.Errorf("event with type '%v', reason '%v', and message '%v' not recorded for object with kind %v and name %v", eventtype, reason, message, kind, nn)
}

func (r *MockEventRecorder) AssertEventRecordedContaining(kind string, nn types.NamespacedName, eventtype, reason string, substrings ...string) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.object.Kind != kind ||
			e.object.Namespace != nn.Namespace ||
			e.object.Name != nn.Name ||
			e.eventtype != eventtype ||
			e.reason != reason {
			continue
		}
		matchedAll := true
		for _, sub := range substrings {
			if !strings.Contains(e.message, sub) {
				matchedAll = false
				break
			}
		}
		if matchedAll {
			return
		}
	}
	r.t.Errorf("event with type %q, reason %q, and message containing %q not recorded for object with kind %v and name %v; recorded events: %v", eventtype, reason, substrings, kind, nn, r.formatEventsLocked())
}

func (r *MockEventRecorder) AssertNoEventWithReason(kind string, nn types.NamespacedName, reason string) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.object.Kind == kind &&
			e.object.Namespace == nn.Namespace &&
			e.object.Name == nn.Name &&
			e.reason == reason {
			r.t.Errorf("unexpected event with reason %q recorded for object with kind %v and name %v: type=%q message=%q", reason, kind, nn, e.eventtype, e.message)
			return
		}
	}
}

func (r *MockEventRecorder) EventCountWithReason(kind string, nn types.NamespacedName, reason string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, e := range r.events {
		if e.object.Kind == kind &&
			e.object.Namespace == nn.Namespace &&
			e.object.Name == nn.Name &&
			e.reason == reason {
			count++
		}
	}
	return count
}

func (r *MockEventRecorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

func (r *MockEventRecorder) formatEventsLocked() []string {
	out := make([]string, 0, len(r.events))
	for _, e := range r.events {
		out = append(out, fmt.Sprintf("[%s/%s %s %s: %s]", e.object.Kind, e.object.Name, e.eventtype, e.reason, e.message))
	}
	return out
}
