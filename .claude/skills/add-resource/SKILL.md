---
name: add-resource
description: Add a new Kubernetes resource type to kor, either built-in (e.g. CronJob, Lease) or CRD-backed (e.g. PodMonitor, Certificate), including the existing detectors that must now count it as a user. Use this whenever someone asks kor to support, detect, find or report another kind of unused or orphaned resource, adds a file under pkg/kor/resources or pkg/kor/crds, or reports a false positive because kor ignores that some other resource references a Secret, ConfigMap, ServiceAccount, Service, PVC or similar.
---

# Add a resource type to kor

A new type changes kor in two ways:

1. kor reports unused objects **of the new type**.
2. Objects of **existing types** may only be in use *because of* the new type. If their detectors don't know that, kor reports them as unused, and `--delete` deletes something in use.

The second is easy to miss because nothing fails: the code compiles and the tests pass. Settle it before writing code.

## 1. Map the relationships

Read the type's API spec and answer these in writing. Include the answers in your plan and in the PR description, also when the answer is "none".

| Question | What it changes |
| --- | --- |
| **What makes it unused?** | The new detector |
| **What does it reference?** Every field that names or selects another object. | Each referenced type kor supports: its detector must count the new type as a user (step 4) |
| **What references it?** | The new detector must read those types |
| **Does it create pods?** | See "Pod templates" in step 4 |
| **Does something check only a fixed list of kinds that it now belongs to?** For example, `hpas.go` only knows Deployments and StatefulSets as scale targets. | That detector |

For fields, use `kubectl explain <type> --recursive`, the Go type, or the CRD's OpenAPI schema. Search for names such as `*Ref`, `*Name`, `*Selector`, `secret`, `configMap`, `serviceAccount`, `volumes` and `template`. References are often nested (`endpoints[].tlsConfig.ca.secret`) and may point to another namespace.

See which types each detector reads now, and who reads a given type:

```sh
.claude/skills/add-resource/scripts/usage-map.sh            # everything
.claude/skills/add-resource/scripts/usage-map.sh Secrets    # detectors that read Secrets
```

If it is not clear what should count as unused, ask. A missed orphan is a smaller problem than a false positive, so when an object's state is unclear, treat it as used.

## 2. Choose built-in or CRD-backed

- **Built-in**: part of Kubernetes itself, with a typed client in `kubernetes.Interface`. Goes in `resources`, and is always part of `kor all`.
- **CRD-backed**: instances of a custom resource, read with the dynamic client. Goes in `crds`, and is only reported by `kor all` and `kor exporter` with `--include-crds`.

`kor crd` is something else: it reports CRD *definitions* without instances, and is built-in.

`pkg/kor/resources` and `pkg/kor/crds` must not import each other. Code both need goes in `pkg/core`.

## 3. Add the detector

`CONTRIBUTING.md` "Repository Structure" lists the files for each kind. Copy the closest existing type and check your work against every place that type appears:

```sh
git grep -il priorityclass    # built-in, cluster-scoped
git grep -il networkpolic     # built-in, namespaced
git grep -il servicemonitor   # CRD-backed
```

Only write what is specific to the type: list the objects (pass `filterOpts.IncludeLabels` to the list call) and decide whether each is used. `pkg/core/scan.go` does the rest:

- `FindUnused` runs the `CommonChecks` (filters, owner references, exceptions, pending deletion, `kor/used` labels) and asks your function about what is left. If usage is found by references to a name, use `SplitCandidates` and `Unreferenced` instead.
- `DeleteUnused` handles `--delete` for built-in types. Custom resources use `DeleteResource` in `pkg/kor/crds/delete.go`.
- `GetUnusedNamespaced` and `GetUnusedClusterScoped` iterate, group and format.

Exceptions need a field in `Config` in `pkg/core/kor.go` and a JSON file, which may be an empty list. The command is a `New<Resource>Cmd(cfg)` function in the list in `commands.go`. It reads `cfg` only inside `Run`.

What the file list does not tell you:

- **Names must match.** A collector's `Kind` is the lowercase singular name from API discovery (`horizontalpodautoscaler`, not `hpa`), otherwise `kor <a>,<b>` doesn't find it. Its `ResourceType` must equal the key in `DeleteResourceCmd` (ignoring case) or `customResources`, otherwise it can't be deleted.
- **Deleting differs by scope.** A namespaced `process...` function deletes when `opts.DeleteFlag` is set. A cluster-scoped one only reports; `GetUnusedClusterScoped` and `GetUnusedAllNonNamespaced` delete.
- **Built-in deletion takes three edits** in `pkg/core/delete.go`: `DeleteResourceCmd`, `getResource` and `updateResource`.
- **CRD not installed** means no results and no error. Check with `apierrors.IsNotFound`.
- **Cluster-scoped custom resources have no path yet.** `pkg/kor/crds` only has `NamespacedCollectors`. The first one needs a `ClusterCollectors` there, used by both `GetUnusedAllNonNamespaced` (`all.go`, behind `IncludeCRDs`) and `retrieveNoNamespaceDiff` (`multi.go`, always).

## 4. Update the detectors of what it references

Do this for every referenced type from step 1. The lookup goes in the detector of the **referenced** type, next to its other lookups. For example, `secrets.go` has `retrieveIngressTLS` because Ingresses use Secrets.

