# kor

![Version: 0.3.7](https://img.shields.io/badge/Version-0.3.7-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: 0.8.3](https://img.shields.io/badge/AppVersion-0.8.3-informational?style=flat-square)

A Kubernetes Helm Chart to discover orphaned resources using kor

## Maintainers

| Name | Email | URL |
| ---- | ------ | --- |
| yonahd |  | <https://github.com/yonahd/kor> |

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalLabels | object | `{}` | Custom labels to add into metadata |
| cronJob.args[0] | string | `"all"` |  |
| cronJob.command[0] | string | `"kor"` |  |
| cronJob.enabled | bool | `false` |  |
| cronJob.failedJobsHistoryLimit | int | `2` |  |
| cronJob.flags | object | `{}` | kor flags by name, without the leading `--`, e.g. `include-namespaces: [ns1, ns2]` |
| cronJob.image.repository | string | `"yonahdissen/kor"` |  |
| cronJob.image.tag | string | `"latest"` |  |
| cronJob.imagePullPolicy | string | `"Always"` |  |
| cronJob.imagePullSecrets | list | `[]` |  |
| cronJob.name | string | `"kor"` |  |
| cronJob.namespaced | string | `nil` | Set true/false to explicitly return namespaced/non-namespaced resources |
| cronJob.podAnnotations | object | `{}` |  |
| cronJob.podSecurityContext | object | `{}` |  |
| cronJob.priorityClassName | string | `""` |  |
| cronJob.restartPolicy | string | `"OnFailure"` |  |
| cronJob.schedule | string | `"0 1 * * 1"` |  |
| cronJob.securityContext | object | `{}` |  |
| cronJob.slackAuthToken | string | `""` |  |
| cronJob.slackChannel | string | `""` |  |
| cronJob.slackWebhookUrl | string | `""` |  |
| cronJob.successfulJobsHistoryLimit | int | `3` |  |
| prometheusExporter.args[0] | string | `"exporter"` |  |
| prometheusExporter.command[0] | string | `"kor"` |  |
| prometheusExporter.deployment.affinity | object | `{}` |  |
| prometheusExporter.deployment.extraEnv | list | `[]` |  |
| prometheusExporter.deployment.image.repository | string | `"yonahdissen/kor"` |  |
| prometheusExporter.deployment.image.tag | string | `"latest"` |  |
| prometheusExporter.deployment.imagePullPolicy | string | `"Always"` |  |
| prometheusExporter.deployment.imagePullSecrets | list | `[]` |  |
| prometheusExporter.deployment.nodeSelector | object | `{}` |  |
| prometheusExporter.deployment.podAnnotations | object | `{}` |  |
| prometheusExporter.deployment.podSecurityContext | object | `{}` |  |
| prometheusExporter.deployment.priorityClassName | string | `""` |  |
| prometheusExporter.deployment.replicaCount | int | `1` |  |
| prometheusExporter.deployment.resources | object | `{}` |  |
| prometheusExporter.deployment.restartPolicy | string | `"Always"` |  |
| prometheusExporter.deployment.securityContext | object | `{}` |  |
| prometheusExporter.deployment.tolerations | list | `[]` |  |
| prometheusExporter.enabled | bool | `true` |  |
| prometheusExporter.exporterInterval | string | `""` |  |
| prometheusExporter.flags | object | `{}` | kor flags by name, without the leading `--`, e.g. `include-namespaces: [ns1, ns2]` |
| prometheusExporter.name | string | `"kor-exporter"` |  |
| prometheusExporter.namespaced | string | `nil` | Set true/false to explicitly return namespaced/non-namespaced resources |
| prometheusExporter.service.annotations | object | `{}` |  |
| prometheusExporter.service.port | int | `8080` | Port of the Service |
| prometheusExporter.service.targetPort | int | `8080` | Port the exporter listens on in the Pod. Changing it requires an image whose exporter has the `--port` flag |
| prometheusExporter.service.type | string | `"ClusterIP"` |  |
| prometheusExporter.serviceMonitor.enabled | bool | `true` |  |
| prometheusExporter.serviceMonitor.interval | string | `"30s"` | Set how frequently Prometheus should scrape |
| prometheusExporter.serviceMonitor.labels | object | `{}` | ServiceMonitor labels |
| prometheusExporter.serviceMonitor.metricRelabelings | list | `[]` |  |
| prometheusExporter.serviceMonitor.namespace | string | `""` | Set the namespace the ServiceMonitor should be deployed, if empty namespace will be `.Release.Namespace` |
| prometheusExporter.serviceMonitor.relabelings | list | `[]` |  |
| prometheusExporter.serviceMonitor.targetLabels | list | `[]` | Set of labels to transfer on the Kubernetes Service onto the target. |
| prometheusExporter.serviceMonitor.telemetryPath | string | `"/metrics"` | Path the exporter serves the metrics on, also used when the ServiceMonitor is disabled. Changing it requires an image whose exporter has the `--metrics-path` flag |
| prometheusExporter.serviceMonitor.timeout | string | `"10s"` | Set timeout for scrape |
| rbac.create | bool | `true` | Create Role and/or ClusterRole (true, false, "clusterrole" or "role") |
| rbac.rules | list | `[{"apiGroups":[""],"resources":["pods","configmaps","secrets","services","serviceaccounts","persistentvolumeclaims","endpoints","namespaces","persistentvolumes","nodes"]},{"apiGroups":["apps"],"resources":["deployments","statefulsets","replicasets","daemonsets"]},{"apiGroups":["networking.k8s.io"],"resources":["ingresses","networkpolicies"]},{"apiGroups":["rbac.authorization.k8s.io"],"resources":["roles","rolebindings","clusterroles","clusterrolebindings"]},{"apiGroups":["autoscaling"],"resources":["horizontalpodautoscalers"]},{"apiGroups":["policy"],"resources":["poddisruptionbudgets"]},{"apiGroups":["batch"],"resources":["cronjobs","jobs"]},{"apiGroups":["discovery.k8s.io"],"resources":["endpointslices"]},{"apiGroups":["storage.k8s.io"],"resources":["storageclasses","volumeattachments","csidrivers","csinodes"]},{"apiGroups":["scheduling.k8s.io"],"resources":["priorityclasses"]},{"apiGroups":["apiextensions.k8s.io"],"resources":["customresourcedefinitions"]}]` | Verbs default to [get, list, watch] if not specified |
| serviceAccount.annotations | object | `{}` | Annotations to add to the ServiceAccount |
| serviceAccount.create | bool | `true` | Specifies whether a ServiceAccount should be created |
| serviceAccount.name | string | `""` | If not set and create is true, a name is generated using the fullname template |

----------------------------------------------
Autogenerated from chart metadata using [helm-docs v1.16.1](https://github.com/norwoodj/helm-docs/releases/v1.16.1)
