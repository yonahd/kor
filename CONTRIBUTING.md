## Contributing to kor

Thank you for considering contributing to `kor`! We appreciate your interest in helping us improve our project and push the K8s community forward.

### How Can I Contribute?

There are several ways you can contribute to `kor`:

1. **Reporting Bugs**: If you encounter a bug or unexpected behavior, please open an issue on our GitHub repository. Please include as much detail as possible to help us reproduce and fix the issue.

2. **Suggesting Enhancements**: If you have ideas for new features or improvements, feel free to suggest them by opening an issue. We welcome your input and feedback!

3. **Submitting Pull Requests**: If you'd like to contribute directly to the codebase, you can submit pull requests with bug fixes, new features, or improvements. Please make sure to follow our coding guidelines and provide clear explanations for your changes.

### Join Our Community

We have a Discord server where you can engage with other contributors, ask questions, and discuss ideas related to `kor`. Join us here to connect with the community!

[![Discord](https://discord.com/api/guilds/1159544275722321990/embed.png)](https://discord.gg/ajptYPwcJY)

### Getting Started

To get started contributing, follow these steps:

1. Fork the repository on GitHub.
2. Clone your forked repository to your local machine.
3. Install any necessary dependencies.
4. Make your changes and test thoroughly.
5. Commit your changes with clear and descriptive commit messages.
6. Push your changes to your fork on GitHub.
7. Submit a pull request to the main repository, clearly explaining the changes you've made.
8. If the PR is related to an open issue, link it. Successfullly merging might close it.

### Repository Structure
As adding new orphaned resources capabilities requires the addition or modification of multiple files in the repo, here are some highlighted files to simplify the process:

```
.
├── charts/kor/templates
│   └── role.yaml
├── cmd/kor
│   ├── <resource>s.go
│   └── root.go
├── pkg/kinds
│   └── kinds.go
├── pkg/kor
│   ├── exceptions
│   │   └── <resource>s
│   │       └── <resource>s.json
│   ├── all.go
│   ├── create_test_resources.go
│   ├── delete.go
│   ├── multi.go
│   ├── scan.go
│   ├── <resource>s.go
│   └── <resource>s_test.go
└── README.md
```

- `pkg/kinds/kinds.go` - define the names of the new resource, see [Resource Naming Convention](#resource-naming-convention).
- `pkg/kor/<resource>s.go` - add a new capability to map and manage unused objects of type \<resource>. Only write what is specific to the resource: listing it and deciding whether it is used. The shared functions in `pkg/kor/scan.go` do the rest (filters, exceptions, `kor/used` labels, finalizers, deletion and output), see `pkg/kor/daemonsets.go` for a short example.
- `pkg/kor/<resource>s_test.go` - add a Go test suite to cover your new methods.
- `pkg/kor/create_test_resources.go` - create a test resource of type \<resource>.
- `pkg/kor/all.go` - add your new resource to `kor all` command to map all unused resources.
- `pkg/kor/delete.go` - add a deletion functionality to apply on unused instances of type \<resource>.
- `pkg/kor/multi.go` - allow finding your new resource in a comma-separated query along other resources.
- `pkg/kor/exceptions/<resource>s/<resource>s.json` - list default unused instances of type \<resource> to avoid false-positive results.
- `cmd/kor/<resource>s.go` - add a `New<Resource>Cmd` function that returns the command for your new functionalities, and add it to the list in `New` in `cmd/kor/root.go`.
- `charts/kor/templates/role.yaml` - grant get/list/watch permissions to the new resource in a namespaces/cluster-scoped level.
- `README.md` - introduce your added capabilities to `kor`.

### Resource Naming Convention

Write the name of a Kubernetes resource the same way everywhere. What is right depends on where the name is used:

| Where | Convention | Examples |
| ----- | ---------- | -------- |
| Text for people: docs, comments, logs, errors, reasons, command descriptions | The `kind` of the Kubernetes API, in PascalCase and as one word. Plurals follow the same casing | `DaemonSet`, `ConfigMaps`, `NetworkPolicies`, `Pods` |
| Exported Go identifiers | PascalCase | `GetUnusedDaemonSets`, `NewConfigMapCmd` |
| Unexported Go identifiers | camelCase, only the first letter changes | `daemonSet`, `usedConfigMaps`, `processNamespaceDaemonSets` |
| Commands, aliases, file and directory names, resource names in RBAC rules, names of test objects | All lowercase, without separators inside the kind | `kor daemonset`, `configmaps.go`, `test-configmap` |
| Helm values | camelCase, like the fields of the Kubernetes API | `cronJob`, `serviceAccount` |

In Go code, do not write these names as strings. `pkg/kinds` defines every kind and derives the other forms from it:

| Use | For | `ConfigMap` | `PersistentVolumeClaim` |
| --- | --- | ----------- | ----------------------- |
| `string(kind)` | Comparing with fields of the Kubernetes API | `ConfigMap` | `PersistentVolumeClaim` |
| `kind.DisplayName()`, `kind.DisplayPlural()` | Messages, headings and command descriptions | `ConfigMap`, `ConfigMaps` | `PVC`, `PVCs` |
| `kind.ResultName()` | Keys of the output | `ConfigMap` | `Pvc` |
| `kind.CommandName()`, `kind.CommandAliases()` | Commands | `configmap`; `cm`, `configmaps` | `persistentvolumeclaim`; `pvc`, `persistentvolumeclaims` |

Names inside a longer sentence, such as a reason or an error, can be written out. Tests spell out the names they expect, so that they notice when one changes.

Abbreviations:

- Only `CRD`, `HPA`, `PDB`, `PV` and `PVC` may be used instead of the full kind. They are written in upper case, with a lowercase `s` for the plural: `PVCs`, `GetUnusedPVCs`, `usedPVCs`. At the start of an unexported Go identifier they are all lowercase: `pvcNames`.
- Do not use other abbreviations, such as `DS`, `SA`, `CM` or `CRB`, in text or in the names of functions. The short names of `kubectl` are fine as command aliases (`kor ds`), and in lowercase as local variables (`cm`, `sa`).

For the resource `DaemonSet`, this means that `Daemonset`, `daemon set` and `DS` are always wrong, `daemonSet` is only right in Go code and Helm values, and `daemonset` only in commands, files and object names.

Good to know:

- Everyday words are only capitalized when they mean the Kubernetes resource: "the Service has no endpoints", but "an ingress rule of a NetworkPolicy". `namespace` stays lowercase, as it is a scope and not a resource that `kor` reports.
- Put literal values, such as commands and field names, in backticks: `kor configmap`, `serviceAccountName`.
- The results of `kor` name five types `Crd`, `Hpa`, `Pdb`, `Pv` and `Pvc`. These names are the keys of the JSON and YAML output and the `kind` label of the metrics, so they are kept to not break existing users. The same goes for the keys of the exception files (`exceptionCrds`, `exceptionPdbs`). Use the kind or its upper case abbreviation for new types.

`make validate-naming` checks this convention, including that names come from `pkg/kinds`, and is part of `make test`. It cannot tell whether an everyday word such as "service" or "job" means the resource, so check those yourself. For a new resource type, add its kind to `pkg/kinds/kinds.go`, and the check covers it too. If the kind is an everyday word, also add it to `everydayWords` in `hack/naming/naming_test.go`.

### Code of Conduct

Our project follows the [MIT License](https://github.com/yonahd/kor/blob/main/LICENSE), allowing for open collaboration and distribution. We expect all participants to engage respectfully and professionally in discussions and contributions, ensuring a respectful and inclusive environment for everyone involved. Failure to comply may result in appropriate actions determined by project maintainers.

### Resources

- [Issue Tracker](https://github.com/yonahd/kor/issues): Report bugs and suggest enhancements.
- [Pull Requests](https://github.com/yonahd/kor/pulls): Submit pull requests with your contributions.
- [Release Process](RELEASE.md): Learn about the release process for applications and Helm charts.

Thank you for contributing to `kor`! We look forward to your involvement in our project. If you have any questions, feel free to reach out to us.