1. Add a `retrieve...` function that returns the referenced names, and add them to the used names in `process...`.
2. List the users with an empty `metav1.ListOptions{}`, and don't apply `filterOpts` to them. Filters choose what is *reported*. A user hidden by `--exclude-labels` still uses its Secret.
3. If references can cross namespaces, or the user is cluster-scoped, list once for all namespaces and look results up by namespace. Copy `persistentVolumeSecretsOnce`. Don't limit it to the namespaces being scanned.
4. Follow every caller. A changed signature affects the single command (`GetUnused...`), `kor all` and `kor a,b` (`collect.go`), and the tests. All three must agree on what is used.
5. On an error, return it, so that nothing is reported from incomplete data. The exceptions are a CRD that is not installed and missing permissions for an optional type. Neither may remove results or stop the run: see `retrievePersistentVolumeSecrets` and "When the user is a custom resource".

### Pod templates

Detectors mostly find usage through running Pods. If the new type creates pods, check whether it can exist **without** any. A CronJob has none between runs, so a ConfigMap that only its `jobTemplate` uses would be reported.

In that case, its pod template must count in every detector that reads Pods for references: ConfigMaps, Secrets, ServiceAccounts, PVCs and PriorityClasses, and PDBs, which match templates by label. The ConfigMap and Secret loops work on a `Pod`. Move them into a function that takes a `PodSpec` rather than copying them, because they cover containers, init containers, ephemeral containers, and direct and projected volumes.

### When the user is a custom resource

Use `pkg/kor/resources/servicemonitor_references.go` as the reference. A ServiceMonitor names Secrets and ConfigMaps in `endpoints[]` (`basicAuth`, `tlsConfig`). The Prometheus Operator reads them itself, so no Pod mounts them, and only the ServiceMonitor shows that they are in use.

Detectors that don't have the dynamic client yet need it passed through `resources/collect.go`, `GetUnused...` and the command in `cmd/kor/resources`. A GroupVersionResource that both packages need goes in `pkg/core`.

**Count these references with or without `--include-crds`.** The flag decides which types are reported, not what counts as used. Otherwise plain `kor all --delete` deletes Secrets that a custom resource needs.

**Most users don't have the CRD, and nothing may change for them:** same results, no error, no warning. The API server has two answers for a missing CRD:

- `NotFound`: no references. Remember it, so other namespaces don't ask again.
- `Forbidden`, if permissions for it are missing too, because permissions are checked first. Also no references. Warn on stderr only if `core.ResourceKindList` shows that the type is installed, because only then can the results contain false positives.

Extend `TestResultsWithoutServiceMonitorCRD` for the new type. It compares the results of the single commands, `kor all` and `kor a,b` for both answers.

**Watch for silent test failures.** Many tests use a fake dynamic client that doesn't know your type, and some pass `nil`. The lookup then panics, `RunJobs` recovers, and that type is just missing from the output, so most tests still pass. Give those tests a fake client that serves the type (like `testutils.CreateTestServiceMonitorClient`), then check that this prints nothing:

```sh
go test -v ./pkg/kor/... 2>&1 | grep "Failed to process resource diff job"
```

## 5. Test

For the new type: used, unused, each reason, `kor/used` labels, exceptions, `--delete`, both `GroupBy` values, and for custom resources a missing CRD. Add it to `pending_deletion_test.go` (built-in) and to the `all` and `multi` tests.

For **each referenced type**, in that type's own test file:

- An object referenced only by the new type is not reported.
- The same object is reported once the reference is gone. Without this, the first test can pass for the wrong reason.
- A reference with the same name in another namespace does not count, unless the API allows it.
- The user still counts when filters exclude it.

Then run:

```sh
make lint
make test
make validate-exception-sorting validate-exception-duplications
```

The two `validate` targets always exit 0, so read their output. Several existing files are already listed as not sorted; only make sure yours isn't. If it is, sort just that file, because `make sort-exception-files` rewrites the others too and fails on macOS:

```sh
f=pkg/kor/resources/exceptions/<r>s/<r>s.json
jq 'with_entries(.value |= sort_by(.Namespace, .ResourceName))' "$f" > "$f.tmp" && mv "$f.tmp" "$f"
```

If a disposable cluster is available, create one used and one orphaned object, plus an object that only the new type references. Run the single command, `kor all`, and `kor all --include-crds` for custom resources. Check the kubectl context first, and use `--delete` only with `-n <test namespace>`.

`.github/workflows/kor-ci.yaml` runs `kor all --delete` on a real cluster. Add an unused object of the new type there if it is built-in.

## 6. Permissions and docs

- `charts/kor/values.yaml`: allow the new type under `rbac.rules`. This is also needed for a type that is only read as a user. Bump the version in `Chart.yaml` and regenerate the chart README with helm-docs (see `AGENTS.md`), because CI checks both.
- `README.md`: built-in types go in the resource list, subcommands and "Supported resources and limitations". CRD-backed types go in the list at the top, subcommands and "Supported CRDs".
- `README.md`, **rows of referenced types**: add the new user to "What it looks for", and remove any known false positive this fixes.

## Before you finish

- [ ] Every reference from step 1 is handled in the referenced type's detector, or the PR says why not.
- [ ] The single command, `kor all` and `kor a,b` agree on what is used.
- [ ] Each referenced type has a test that fails without the new lookup.
- [ ] The places found by `git grep` for the type you copied are covered.
- [ ] Lint and tests pass.
