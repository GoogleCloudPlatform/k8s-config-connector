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

	"gopkg.in/yaml.v2"
)

// testResource is one kind of Config Connector object that the tests create.
type testResource struct {
	kind string
	crd  string
	// generatedID is true when the GCP service chooses the resource's ID. A new leader that
	// does not know that ID creates the resource a second time.
	generatedID bool
}

// testResources cover the three kinds of controller:
//
//   - PubSubTopic and StorageBucket: Terraform-based controller, the object's name is the ID
//   - MonitoringNotificationChannel: Terraform-based controller, the service generates the ID
//   - MonitoringGroup: DCL-based controller, the service generates the ID
//   - MonitoringDashboard: direct controller, the object's name is the ID
var testResources = []testResource{
	{kind: "PubSubTopic", crd: "pubsubtopics.pubsub.cnrm.cloud.google.com"},
	{kind: "StorageBucket", crd: "storagebuckets.storage.cnrm.cloud.google.com"},
	{kind: "MonitoringNotificationChannel", crd: "monitoringnotificationchannels.monitoring.cnrm.cloud.google.com", generatedID: true},
	{kind: "MonitoringGroup", crd: "monitoringgroups.monitoring.cnrm.cloud.google.com", generatedID: true},
	{kind: "MonitoringDashboard", crd: "monitoringdashboards.monitoring.cnrm.cloud.google.com"},
}

// changeLabel is the label on the topic that the tests change to see who writes to GCP.
const changeLabel = "change"

func (e *Env) topicName() string  { return e.marker() + "-topic" }
func (e *Env) dataBucket() string { return e.marker() + "-data-" + e.cfg.project }

// lastTopicName returns the PubSubTopic that ChangeTopic updates last.
func (e *Env) lastTopicName() string {
	if len(e.cfg.namespaces) > 0 {
		return e.marker() + "-" + e.cfg.namespaces[len(e.cfg.namespaces)-1] + "-topic"
	}
	return e.topicName()
}

