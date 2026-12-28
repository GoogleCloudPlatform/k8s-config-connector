module github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp

go 1.26.0

toolchain go1.26.11

replace github.com/GoogleCloudPlatform/k8s-config-connector => ./..

replace github.com/hashicorp/terraform-provider-google-beta => ../third_party/github.com/hashicorp/terraform-provider-google-beta

replace github.com/gke-labs/multicluster-leader-election => ../third_party/github.com/gke-labs/multicluster-leader-election

replace github.com/gke-labs/kube-etl/syncer => ../third_party/github.com/gke-labs/kube-etl/syncer

require (
	cloud.google.com/go/accessapproval v1.13.0
	cloud.google.com/go/accesscontextmanager v1.15.0
	cloud.google.com/go/advisorynotifications v1.12.1
	cloud.google.com/go/agentidentity v0.1.0
	cloud.google.com/go/aiplatform v1.127.2-0.20261212024148-e9bcb06e31db
	cloud.google.com/go/alloydb v1.31.0
	cloud.google.com/go/analytics v0.35.0
	cloud.google.com/go/apigateway v1.13.0
	cloud.google.com/go/apihub v1.0.0
	cloud.google.com/go/apikeys v1.2.7
	cloud.google.com/go/appengine v1.17.1
	cloud.google.com/go/apphub v1.4.1
	cloud.google.com/go/artifactregistry v1.26.0
	cloud.google.com/go/asset v1.28.0
	cloud.google.com/go/assuredworkloads v1.19.0
	cloud.google.com/go/auditmanager v1.8.0
	cloud.google.com/go/backupdr v1.20.0
	cloud.google.com/go/batch v1.20.0
	cloud.google.com/go/beyondcorp v1.8.0
	cloud.google.com/go/biglake v1.6.1
	cloud.google.com/go/bigquery v1.86.3
	cloud.google.com/go/bigtable v1.58.0
	cloud.google.com/go/billing v1.26.0
	cloud.google.com/go/binaryauthorization v1.16.0
	cloud.google.com/go/certificatemanager v1.15.0
	cloud.google.com/go/ces v1.0.0
	cloud.google.com/go/cloudbuild v1.32.0
	cloud.google.com/go/clouddms v1.14.0
	cloud.google.com/go/cloudquotas v1.11.0
	cloud.google.com/go/cloudsecuritycompliance v1.0.0
	cloud.google.com/go/compute v1.76.0
	cloud.google.com/go/configdelivery v0.1.1
	cloud.google.com/go/contactcenterinsights v1.23.0
	cloud.google.com/go/datacatalog v1.35.1
	cloud.google.com/go/dataform v1.2.0
	cloud.google.com/go/dataplex v1.36.0
	cloud.google.com/go/dataproc/v2 v2.28.1
	cloud.google.com/go/datastream v1.21.0
	cloud.google.com/go/deploy v1.33.0
	cloud.google.com/go/designcenter v0.1.0
	cloud.google.com/go/developerconnect v1.1.0
	cloud.google.com/go/devicestreaming v1.0.0
	cloud.google.com/go/dialogflow v1.87.0
	cloud.google.com/go/discoveryengine v1.38.0
	cloud.google.com/go/dlp v1.38.0
	cloud.google.com/go/edgecontainer v1.10.0
	cloud.google.com/go/edgenetwork v1.8.0
	cloud.google.com/go/essentialcontacts v1.12.0
	cloud.google.com/go/eventarc v1.25.0
	cloud.google.com/go/financialservices v1.2.0
	cloud.google.com/go/firestore v1.24.0
	cloud.google.com/go/ftp v0.3.1
	cloud.google.com/go/geminidataanalytics v1.6.0
	cloud.google.com/go/gkemulticloud v1.12.0
	cloud.google.com/go/hypercomputecluster v1.1.0
	cloud.google.com/go/iam v1.15.1
	cloud.google.com/go/iap v1.17.0
	cloud.google.com/go/kms v1.32.0
	cloud.google.com/go/licensemanager v1.1.0
	cloud.google.com/go/logging v1.21.1
	cloud.google.com/go/longrunning v1.5.0
	cloud.google.com/go/lustre v1.3.1
	cloud.google.com/go/managedidentities v1.13.0
	cloud.google.com/go/managedkafka v0.8.1
	cloud.google.com/go/maps v1.43.0
	cloud.google.com/go/memcache v1.17.0
	cloud.google.com/go/memorystore v1.9.0
	cloud.google.com/go/modelarmor v1.0.0
	cloud.google.com/go/monitoring v1.30.0
	cloud.google.com/go/netapp v1.21.1
	cloud.google.com/go/networkconnectivity v1.27.0
	cloud.google.com/go/networkmanagement v1.30.0
	cloud.google.com/go/networksecurity v0.19.0
	cloud.google.com/go/networkservices v1.4.0
	cloud.google.com/go/notebooks v1.18.0
	cloud.google.com/go/observability v0.1.1
	cloud.google.com/go/oracledatabase v1.9.0
	cloud.google.com/go/orgpolicy v1.20.0
	cloud.google.com/go/osconfig v1.22.0
	cloud.google.com/go/oslogin v1.18.0
	cloud.google.com/go/parametermanager v1.1.0
	cloud.google.com/go/pubsub v1.51.0
	cloud.google.com/go/pubsublite v1.10.0
	cloud.google.com/go/recaptchaenterprise/v2 v2.29.1
	cloud.google.com/go/redis v1.29.0
	cloud.google.com/go/retail v1.32.0
	cloud.google.com/go/saasplatform v0.9.0
	cloud.google.com/go/secretmanager v1.25.0
	cloud.google.com/go/securesourcemanager v1.4.1
	cloud.google.com/go/securitycenter v1.49.1
	cloud.google.com/go/securitycentermanagement v1.6.0
	cloud.google.com/go/securityposture v1.2.0
	cloud.google.com/go/servicemanagement v1.8.0
	cloud.google.com/go/speech v1.36.0
	cloud.google.com/go/sql v0.7.0
	cloud.google.com/go/storage v1.70.0
	cloud.google.com/go/storageinsights v1.8.0
	cloud.google.com/go/support v1.14.0
	cloud.google.com/go/translate v1.18.0
	cloud.google.com/go/vectorsearch v1.3.0
	cloud.google.com/go/video v1.36.0
	cloud.google.com/go/visionai v1.3.0
	cloud.google.com/go/vmmigration v1.16.0
	cloud.google.com/go/vmwareengine v1.9.0
	cloud.google.com/go/vpcaccess v1.14.0
	cloud.google.com/go/websecurityscanner v1.12.0
	cloud.google.com/go/workflows v1.20.0
	cloud.google.com/go/workloadmanager v1.1.0
	cloud.google.com/go/workstations v1.1.6
	github.com/GoogleCloudPlatform/k8s-config-connector v1.129.2
	github.com/golang/protobuf v1.5.4
	github.com/google/uuid v1.6.0
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.29.0
	golang.org/x/crypto v0.59.0
	golang.org/x/oauth2 v0.38.0
	google.golang.org/api v0.317.0
	google.golang.org/genproto v0.0.0-20261123191846-1e707ab9fbc2
	google.golang.org/genproto/googleapis/api v0.0.0-20261208174415-ec42e8b014cb
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261208174415-ec42e8b014cb
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
	k8s.io/api v0.33.10
	k8s.io/apimachinery v0.33.10
	k8s.io/klog/v2 v2.130.1
	sigs.k8s.io/controller-runtime v0.20.4
	sigs.k8s.io/yaml v1.6.0
)

