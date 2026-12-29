![GitHub go.mod Go version (subdirectory of monorepo)](https://img.shields.io/github/go-mod/go-version/yonahd/kor)
![GitHub Release](https://img.shields.io/github/v/release/yonahd/kor?filter=v*&color=green&link=https://github.com/yonahd/kor/releases)
![GitHub Release](https://img.shields.io/github/v/release/yonahd/kor?filter=kor-*&logo=Helm&color=green&link=https://github.com/yonahd/kor/releases)
![Docker Pulls](https://shields.io/docker/pulls/yonahdissen/kor)
[![codecov](https://codecov.io/gh/yonahd/kor/branch/main/graph/badge.svg?token=tNKcOjlxLo)](https://codecov.io/gh/yonahd/kor)
[![Discord](https://discord.com/api/guilds/1159544275722321990/embed.png)](https://discord.gg/ajptYPwcJY)
[![KorPro Available](https://img.shields.io/badge/KorPro-Available-blue)](https://korpro.io)

<a href="https://trendshift.io/repositories/3513" target="_blank"><img src="https://trendshift.io/api/badge/repositories/3513" alt="yonahd%2Fkor | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/></a>

# Kor - Kubernetes Orphaned Resources Finder

![Kor Logo](/images/kor_logo.png)

Kor is a tool to discover unused Kubernetes resources. Currently, Kor can identify and list unused:

- ConfigMaps
- Secrets
- Services
- ServiceAccounts
- Deployments
- StatefulSets
- Roles
- ClusterRoles
- ClusterRoleBindings
- HPAs
- PVCs
- Ingresses
- PDBs
- CRDs
- PVs
- Pods
- Jobs
- ReplicaSets
- DaemonSets
- StorageClasses
- NetworkPolicies
- RoleBindings
- VolumeAttachments
- PriorityClasses
- Nodes

It can also find unused resources of these CRDs (opt-in, see [Supported CRDs](#supported-crds)):

- ServiceMonitors (Prometheus Operator)

> **Looking for cost analysis and multi-cluster management?** Check out [KorPro](#korpro), our cloud-based platform built on top of Kor.

![Kor Screenshot](/images/show_reason_screenshot.png)

## Installation

Download the binary for your operating system from the [releases page](https://github.com/yonahd/kor/releases) and add it to your system's PATH.

### Homebrew

For macOS users, you can install Kor using Homebrew:

```sh
brew install kor
```

### Build from development branch

Install the binary to your `$GOBIN` or `$GOPATH/bin`:

```sh
go install github.com/yonahd/kor@latest
```

### Build from source

Build the locally cloned source code:

```sh
go build main.go
```

### Docker

Run a container with your kubeconfig mounted:

```sh
docker run --rm -i yonahdissen/kor

docker run --rm -i -v "/path/to/.kube/config:/root/.kube/config" yonahdissen/kor all
```

### Kubectl plugin (<img src="https://raw.githubusercontent.com/kubernetes-sigs/krew/master/assets/logo/horizontal/color/krew-horizontal-color.png" alt="krew" width="48"/>)

```sh
kubectl krew install kor
```

### Helm

```sh
helm repo add kor https://yonahd.github.io/kor
```

Run as a cronjob in your Cluster (with an option for sending slack updates)

```sh
helm upgrade -i kor \
    --namespace kor \
    --create-namespace \
    --set cronJob.enabled=true
    ./charts/kor
```

Run as a deployment in your Cluster exposing prometheus metrics

```sh
helm upgrade -i kor \
    --namespace kor \
    --create-namespace \
    ./charts/kor
```

For more information see [in cluster usage](#in-cluster-usage)

## Usage

Kor provides various subcommands to identify and list unused resources. The available commands are:

- `all` - Gets all unused resources for the specified namespace or all namespaces.
- `configmap` - Gets unused ConfigMaps for the specified namespace or all namespaces.
- `secret` - Gets unused Secrets for the specified namespace or all namespaces.
- `service` - Gets unused Services for the specified namespace or all namespaces.
- `serviceaccount` - Gets unused ServiceAccounts for the specified namespace or all namespaces.
- `deployment` - Gets unused Deployments for the specified namespace or all namespaces.
- `statefulset` - Gets unused StatefulSets for the specified namespace or all namespaces.
- `role` - Gets unused Roles for the specified namespace or all namespaces.
- `clusterrole` - Gets unused ClusterRoles for the specified namespace or all namespaces (namespace refers to RoleBinding).
- `clusterrolebinding` - Gets unused ClusterRoleBindings in the cluster (non namespaced resource).
- `rolebinding` - Gets unused RoleBindings for the specified namespace or all namespaces.
- `hpa` - Gets unused HPAs for the specified namespace or all namespaces.
- `pod` - Gets unused Pods for the specified namespace or all namespaces.
- `pvc` - Gets unused PVCs for the specified namespace or all namespaces.
- `pv` - Gets unused PVs in the cluster (non namespaced resource).
- `storageclass` - Gets unused StorageClasses in the cluster (non namespaced resource).
- `ingress` - Gets unused Ingresses for the specified namespace or all namespaces.
- `pdb` - Gets unused PDBs for the specified namespace or all namespaces.
- `crd` - Gets unused CRDs in the cluster (non namespaced resource).
- `job` - Gets unused jobs for the specified namespace or all namespaces.
- `replicaset` - Gets unused replicaSets for the specified namespace or all namespaces.
- `daemonset`- Gets unused DaemonSets for the specified namespace or all namespaces.
- `volumeattachment` - Gets unused VolumeAttachments in the cluster (non-namespaced resource).
- `priorityclass` - Gets unused PriorityClasses in the cluster (non-namespaced resource).
- `node` (alias `nodes`) - Gets unused Nodes in the cluster (non-namespaced resource).
- `networkpolicy` - Gets unused NetworkPolicies for the specified namespace or all namespaces.
- `servicemonitor` - Gets unused Prometheus Operator ServiceMonitors for the specified namespace or all namespaces.
- `exporter` - Export Prometheus metrics.
- `version` - Print kor version information.

### Supported Flags

```
      --as string                    Username to impersonate for this run only, kubeconfig is not modified. Set to empty to ignore impersonation configured in kubeconfig
      --delete                       Delete unused resources
  -l, --exclude-labels strings       Selector to filter out, Example: --exclude-labels key1=value1,key2=value2. If --include-labels is set, --exclude-labels will be ignored
  -e, --exclude-namespaces strings   Namespaces to be excluded, split by commas. Example: --exclude-namespaces ns1,ns2,ns3. If --include-namespaces is set, --exclude-namespaces will be ignored
      --group-by string              Group output by (namespace, resource) (default "namespace")
  -h, --help                         help for kor
      --include-labels string        Selector to filter in, Example: --include-labels key1=value1 (currently supports one label)
  -n, --include-namespaces strings   Namespaces to run on, split by commas. Example: --include-namespaces ns1,ns2,ns3. If set, non-namespaced resources will be ignored
  -k, --kubeconfig string            Path to kubeconfig file (optional)
      --newer-than string            The maximum age of the resources to be considered unused. This flag cannot be used together with older-than flag. Example: --newer-than=1h2m
      --no-interactive               Do not prompt for confirmation when deleting resources. Be careful when using this flag!
      --not-ready-threshold duration How long a node must be NotReady before it can be reported as unused (default 15m0s)
      --older-than string            The minimum age of the resources to be considered unused. This flag cannot be used together with newer-than flag. Example: --older-than=1h2m
  -o, --output string                Output format (table, json or yaml) (default "table")
      --show-reason                  Print reason resource is considered unused
      --ignore-owner-references      Skip resources that have ownerReferences set (for all resource types)
      --slack-auth-token string      Slack auth token to send notifications to, requires --slack-channel to be set
      --slack-channel string         Slack channel to send notifications to, requires --slack-auth-token to be set
      --slack-webhook-url string     Slack webhook URL to send notifications to
      --timeout duration             Maximum time for Kubernetes API calls, e.g. 30s or 5m (0 means no limit). Applies to the whole run, including waiting for --delete confirmation; for the exporter, to each collection cycle
  -v, --verbose                      Verbose output (print empty namespaces)
```

To use a specific subcommand, run `kor [subcommand] [flags]`.

```sh
kor all --include-namespaces my-namespace
```

For more information about each subcommand and its available flags, you can use the `--help` flag.

```sh
kor [subcommand] --help
```

### Supported resources and limitations

| Resource        | What it looks for                                                                                                                                                                                                                 | Known False Positives ⚠️                                                                                                                                              |
| --------------- |-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------| --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ConfigMaps      | ConfigMaps not used in the following places:<br/>- Pods<br/>- Containers<br/>- ConfigMaps used through Volumes<br/>- ConfigMaps used through environment variables<br/>- ServiceMonitor endpoints                                                            | ConfigMaps used by resources which don't explicitly state them in the config.<br/> e.g Grafana dashboards loaded dynamically OPA policies fluentd configs CRD configs |
| CRDs            | CRDs not used the cluster                                                                                                                                                                                                         |                                                                                                                                                                       |
| ClusterRoleBindings | ClusterRoleBindings referencing invalid ClusterRole or ServiceAccounts                                                                                                                                                            |                                                                                                                                                                       |
| ClusterRoles    | ClusterRoles not used in RoleBinding or ClusterRoleBinding<br/>ClusterRoles not used in ClusterRole aggregation                                                                                                                   |                                                                                                                                                                       |
| DaemonSets      | DaemonSets not scheduled on any nodes                                                                                                                                                                                             |                                                                                                                                                                       |
| Deployments     | Deployments with no replicas                                                                                                                                                                                                      |                                                                                                                                                                       |
| HPAs            | HPAs not used in Deployments<br/> HPAs not used in StatefulSets                                                                                                                                                                   |                                                                                                                                                                       |
| Ingresses       | Ingresses not pointing at any Service                                                                                                                                                                                             |                                                                                                                                                                       |
| Jobs            | Jobs status is completed<br/> Jobs status is suspended<br/> Jobs failed with backoff limit exceeded (including indexed jobs) <br/> Jobs failed with dedaline exceeded                                                             |                                                                                                                                                                       |
| NetworkPolicies | NetworkPolicies with no Pods selected by podSelector or Ingress / Egress rules                                                                                                                                                    |
| Nodes           | Nodes with no workload Pods in any namespace and none of the `node-role.kubernetes.io/` labels for `control-plane`, `master`, `etcd`, or `controlplane`. The Node must be Ready or have been NotReady longer than `--not-ready-threshold` (since creation if Ready is missing). DaemonSet, mirror, Succeeded, and Failed Pods are excluded. |
| PDBs            | PDBs not used in Deployments / StatefulSets (templates) or in arbitrary Pods<br/>PDBs with empty selectors (match every pod) but no running pods in namespace<br/>PDBs with no selector (match no pods)                           |                                                                                                                                                                       |
| Pods            | Pods in `Failed` phase with reason `Evicted` (i.e., evicted pods)<br/> Pods in Crashloopbackoff                                                                                                                                   |                                                                                                   |
| PVs             | PVs not bound to a PVC                                                                                                                                                                                                            |                                                                                                                                                                       |
| PVCs            | PVCs not used in Pods                                                                                                                                                                                                             |                                                                                                                                                                       |
| PriorityClasses | PriorityClasses not used by any Pods                                                                                                                                                                                              |                                                                                                                                                                       |
| ReplicaSets     | ReplicaSets that specify replicas to 0 and has already completed it's work                                                                                                                                                        |                                                                                                                                                                       |
| RoleBindings    | RoleBindings referencing invalid Role, ClusterRole, or ServiceAccounts                                                                                                                                                            |                                                                                                                                                                       |
| Roles           | Roles not used in RoleBinding                                                                                                                                                                                                     |                                                                                                                                                                       |
| Secrets         | Secrets not used in the following places:<br/>- Pods<br/>- Containers<br/>- Secrets used through volumes<br/>- Secrets used through environment variables<br/>- Secrets used by Ingress TLS<br/>- Secrets used by ServiceAccounts<br/>- Secrets referenced by CSI PersistentVolumes<br/>- ServiceMonitor endpoints | Secrets referenced by custom resources other than ServiceMonitors, or by controller-specific Ingress annotations such as `nginx.ingress.kubernetes.io/auth-secret`. |
| ServiceAccounts | ServiceAccounts unused by Pods<br/>ServiceAccounts unused by RoleBinding or ClusterRoleBinding                                                                                                                                    |                                                                                                                                                                       |
| Services        | Services with no endpoints                                                                                                                                                                                                        |                                                                                                                                                                       |
| StatefulSets    | StatefulSets with no replicas                                                                                                                                                                                                     |                                                                                                                                                                       |
| StorageClasses  | StorageClasses not used by any PVs / PVCs                                                                                                                                                                                         |                                                                                                                                                                       |
| VolumeAttachments | VolumeAttachments referencing a non-existent Node, PV, or CSIDriver                                                                                                                                                               |

Resources of these types other than Nodes that are stuck in deletion on finalizers are also reported, with the reason `Pending deletion waiting for finalizers`.

Node detection is a point-in-time check. `--older-than` filters by Node age instead of idle time. A dead Node with workload Pods stuck Terminating is not detected as unused. Readiness transitions reset the NotReady timer.

Nodes are only reported, never deleted. This also applies to Nodes labeled `kor/used=false`, which are reported even if they are in use.

### Supported CRDs

Kor also finds unused resources that are defined by CRDs:

| Resource        | CRD                                   | What it looks for | Known False Positives ⚠️ |
| --------------- | ------------------------------------- | ----------------- | ------------------------ |
| ServiceMonitors | `servicemonitors.monitoring.coreos.com` (Prometheus Operator) | ServiceMonitors that do not select any Service<br/>ServiceMonitors whose endpoint ports do not exist on any selected Service | |

As with built-in resources, those stuck in deletion on finalizers are also reported.

These resources are not part of `kor all` and `kor exporter` by default. Use `--include-crds` to add them:

```sh
kor all --include-crds
```

The flag only decides what is reported. Secrets and ConfigMaps that a ServiceMonitor uses always count as used. Nothing changes if the CRD is not installed.

The flag is not needed when you name the resource, for example `kor servicemonitor` or `kor configmap,servicemonitor`. CRDs themselves (`kor crd`) are always part of `kor all`.

### Deleting Unused resources

If you want to delete resources in an interactive way using Kor you can run:

```sh
kor configmap --include-namespaces my-namespace --delete
```

You will be prompted with:

```sh
Do you want to delete ConfigMap test-configmap in namespace my-namespace? (Y/N):
```

To delete with no prompt (⚠️ use with caution):

```sh
kor configmap --include-namespaces my-namespace --delete --no-interactive
```

Resources that are stuck in deletion on finalizers (reported with the reason `Pending deletion waiting for finalizers`) are already being deleted, so deleting them again does nothing. For these, `--delete` removes their finalizers instead, so the deletion can complete. This applies wherever `--delete` deletes resources: the per-resource commands, multi-resource queries (`kor <resource>,<resource> --delete`) and `kor all`. You are prompted with:

```sh
Do you want to remove the finalizers of ConfigMap test-configmap in namespace my-namespace so its pending deletion can complete? (Y/N):
```

### User impersonation

Use `--as` to run Kubernetes operations as another user, including discovery, resource scans, and deletions:

```sh
kor pvc --include-namespaces my-namespace --delete --as admin
```

The authenticated user must have permission to impersonate the requested user, and the impersonated user must have permission to discover, list, and delete the relevant resources. See [Kubernetes user impersonation](https://kubernetes.io/docs/reference/access-authn-authz/authentication/#user-impersonation) for the required permissions.

As with `kubectl`, `--as` is not persistent: it applies only to the command it is passed to and is never saved, so the next command without it goes back to the identity in your kubeconfig. When omitted, existing kubeconfig impersonation settings are preserved. A non-empty `--as` value overrides the impersonated username; other kubeconfig settings, including impersonation groups, remain in effect.

To disable impersonation configured in kubeconfig and use the authenticated identity, explicitly pass an empty value:

```sh
kor pvc --include-namespaces my-namespace --as=""
```

This clears all impersonation fields (username, UID, groups, and extra attributes) for the invocation without modifying the kubeconfig file or the underlying credentials. Note that this differs from `kubectl`, which ignores an empty `--as` and keeps the kubeconfig impersonation.

When kor runs in a container, set `--as` in the container args to make it persistent: the exporter uses that identity for every collection cycle, and it is applied again whenever the container restarts or the CronJob runs. See [Impersonation in the cluster](#impersonation-in-the-cluster).

### Ignore Resources

The resources labeled with:

```sh
kor/used=true
```

Will be ignored by kor even if they are unused. You can add this label to resources you want to ignore.

### Force clean Resources

The resources labeled with:

```sh
kor/used=false
```

Will be cleaned always, except for Nodes, which are only reported. This is a good way to mark resources for later cleanup.

### Output Formats

Kor supports three output formats: `table`, `json`, and `yaml`. The default output format is `table`.
Additionally, you can use the `--group-by` flag to group the output by `namespace` or `resource`.

#### Show reason

```sh
kor all -n test --show-reason
```

```
Unused resources in namespace: "test"
+---+----------------+----------------------------------------------+--------------------------------------------------------+
| # | RESOURCE TYPE  |                RESOURCE NAME                 |                         REASON                         |
+---+----------------+----------------------------------------------+--------------------------------------------------------+
| 1 | Service        | do-not-delete                                | Marked with unused label                               |
| 2 | Ingress        | example-ingress                              | Ingress does not have a valid backend service          |
| 3 | Ingress        | example-ingress2                             | Ingress does not have a valid backend service          |
| 4 | ConfigMap      | prober-blackbox-config                       | ConfigMap is not used in any pod or container          |
| 5 | ConfigMap      | release-name-prober-operator-blackbox-config | ConfigMap is not used in any pod or container          |
| 6 | ConfigMap      | unused-cm                                    | ConfigMap is not used in any pod or container          |
| 7 | ServiceAccount | my-service-account2                          | ServiceAccount is not in use                           |
| 8 | Pdb            | my-pdb                                       | Pdb is not referencing any deployments or statefulsets |
+---+----------------+----------------------------------------------+--------------------------------------------------------+
```

#### Group by resource

```sh
kor all --group-by=resource --output=table
```

```
Unused ConfigMaps:
+---+-----------+---------------+
| # | NAMESPACE | RESOURCE NAME |
+---+-----------+---------------+
| 1 | ns1       | cm1           |
| 2 | ns1       | cm2           |
| 3 | ns2       | cm3           |
+---+-----------+---------------+
Unused Deployments:
+---+-----------+---------------+
| # | NAMESPACE | RESOURCE NAME |
+---+-----------+---------------+
| 1 | ns1       | deploy1       |
| 2 | ns2       | deploy2       |
+---+-----------+---------------+
Unused ReplicaSets:
+---+-----------+--------------------+
| # | NAMESPACE |   RESOURCE NAME    |
+---+-----------+--------------------+
| 1 | ns1       | deploy1-654d48b75f |
| 2 | ns2       | deploy2-79f48888c6 |
+---+-----------+--------------------+
```

#### Group by namespace

```sh
kor all --group-by=namespace --output=table
```

```
Unused resources in namespace: "ns1"
+---+---------------+--------------------+
| # | RESOURCE TYPE |   RESOURCE NAME    |
+---+---------------+--------------------+
| 1 | ConfigMap     | cm1                |
| 2 | ConfigMap     | cm2                |
| 3 | ReplicaSet    | deploy1-654d48b75f |
| 4 | Deployment    | deploy1            |
+---+---------------+--------------------+
Unused resources in namespace: "ns2"
+---+---------------+--------------------+
| # | RESOURCE TYPE |   RESOURCE NAME    |
+---+---------------+--------------------+
| 1 | ReplicaSet    | deploy2-79f48888c6 |
| 2 | ConfigMap     | cm3                |
| 3 | Deployment    | deploy2            |
+---+---------------+--------------------+
```

## In Cluster Usage

To use this tool inside the cluster running as a CronJob and sending the results to a Slack Webhook as raw text (has characters limits of 4000) or to a Slack channel by uploading a file (recommended), you can use the following commands:

```sh
# Send to a Slack webhook as raw text
helm upgrade -i kor \
    --namespace kor \
    --create-namespace \
    --set cronJob.slackWebhookUrl=<slack-webhook-url> \
    ./charts/kor
```

```sh
# Send to a Slack channel by uploading a file
helm upgrade -i kor \
    --namespace kor \
    --create-namespace \
    --set cronJob.slackChannel=<slack-channel> \
    --set cronJob.slackToken=<slack-token> \
    ./charts/kor
```

> Note: To send it to Slack as a file it's required to set the `slackToken` and `slackChannel` values.

It's set to run every Monday at 1 a.m. by default. You can change the schedule by setting the `cronJob.schedule` value.

```sh
helm upgrade -i kor \
    --namespace kor \
    --create-namespace \
    --set cronJob.slackChannel=<slack-channel> \
    --set cronJob.slackToken=<slack-token> \
    --set cronJob.schedule="0 1 * * 1" \
    ./charts/kor
```

### Impersonation in the cluster

To run the exporter or the CronJob as another user, add `--as` to its args:

```sh
helm upgrade -i kor \
    --namespace kor \
    --create-namespace \
    --set "prometheusExporter.args={exporter,--as,<user>}" \
    ./charts/kor
```

For the CronJob, use `--set "cronJob.args={all,--as,<user>}"`.

The kor service account must be allowed to impersonate that user, and the user needs read access to the scanned resources. Limit the permission to that single user with `resourceNames`, since without it the service account can impersonate anyone:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: kor-impersonate
rules:
  - apiGroups: [""]
    resources: ["users"]
    resourceNames: ["<user>"]
    verbs: ["impersonate"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: kor-impersonate
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: kor-impersonate
subjects:
  - kind: ServiceAccount
    name: kor
    namespace: kor
```

## Grafana Dashboard

Dashboard can be found [here](https://grafana.com/grafana/dashboards/19863-kor-dashboard/).
![Grafana Dashboard](/grafana/dashboard-screenshot-1.png)

## KorPro

![KorPro Logo](/images/korpro-logo-transparent.png)

Kor is available as an open-source CLI tool. For organizations requiring multi-cloud management, cost analysis, and advanced analytics, [KorPro](https://korpro.io) offers a cloud-based platform built on top of Kor.

## Contributing

Contributions are welcome! If you encounter any bugs or have suggestions for improvements, please open an issue in the [issue tracker](https://github.com/yonahd/kor/issues).

Follow [CONTRIBUTING.md](./CONTRIBUTING.md) for more.

## License

This open-source project is available under the [MIT License](LICENSE). Feel free to use, modify, and distribute it as per the terms of the license.