// ResourceManifest is applied to both clusters, as a GitOps tool would do it. Every GCP
// resource in it is free of charge and holds no data.
//
// The topic's label differs from invocation to invocation. So the leader also writes to GCP
// when the checks run again on an environment that has the resources already, and the
// audit-log check has a write of every leader to look at.
func (e *Env) ResourceManifest() string {
	if e.customManifest != "" {
		return e.customManifest
	}
	if len(e.cfg.namespaces) > 0 {
		var manifests []string
		for i, ns := range e.cfg.namespaces {
			proj := e.Projects()[i%len(e.Projects())]
			manifests = append(manifests, e.NamespacedResourceManifest(ns, proj))
		}
		return strings.Join(manifests, "\n---\n")
	}

	replacer := strings.NewReplacer(
		"${MARK}", e.marker(),
		"${TOPIC}", e.topicName(),
		"${DATA_BUCKET}", e.dataBucket(),
		"${NAMESPACE}", testNamespace,
		"${PURPOSE}", purposeLabel,
		"${CHANGE_LABEL}", changeLabel,
		"${CHANGE}", e.firstChange,
	)
	return replacer.Replace(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: ${TOPIC}
  namespace: ${NAMESPACE}
  labels:
    purpose: ${PURPOSE}
    ${CHANGE_LABEL}: ${CHANGE}
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: ${DATA_BUCKET}
  namespace: ${NAMESPACE}
  labels:
    purpose: ${PURPOSE}
  annotations:
    cnrm.cloud.google.com/force-destroy: "true"
spec:
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringNotificationChannel
metadata:
  name: ${MARK}-channel
  namespace: ${NAMESPACE}
spec:
  type: webhook_basicauth
  labels:
    url: http://hooks.example.com/notifications
    username: admin
  sensitiveLabels:
    password:
      valueFrom:
        secretKeyRef:
          name: ${MARK}-secret
          key: password
  description: "temporary: ${MARK}"
  enabled: false
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringGroup
metadata:
  name: ${MARK}-group
  namespace: ${NAMESPACE}
spec:
  displayName: "temporary: ${MARK} group"
  filter: resource.metadata.name=has_substring("${MARK}-nothing")
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringDashboard
metadata:
  name: ${MARK}-dashboard
  namespace: ${NAMESPACE}
spec:
  displayName: "temporary: ${MARK} dashboard"
  columnLayout:
    columns:
      - weight: 1
        widgets:
          - title: "HA end-to-end test"
            text:
              content: "temporary: ${MARK}"
              format: MARKDOWN
---
apiVersion: v1
kind: Secret
metadata:
  name: ${MARK}-secret
  namespace: ${NAMESPACE}
type: Opaque
stringData:
  password: "${MARK}-secret-val"
`)
}

// NamespacedResourceManifest returns 6 Config Connector test objects (3 with service-generated IDs)
// for a single namespace, targeted at project.
func (e *Env) NamespacedResourceManifest(ns, project string) string {
	replacer := strings.NewReplacer(
		"${MARK}", e.marker()+"-"+ns,
		"${NAMESPACE}", ns,
		"${PURPOSE}", purposeLabel,
		"${CHANGE_LABEL}", changeLabel,
		"${CHANGE}", e.firstChange,
		"${PROJECT}", project,
	)
	return replacer.Replace(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: ${MARK}-topic
  namespace: ${NAMESPACE}
  labels:
    purpose: ${PURPOSE}
    ${CHANGE_LABEL}: ${CHANGE}
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: ${MARK}-bucket
  namespace: ${NAMESPACE}
  labels:
    purpose: ${PURPOSE}
  annotations:
    cnrm.cloud.google.com/force-destroy: "true"
spec:
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringDashboard
metadata:
  name: ${MARK}-dashboard
  namespace: ${NAMESPACE}
spec:
  displayName: "temporary: ${MARK} dashboard"
  columnLayout:
    columns:
      - weight: 1
        widgets:
          - title: "HA test"
            text:
              content: "temporary: ${MARK}"
              format: MARKDOWN
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringNotificationChannel
metadata:
  name: ${MARK}-ch1
  namespace: ${NAMESPACE}
spec:
  type: email
  labels:
    email_address: ${MARK}-1@example.com
  description: "temporary: ${MARK} channel 1"
  enabled: false
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringNotificationChannel
metadata:
  name: ${MARK}-ch2
  namespace: ${NAMESPACE}
spec:
  type: email
  labels:
    email_address: ${MARK}-2@example.com
  description: "temporary: ${MARK} channel 2"
  enabled: false
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringGroup
metadata:
  name: ${MARK}-group
  namespace: ${NAMESPACE}
spec:
  displayName: "temporary: ${MARK} group"
  filter: resource.metadata.name=has_substring("${MARK}-nothing")
`)
}

type condition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func findCondition(conditions []condition, conditionType string) condition {
	for _, c := range conditions {
		if c.Type == conditionType {
			return c
		}
	}
	return condition{}
}

// object is what the tests read of a Config Connector object.
type object struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name       string `json:"name"`
		Namespace  string `json:"namespace"`
		Generation int64  `json:"generation"`
	} `json:"metadata"`
	Spec struct {
		ResourceID string `json:"resourceID"`
	} `json:"spec"`
	Status struct {
		Conditions         []condition     `json:"conditions"`
		ObservedGeneration int64           `json:"observedGeneration"`
		Name               json.RawMessage `json:"name"`
		ExternalRef        json.RawMessage `json:"externalRef"`
	} `json:"status"`
}

func (o object) id() string {
	if o.Metadata.Namespace != "" && o.Metadata.Namespace != testNamespace {
		return o.Kind + "/" + o.Metadata.Namespace + "/" + o.Metadata.Name
	}
	return o.Kind + "/" + o.Metadata.Name
}

// upToDate reports whether Config Connector has reconciled the object.
func (o object) upToDate() bool {
	ready := findCondition(o.Status.Conditions, "Ready")
	return ready.Status == "True" && ready.Reason == "UpToDate"
}

