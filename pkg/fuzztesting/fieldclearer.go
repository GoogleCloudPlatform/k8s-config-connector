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

package fuzztesting

import (
	"google.golang.org/protobuf/reflect/protoreflect"
	"k8s.io/apimachinery/pkg/util/sets"
)

// fieldClearer clears the fields that one fuzz direction must not fuzz.
//
// A populated field is cleared if its most specific declaration (the longest
// declared path that is the field or one of its ancestors) is an ignored path,
// unless a target path is nested below it. In that case the field is kept and
// only its non-target contents are cleared; containers that end up empty are
// pruned, exactly as if the ancestor had been cleared. A path that is both a
// target and ignored (a FieldSetCollision) is ignored.
type fieldClearer struct {
	targets         sets.Set[string]
	ignored         sets.Set[string]
	targetAncestors sets.Set[string]
}

func newFieldClearer(targets, ignored sets.Set[string]) *fieldClearer {
	c := &fieldClearer{
		ignored:         normalizeFieldPaths(ignored),
		targets:         sets.New[string](),
		targetAncestors: sets.New[string](),
	}
	for t := range normalizeFieldPaths(targets) {
		if c.ignored.Has(t) {
			continue
		}
		c.targets.Insert(t)
		c.targetAncestors.Insert(strictAncestors(t)...)
	}
	return c
}

type clearAction int

const (
	keepField clearAction = iota
	clearField
	pruneField
)

func (c *fieldClearer) action(path string) clearAction {
	for p := path; p != ""; p = parentFieldPath(p) {
		if c.ignored.Has(p) {
			if c.targetAncestors.Has(path) {
				return pruneField
			}
			return clearField
		}
		if c.targets.Has(p) {
			return keepField
		}
	}
	return keepField
}

// Clear clears the fields of msg that must not be fuzzed.
func (c *fieldClearer) Clear(msg protoreflect.Message) {
	c.clearMessage("", msg)
}

func (c *fieldClearer) clearMessage(prefix string, msg protoreflect.Message) {
	msg.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		path := prefix + "." + string(fd.Name())
		switch c.action(path) {
		case clearField:
			msg.Clear(fd)
		case pruneField:
			if !c.clearChildren(path, msg, fd, v, true) {
				msg.Clear(fd)
			}
		default:
			c.clearChildren(path, msg, fd, v, false)
		}
		return true
	})
}

// clearChildren applies the clearer below a field. With prune set, it drops
// list elements / map values / the message itself when they end up empty,
// and returns false if nothing is left of the field.
func (c *fieldClearer) clearChildren(path string, msg protoreflect.Message, fd protoreflect.FieldDescriptor, v protoreflect.Value, prune bool) bool {
	switch {
	case fd.IsList():
		if fd.Kind() != protoreflect.MessageKind && fd.Kind() != protoreflect.GroupKind {
			return !prune
		}
		list := v.List()
		var kept []protoreflect.Value
		for i := 0; i < list.Len(); i++ {
			el := list.Get(i)
			c.clearMessage(path+"[]", el.Message())
			if !prune || !hasNoSetFields(el.Message()) {
				kept = append(kept, el)
			}
		}
		if !prune || len(kept) == list.Len() {
			return list.Len() > 0
		}
		if len(kept) == 0 {
			return false
		}
		newList := msg.NewField(fd).List()
		for _, el := range kept {
			newList.Append(el)
		}
		msg.Set(fd, protoreflect.ValueOfList(newList))
		return true
	case fd.IsMap():
		if fd.MapValue().Kind() != protoreflect.MessageKind && fd.MapValue().Kind() != protoreflect.GroupKind {
			return !prune
		}
		m := v.Map()
		var empty []protoreflect.MapKey
		m.Range(func(k protoreflect.MapKey, val protoreflect.Value) bool {
			c.clearMessage(path+"[]", val.Message())
			if prune && hasNoSetFields(val.Message()) {
				empty = append(empty, k)
			}
			return true
		})
		for _, k := range empty {
			m.Clear(k)
		}
		return m.Len() > 0
	case fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind:
		c.clearMessage(path, v.Message())
		return !prune || !hasNoSetFields(v.Message())
	default:
		// Scalars have no children: nothing below them can be a target.
		return !prune
	}
}
