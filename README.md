### The direct Config Connector guide is ready

We launched a major improvement to develope the Config Connector resources. This approach significantly enhances the reliability of the Config Connector object reconciliation and provides a more Kubernetes-native developing experience. Learn more in [the Direct resource development guide](./docs/develop-resources/).

# GCP Config Connector

Config Connector is a Kubernetes add-on that allows customers to manage GCP
resources, such as Cloud Spanner or Cloud Storage, through your cluster's API.

With Config Connector, now you can describe GCP resources declaratively using
Kubernetes-style configuration. Config Connector will create any new GCP
resources and update any existing ones to the state specified by your
configuration, and continuously makes sure GCP is kept in sync. The same
resource model is the basis of Istio, Knative, Kubernetes, and the Google Cloud
Services Platform.

As a result, developers can manage their whole application, including both its
Kubernetes components as well as any GCP dependencies, using the same
configuration, and more importantly **tooling**. For example, the same
customization or templating tool can be used to manage test vs. production
versions of an application across both Kubernetes and GCP.

This repository contains full Config Connector source code. This includes
controllers, CRDs, install bundles, and sample resource configurations.

## Usage

See https://cloud.google.com/config-connector/docs/overview.

See [Config Connector CLI](./docs/cli/README.md) for documentation on the `config-connector` command-line tool.

See [Managing Config Connector with GitOps (ArgoCD)](./docs/guides/gitops-argocd.md) for instructions on deploying and upgrading via GitOps.

See [Managing IAM Policies with Config Connector](./docs/guides/iam-policies.md) for a guide on choosing between `IAMPolicy`, `IAMPartialPolicy`, `IAMPolicyMember`, and `IAMAuditConfig`.

See
[Choosing an installation type](https://cloud.google.com/config-connector/docs/concepts/installation-types)
to decide how you want to install Config Connector.

For simple starter examples, see the
[Resource reference](https://cloud.google.com/config-connector/docs/reference/overview).

## Community & Enterprise Prioritization

- **KCC Customer Forum:** For general questions about Config Connector, quarterly community sessions, and peer discussions with other operators and the KCC Product and Engineering teams, join the newly created [KCC Customer Forum](https://groups.google.com/g/kcc-customer-forum).
- **Enterprise & Partner Prioritization:** If you are a Google Cloud customer or partner and need a GitHub issue prioritized for your roadmap or production workloads, share the GitHub issue URL with your Google Cloud account team (TAM, Customer Engineer, PSO, or Field Sales) or Google Partner team so they can link it to your account and work with KCC Product Management to prioritize it. If you are not sure who your account team is, email [kcc-product-feedback@google.com](mailto:kcc-product-feedback@google.com) with the GitHub issue URL and your company name so the KCC Product and Engineering team can help connect you.

## Contributing to Config Connector

Please refer to our [contribution guide](CONTRIBUTING.md) for more details.

