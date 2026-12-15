// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// clockSkew is how far the clock of this machine and the timestamps of the audit log may be apart.
const clockSkew = 15 * time.Second

// leadership is a stretch of time in which one cluster was meant to lead.
type leadership struct {
	leader *Cluster
	// from is when the command that made the cluster the leader started.
	from time.Time
	// until is when the command that moved the lead away returned. It is zero while the
	// cluster leads.
	until time.Time
}

// expectedCreate is a single intentional resource creation made after the first handover,
// such as a day-2 namespace test resource.
type expectedCreate struct {
	method string
	from   time.Time
	until  time.Time
}

// ExpectCreate records one intentional resource creation in [from, until] so CreatedAgain
// exempts at most one matching audit-log entry in that window while still flagging duplicates.
func (e *Env) ExpectCreate(method string, from, until time.Time) {
	e.expectedCreates = append(e.expectedCreates, expectedCreate{
		method: method,
		from:   from,
		until:  until,
	})
}

// Leads records that a cluster leads from the given moment on.
func (e *Env) Leads(c *Cluster, from time.Time) {
	e.timeline = append(e.timeline, leadership{leader: c, from: from})
}

// HandedOver records that the last leader had stopped by the given moment.
func (e *Env) HandedOver(until time.Time) {
	if len(e.timeline) > 0 {
		e.timeline[len(e.timeline)-1].until = until
	}
}

// CurrentLeader returns the most recently recorded leader in the run's timeline.
func (e *Env) CurrentLeader() *Cluster {
	if len(e.timeline) == 0 {
		return nil
	}
	return e.timeline[len(e.timeline)-1].leader
}

// Write is one change to GCP that the audit log attributes to one of the run's clusters.
type Write struct {
	at        time.Time
	principal string
	method    string
	resource  string
}

func (w Write) String() string {
	return fmt.Sprintf("%s %s %s by %s", w.at.UTC().Format(time.RFC3339), w.method, w.resource, w.principal)
}

// creates reports whether the write created a resource, or tried to. API methods are named
// like google.pubsub.v1.Publisher.CreateTopic, storage.buckets.create or v1.compute.networks.insert.
func (w Write) creates() bool {
	method := strings.ToLower(w.method[strings.LastIndexAny(w.method, "./")+1:])
	return strings.HasPrefix(method, "create") || strings.HasPrefix(method, "insert")
}