require (
	bitbucket.org/creachadair/stringset v0.0.8 // indirect
	cel.dev/expr v0.25.3 // indirect
	cloud.google.com/go v0.123.0 // indirect
	cloud.google.com/go/auth v0.24.1 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.3.1 // indirect
	cloud.google.com/go/compute/metadata v0.10.0 // indirect
	cloud.google.com/go/config v1.15.1 // indirect
	cloud.google.com/go/pubsub/v2 v2.6.0 // indirect
	cloud.google.com/go/resourcemanager v1.16.0 // indirect
	contrib.go.opencensus.io/exporter/prometheus v0.1.0 // indirect
	github.com/GoogleCloudPlatform/declarative-resource-client-library v1.62.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/detectors/gcp v1.35.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/exporter/metric v0.57.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/internal/resourcemapping v0.57.0 // indirect
	github.com/agext/levenshtein v1.2.3 // indirect
	github.com/apparentlymart/go-cidr v1.1.0 // indirect
	github.com/apparentlymart/go-textseg/v15 v15.0.0 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cenkalti/backoff v2.2.1+incompatible // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cncf/xds/go v0.0.0-20260202195803-dba9d589def2 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/emicklei/go-restful/v3 v3.12.2 // indirect
	github.com/envoyproxy/go-control-plane/envoy v1.39.1-0.20260819172001-e6e3fd93e4be // indirect
	github.com/envoyproxy/protoc-gen-validate v1.3.3 // indirect
	github.com/evanphx/json-patch/v5 v5.9.11 // indirect
	github.com/fatih/color v1.18.0 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/fsnotify/fsnotify v1.9.0 // indirect
	github.com/fxamacker/cbor/v2 v2.9.0 // indirect
	github.com/gammazero/deque v0.0.0-20190521012701-46e4ffb7a622 // indirect
	github.com/gammazero/workerpool v0.0.0-20190608213748-0ed5e40ec55e // indirect
	github.com/ghodss/yaml v1.0.0 // indirect
	github.com/gke-labs/kube-etl/syncer v0.0.0-20261119222216-f95b5633fae1 // indirect
	github.com/gke-labs/multicluster-leader-election v0.0.0-20260219060047-1ae5cb16f27e // indirect
	github.com/go-jose/go-jose/v4 v4.1.9 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-logr/zapr v1.3.0 // indirect
	github.com/go-openapi/jsonpointer v0.21.0 // indirect
	github.com/go-openapi/jsonreference v0.21.0 // indirect
	github.com/go-openapi/swag v0.23.0 // indirect
	github.com/go-test/deep v1.0.7 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang/glog v1.2.5 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/btree v1.1.3 // indirect
	github.com/google/gnostic-models v0.6.9 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/go-cpy v0.0.0-20211218193943-a9c933c06932 // indirect
	github.com/google/s2a-go v0.1.11 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.25 // indirect
	github.com/googleapis/gax-go/v2 v2.27.1 // indirect
	github.com/grpc-ecosystem/go-grpc-middleware v1.4.0 // indirect
	github.com/hashicorp/errwrap v1.0.0 // indirect
	github.com/hashicorp/go-checkpoint v0.5.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-cty v1.4.1-0.20200414143053-d3edf31b6320 // indirect
	github.com/hashicorp/go-hclog v1.2.1 // indirect
	github.com/hashicorp/go-multierror v1.1.1 // indirect
	github.com/hashicorp/go-plugin v1.4.8 // indirect
	github.com/hashicorp/go-uuid v1.0.3 // indirect
	github.com/hashicorp/go-version v1.6.0 // indirect
	github.com/hashicorp/hc-install v0.4.0 // indirect
	github.com/hashicorp/hcl v1.0.0 // indirect
	github.com/hashicorp/hcl/v2 v2.24.0 // indirect
	github.com/hashicorp/logutils v1.0.0 // indirect
	github.com/hashicorp/terraform-exec v0.17.3 // indirect
	github.com/hashicorp/terraform-json v0.14.0 // indirect
	github.com/hashicorp/terraform-plugin-framework v1.1.1 // indirect
	github.com/hashicorp/terraform-plugin-framework-validators v0.9.0 // indirect
	github.com/hashicorp/terraform-plugin-go v0.14.3 // indirect
	github.com/hashicorp/terraform-plugin-log v0.7.0 // indirect
	github.com/hashicorp/terraform-plugin-sdk/v2 v2.24.0 // indirect
	github.com/hashicorp/terraform-provider-google-beta v0.0.0-00010101000000-000000000000 // indirect
	github.com/hashicorp/terraform-registry-address v0.1.0 // indirect
	github.com/hashicorp/terraform-svchost v0.0.0-20200729002733-f050f53b9734 // indirect
	github.com/hashicorp/yamux v0.0.0-20181012175058-2f1d1f20f75d // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/josharian/intern v1.0.0 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/kylelemons/godebug v1.1.0 // indirect
	github.com/mailru/easyjson v0.7.7 // indirect
	github.com/mattn/go-colorable v0.1.13 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mitchellh/copystructure v1.2.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/go-testing-interface v1.14.1 // indirect
	github.com/mitchellh/go-wordwrap v1.0.1 // indirect
	github.com/mitchellh/hashstructure v1.1.0 // indirect
	github.com/mitchellh/mapstructure v1.5.0 // indirect
	github.com/mitchellh/reflectwalk v1.0.2 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.3-0.20250322232337-35a7c28c31ee // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/nasa9084/go-openapi v0.0.0-20200604141640-2875b7376353 // indirect
	github.com/oklog/run v1.0.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/planetscale/vtprotobuf v0.6.1-0.20240319094008-0393e58bdf10 // indirect
	github.com/prometheus/client_golang v1.22.0 // indirect
	github.com/prometheus/client_model v0.6.2 // indirect
	github.com/prometheus/common v0.63.0 // indirect
	github.com/prometheus/procfs v0.16.0 // indirect
	github.com/shurcooL/httpfs v0.0.0-20190707220628-8d4bc4ba7749 // indirect
	github.com/shurcooL/vfsgen v0.0.0-20181202132449-6a9ea43bcacd // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/spf13/cobra v1.10.2 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	github.com/spiffe/go-spiffe/v2 v2.8.1 // indirect
	github.com/stretchr/objx v0.5.3 // indirect
	github.com/vmihailenco/msgpack v4.0.4+incompatible // indirect
	github.com/vmihailenco/msgpack/v4 v4.3.12 // indirect
	github.com/vmihailenco/tagparser v0.1.2 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/zclconf/go-cty v1.16.4 // indirect
	go.opencensus.io v0.24.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/detectors/gcp v1.45.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.68.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.69.0 // indirect
	go.opentelemetry.io/otel v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.47.0 // indirect
	go.opentelemetry.io/otel/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/trace v1.47.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap v1.27.0 // indirect
	go.yaml.in/yaml/v2 v2.4.2 // indirect
	golang.org/x/crypto/openpgp v0.1.0-deprecated // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	gomodules.xyz/jsonpatch/v2 v2.4.0 // indirect
	google.golang.org/appengine v1.6.8 // indirect
	gopkg.in/dnaeon/go-vcr.v3 v3.2.0 // indirect
	gopkg.in/evanphx/json-patch.v4 v4.12.0 // indirect
	gopkg.in/inf.v0 v0.9.1 // indirect
	gopkg.in/yaml.v2 v2.4.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	k8s.io/apiextensions-apiserver v0.33.10 // indirect
	k8s.io/client-go v0.33.10 // indirect
	k8s.io/kube-openapi v0.0.0-20250318190949-c8a335a9a2ff // indirect
	k8s.io/utils v0.0.0-20250604170112-4c0f3b243397 // indirect
	sigs.k8s.io/json v0.0.0-20241014173422-cfa47c3a1cc8 // indirect
	sigs.k8s.io/kubebuilder-declarative-pattern v0.20.0-beta.1.0.20250514194322-871029137730 // indirect
	sigs.k8s.io/kubebuilder-declarative-pattern/mockkubeapiserver v0.0.0-20230303024857-d1f76c15e05b // indirect
	sigs.k8s.io/randfill v1.0.0 // indirect
	sigs.k8s.io/structured-merge-diff/v4 v4.6.0 // indirect
)