// identity is how the object points at its GCP resource. A standby needs it from the leader.
func (o object) identity() string {
	return fmt.Sprintf("spec.resourceID=%q status.name=%s status.externalRef=%s", o.Spec.ResourceID, o.Status.Name, o.Status.ExternalRef)
}

func (o object) hasIdentity() bool {
	return o.Spec.ResourceID != "" || len(o.Status.Name) > 0 || len(o.Status.ExternalRef) > 0
}

// objects reads the test objects from one cluster, by kind and name.
func (e *Env) objects(ctx context.Context, c *Cluster) (map[string]object, error) {
	res, err := e.sh.run(ctx, command{
		name:  "kubectl",
		args:  []string{"--context=" + c.Context, "get", "-f", "-", "--ignore-not-found", "-o", "json"},
		stdin: e.ResourceManifest(),
	})
	if err != nil {
		return nil, err
	}
	found := map[string]object{}
	if strings.TrimSpace(res.Stdout) == "" {
		return found, nil
	}
	// kubectl prints a list, or the object itself when it found only one.
	var list struct {
		Kind  string   `json:"kind"`
		Items []object `json:"items"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &list); err != nil {
		return nil, err
	}
	if list.Kind != "List" {
		var single object
		if err := json.Unmarshal([]byte(res.Stdout), &single); err != nil {
			return nil, err
		}
		list.Items = []object{single}
	}
	for _, o := range list.Items {
		if o.Kind == "Secret" {
			continue
		}
		found[o.id()] = o
	}
	return found, nil
}

// SecretSynced verifies that the secret is present and that the MonitoringNotificationChannel referencing it reconciles Ready=True.
func (e *Env) SecretSynced(ctx context.Context, leader *Cluster) (bool, error) {
	channelName := e.marker() + "-channel"
	res, err := e.kubectl(ctx, leader, "-n", testNamespace, "get", "monitoringnotificationchannel", channelName, "-o", "jsonpath={.status.conditions[?(@.type==\"Ready\")].status},{.status.conditions[?(@.type==\"Ready\")].reason}")
	if err != nil {
		return false, err
	}
	parts := strings.Split(strings.TrimSpace(res.Stdout), ",")
	if len(parts) >= 2 && parts[0] == "True" && parts[1] == "UpToDate" {
		return true, nil
	}
	return false, fmt.Errorf("channel %s status is %s", channelName, strings.TrimSpace(res.Stdout))
}

// SplitYAMLDocuments splits a multi-document YAML string into non-empty YAML string documents.
func SplitYAMLDocuments(text string) []string {
	var docs []string
	raw := strings.Split(text, "\n---")
	for _, d := range raw {
		trimmed := strings.TrimSpace(d)
		if trimmed != "" {
			docs = append(docs, trimmed)
		}
	}
	return docs
}

func documentKey(doc string) string {
	var meta struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(doc), &meta); err != nil || meta.Kind == "" || meta.Metadata.Name == "" {
		return ""
	}
	if meta.Metadata.Namespace != "" {
		return meta.Kind + "/" + meta.Metadata.Namespace + "/" + meta.Metadata.Name
	}
	return meta.Kind + "/" + meta.Metadata.Name
}

func mergeManifests(base, incoming string) string {
	baseDocs := SplitYAMLDocuments(base)
	incDocs := SplitYAMLDocuments(incoming)

	order := []string{}
	docMap := make(map[string]string)

	for _, d := range baseDocs {
		k := documentKey(d)
		if k != "" {
			if _, ok := docMap[k]; !ok {
				order = append(order, k)
			}
			docMap[k] = d
		}
	}
	for _, d := range incDocs {
		k := documentKey(d)
		if k != "" {
			if _, ok := docMap[k]; !ok {
				order = append(order, k)
			}
			docMap[k] = d
		}
	}

	var result []string
	for _, k := range order {
		result = append(result, docMap[k])
	}
	return strings.Join(result, "\n---\n")
}

func (e *Env) expectedCustomObjectCount() int {
	docs := SplitYAMLDocuments(e.customManifest)
	count := 0
	for _, d := range docs {
		key := documentKey(d)
		if key != "" && !strings.HasPrefix(key, "Secret/") {
			count++
		}
	}
	return count
}

// NotReconciled returns the test objects that the leader has not brought up to date.
func (e *Env) NotReconciled(ctx context.Context, leader *Cluster) ([]string, error) {
	objects, err := e.objects(ctx, leader)
	if err != nil {
		return nil, err
	}
	expectedCount := len(testResources)
	if e.customManifest != "" {
		expectedCount = e.expectedCustomObjectCount()
	} else if len(e.cfg.namespaces) > 0 {
		expectedCount = 6 * len(e.cfg.namespaces)
	}
	var waiting []string
	if len(objects) != expectedCount {
		waiting = append(waiting, fmt.Sprintf("%d objects of %d exist", len(objects), expectedCount))
	}
	for _, id := range sortedKeys(objects) {
		o := objects[id]
		ready := findCondition(o.Status.Conditions, "Ready")
		if !o.upToDate() || o.Status.ObservedGeneration != o.Metadata.Generation {
			waiting = append(waiting, fmt.Sprintf("%s: Ready=%s (%s), observed generation %d of %d: %s",
				id, ready.Status, ready.Reason, o.Status.ObservedGeneration, o.Metadata.Generation, ready.Message))
		}
	}
	return waiting, nil
}

// NotSynced returns what the standby lacks to take over: the leader's status for every test
// object and, for a kind whose ID the service generates, the leader's pointer to the GCP
// resource. Without that pointer a new leader creates the resource a second time.
func (e *Env) NotSynced(ctx context.Context, leader *Cluster) ([]string, error) {
	onLeader, err := e.objects(ctx, leader)
	if err != nil {
		return nil, err
	}
	onStandby, err := e.objects(ctx, e.Other(leader))
	if err != nil {
		return nil, err
	}
	generated := map[string]bool{
		"MonitoringNotificationChannel": true,
		"MonitoringGroup":               true,
		"MonitoringDashboard":           true,
		"StorageNotification":           true,
		"BigQueryConnectionConnection":  true,
	}
	for _, r := range testResources {
		generated[r.kind] = r.generatedID
	}

	var waiting []string
	for _, id := range sortedKeys(onLeader) {
		l := onLeader[id]
		s, ok := onStandby[id]
		switch {
		case !ok:
			waiting = append(waiting, id+": not on the standby")
		case !s.upToDate():
			ready := findCondition(s.Status.Conditions, "Ready")
			waiting = append(waiting, fmt.Sprintf("%s: the standby's copy is Ready=%s (%s)", id, ready.Status, ready.Reason))
		case !generated[l.Kind]:
			// The name of the object is the ID of the resource. There is nothing to copy.
		case !l.hasIdentity():
			waiting = append(waiting, id+": the leader records no ID for the GCP resource")
		case s.identity() != l.identity():
			waiting = append(waiting, fmt.Sprintf("%s: the standby has %s, the leader has %s", id, s.identity(), l.identity()))
		}
	}
	return waiting, nil
}

// gcpCounts counts the GCP resources of the test objects, by kind. Each must be 1 while the
// objects exist: 0 means that a resource was deleted, 2 that a leader created it again.
//
// The lists are filtered here and not by gcloud, so that a filter that matches nothing by
// mistake cannot pass for "nothing is left".
func (e *Env) gcpCounts(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{}

	for _, proj := range e.Projects() {
		project := "--project=" + proj

		res, err := e.gcloud(ctx, "pubsub", "topics", "list", project, "--format=value(name)")
		if err != nil {
			return nil, err
		}
		for _, name := range nonEmptyLines(res.Stdout) {
			if strings.Contains(name, "/topics/"+e.topicName()) || strings.Contains(name, "/topics/"+e.marker()) {
				counts["PubSubTopic"]++
			}
		}

		res, err = e.gcloud(ctx, "storage", "buckets", "list", project, "--format=value(name)")
		if err != nil {
			return nil, err
		}
		for _, name := range nonEmptyLines(res.Stdout) {
			if name == e.LeaseBucket() || name == e.lockBucket() {
				continue
			}
			if name == e.dataBucket() || strings.HasPrefix(name, e.marker()) {
				counts["StorageBucket"]++
			}
		}

		for _, m := range monitoredKinds {
			listed, err := e.listMonitoringFor(ctx, proj, m.url, m.field)
			if err != nil {
				return nil, err
			}
			counts[m.kind] += len(e.ofRun(listed))
		}
	}
	return counts, nil
}

// ofRun returns the Monitoring objects that this run created.
func (e *Env) ofRun(listed []monitoringObject) []monitoringObject {
	var own []monitoringObject
	for _, o := range listed {
		if strings.Contains(o.DisplayName, e.marker()) || strings.Contains(o.Description, e.marker()) {
			own = append(own, o)
		}
	}
	return own
}

// GCPCounts returns the counts of GCP resources for the test objects across all participating projects.
func (e *Env) GCPCounts(ctx context.Context) (map[string]int, error) {
	return e.gcpCounts(ctx)
}

// WrongCounts returns the kinds that do not have exactly want GCP resources.
func (e *Env) WrongCounts(ctx context.Context, want int) ([]string, error) {
	counts, err := e.gcpCounts(ctx)
	if err != nil {
		return nil, err
	}
	var wrong []string
	for _, r := range testResources {
		if counts[r.kind] != want {
			wrong = append(wrong, fmt.Sprintf("%s: %d in GCP, want %d", r.kind, counts[r.kind], want))
		}
	}
	sort.Strings(wrong)
	return wrong, nil
}

// ChangeValue returns a value for the topic's change label that no earlier change had.
func ChangeValue(what string) string {
	return fmt.Sprintf("%s-%d", what, time.Now().Unix())
}

// ChangeTopicOn changes a label of the topic on the specified clusters and waits until GCP has it.
func (e *Env) ChangeTopicOn(ctx context.Context, t *testing.T, clusters []*Cluster, value string) (time.Time, error) {
	t.Helper()
	at := time.Now()
	patch := fmt.Sprintf(`{"metadata":{"labels":{%q:%q}}}`, changeLabel, value)

	if len(e.cfg.namespaces) == 0 {
		for _, c := range clusters {
			if _, err := e.kubectl(ctx, c, "-n", testNamespace, "patch", "pubsubtopic", e.topicName(), "--type=merge", "-p", patch); err != nil {
				return at, err
			}
		}
		err := Poll(ctx, t, "label "+changeLabel+"="+value+" on the topic in GCP", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.gcloud(ctx, "pubsub", "topics", "describe", e.topicName(), "--project="+e.cfg.project, "--format=value(labels."+changeLabel+")")
			if err != nil {
				return false, "", err
			}
			got := strings.TrimSpace(res.Stdout)
			return got == value, "GCP has " + got, nil
		})
		return at, err
	}

	for i, ns := range e.cfg.namespaces {
		topic := e.marker() + "-" + ns + "-topic"
		proj := e.Projects()[i%len(e.Projects())]
		for _, c := range clusters {
			if _, err := e.kubectl(ctx, c, "-n", ns, "patch", "pubsubtopic", topic, "--type=merge", "-p", patch); err != nil {
				return at, err
			}
		}
		err := Poll(ctx, t, "label "+changeLabel+"="+value+" on topic "+topic+" in GCP", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.gcloud(ctx, "pubsub", "topics", "describe", topic, "--project="+proj, "--format=value(labels."+changeLabel+")")
			if err != nil {
				return false, "", err
			}
			got := strings.TrimSpace(res.Stdout)
			return got == value, "GCP has " + got, nil
		})
		if err != nil {
			return at, err
		}
	}
	return at, nil
}

// ChangeTopic changes a label of the topic on both clusters and waits until GCP has it. It
// returns when it made the change.
func (e *Env) ChangeTopic(ctx context.Context, t *testing.T, value string) (time.Time, error) {
	return e.ChangeTopicOn(ctx, t, e.clusters[:], value)
}