// writes returns the changes that Config Connector made to GCP since the given moment, from
// the Admin Activity audit log across all participating projects. That log records every create,
// update and delete, also the ones that fail. Config Connector runs as a different service account
// on each cluster, so every change names its cluster.
func (e *Env) writes(ctx context.Context, since time.Time) ([]Write, error) {
	var gsas []string
	for _, c := range e.clusters {
		gsas = append(gsas, c.GSA)
	}
	gsaFilter := `"` + strings.Join(gsas, `" OR "`) + `"`

	var found []Write
	for _, proj := range e.Projects() {
		filter := fmt.Sprintf(`logName="projects/%s/logs/cloudaudit.googleapis.com%%2Factivity" AND protoPayload.authenticationInfo.principalEmail=(%s) AND timestamp>="%s"`,
			proj, gsaFilter, since.UTC().Format(time.RFC3339))
		res, err := e.gcloudCommand(ctx, command{
			name:       "gcloud",
			args:       []string{"logging", "read", filter, "--project=" + proj, "--format=json", "--order=asc", "--limit=5000"},
			omitOutput: true,
		})
		if err != nil {
			return nil, err
		}
		var entries []struct {
			Timestamp time.Time `json:"timestamp"`
			Operation struct {
				Last bool `json:"last"`
			} `json:"operation"`
			ProtoPayload struct {
				AuthenticationInfo struct {
					PrincipalEmail string `json:"principalEmail"`
				} `json:"authenticationInfo"`
				MethodName   string `json:"methodName"`
				ResourceName string `json:"resourceName"`
			} `json:"protoPayload"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &entries); err != nil {
			return nil, fmt.Errorf("reading the audit log in %s: %w", proj, err)
		}
		for _, entry := range entries {
			// A long-running operation is logged when it starts and when it ends. Count it once.
			if entry.Operation.Last {
				continue
			}
			found = append(found, Write{
				at:        entry.Timestamp,
				principal: entry.ProtoPayload.AuthenticationInfo.PrincipalEmail,
				method:    entry.ProtoPayload.MethodName,
				resource:  entry.ProtoPayload.ResourceName,
			})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].at.Before(found[j].at)
	})
	return found, nil
}

// AuditedWrites returns the changes that the run's clusters made to GCP since the given
// moment. lastChange is when the tests made their last change through Config Connector; the
// audit log trails by a minute or two, so this waits until the log shows that change.
func (e *Env) AuditedWrites(ctx context.Context, t *testing.T, since, lastChange time.Time) ([]Write, error) {
	t.Helper()
	return e.AuditedWritesFor(ctx, t, since, lastChange, e.lastTopicName())
}

// AuditedWritesFor waits until the audit log shows a write by the last recorded leader to a
// resource matching resourceMatch at or after lastChange, and returns all writes since since.
func (e *Env) AuditedWritesFor(ctx context.Context, t *testing.T, since, lastChange time.Time, resourceMatch string) ([]Write, error) {
	t.Helper()
	if len(e.timeline) == 0 {
		return nil, fmt.Errorf("no leader was recorded")
	}
	last := e.timeline[len(e.timeline)-1].leader

	var found []Write
	err := Poll(ctx, t, "the last change in the audit log", 8*time.Minute, 20*time.Second, func() (bool, string, error) {
		var err error
		if found, err = e.writes(ctx, since); err != nil {
			return false, "", err
		}
		for _, w := range found {
			if matchesAuditedWrite(w, last.GSA, resourceMatch, lastChange) {
				return true, fmt.Sprintf("%d writes logged", len(found)), nil
			}
		}
		return false, fmt.Sprintf("%d writes logged, the last change is not among them", len(found)), nil
	})
	return found, err
}

func matchesAuditedWrite(w Write, principal, resourceMatch string, lastChange time.Time) bool {
	return w.principal == principal && strings.Contains(w.resource, resourceMatch) && !w.at.Before(lastChange.Add(-clockSkew))
}

// SingleWriter returns what in the audit log speaks against "only the leader of the time
// writes to GCP" for the run's recorded timeline.
func (e *Env) SingleWriter(t *testing.T, writes []Write) []string {
	t.Helper()
	return singleWriter(t, e.timeline, writes)
}

// CreatedAgain returns the writes that created a resource after the first handover started,
// excluding any single intentional creation recorded with ExpectCreate.
func (e *Env) CreatedAgain(writes []Write) []Write {
	return createdAgain(e.timeline, writes, e.expectedCreates...)
}

// sortWrites sorts writes into the stretches of the timeline. byLeadership[i] counts the
// writes that the leader of stretch i made in it. stray holds the writes of a cluster at a
// time when it was not meant to lead.
//
// While a failover command runs, the lead moves at a moment that only the clusters know. In
// that time a write of either cluster counts as the leader's.
func sortWrites(timeline []leadership, writes []Write) (byLeadership []int, stray []Write) {
	byLeadership = make([]int, len(timeline))
	for _, w := range writes {
		allowed := false
		for i, l := range timeline {
			if w.principal != l.leader.GSA {
				continue
			}
			if w.at.Before(l.from.Add(-clockSkew)) || (!l.until.IsZero() && w.at.After(l.until.Add(clockSkew))) {
				continue
			}
			byLeadership[i]++
			allowed = true
			break
		}
		if !allowed {
			stray = append(stray, w)
		}
	}
	return byLeadership, stray
}

// singleWriter returns what in the audit log speaks against "only the leader of the time
// writes to GCP".
func singleWriter(t *testing.T, timeline []leadership, writes []Write) []string {
	t.Helper()
	byLeadership, stray := sortWrites(timeline, writes)
	var problems []string
	for i, l := range timeline {
		until := "now"
		if !l.until.IsZero() {
			until = l.until.UTC().Format(time.TimeOnly)
		}
		t.Logf("cluster %s led from %s to %s and made %d writes", l.leader.Key, l.from.UTC().Format(time.TimeOnly), until, byLeadership[i])
		if byLeadership[i] == 0 {
			// Without a write of every leader the log could not show a second writer either.
			problems = append(problems, fmt.Sprintf("the log shows no write of cluster %s while it led (from %s to %s), so the check proves nothing",
				l.leader.Key, l.from.UTC().Format(time.TimeOnly), until))
		}
	}
	for _, w := range stray {
		problems = append(problems, "a cluster wrote to GCP while it was not the leader: "+w.String())
	}
	return problems
}

// createdAgain returns the writes that created a resource after the first leader had started
// to hand over. The first leader creates every resource once. A cluster that takes over finds
// them; when it creates one, it did not know of the first leader's.
//
// Each expectedCreate window exempts at most one matching creation made intentionally during
// that window (for example, a day-2 namespace test resource).
func createdAgain(timeline []leadership, writes []Write, expected ...expectedCreate) []Write {
	if len(timeline) < 2 {
		return nil
	}
	firstHandover := timeline[1].from
	used := make([]bool, len(expected))
	var again []Write
	for _, w := range writes {
		if !w.creates() || !w.at.After(firstHandover.Add(clockSkew)) {
			continue
		}
		exempt := false
		for i, exp := range expected {
			if used[i] || w.method != exp.method {
				continue
			}
			if !w.at.Before(exp.from.Add(-clockSkew)) && !w.at.After(exp.until.Add(clockSkew)) {
				used[i] = true
				exempt = true
				break
			}
		}
		if !exempt {
			again = append(again, w)
		}
	}
	return again
}
