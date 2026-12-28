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
├── charts/kor/values.yaml
├── cmd/kor
│   ├── config           # global flag values and helpers, shared by all commands
│   ├── resources        # one command per built-in resource
│   │   ├── commands.go
│   │   └── <resource>s.go
│   ├── crds             # one command per CRD-backed resource
│   │   ├── commands.go
│   │   └── <resource>s.go
│   └── root.go, all.go, exporter.go
├── pkg
│   ├── core             # clients, output, deletion and exceptions, shared by all detectors
│   ├── testutils        # objects and helpers for tests
│   └── kor
│       ├── resources    # detection of built-in resources
│       │   ├── collect.go
│       │   ├── exceptions/<resource>s/<resource>s.json
│       │   ├── <resource>s.go
│       │   └── <resource>s_test.go
│       ├── crds         # detection of CRD-backed resources, same structure
│       │   ├── collect.go
│       │   ├── delete.go
│       │   └── ...
│       └── all.go, multi.go, exporter.go
└── README.md
```

Imports only go one way: `pkg/kor` → `pkg/kor/resources` and `pkg/kor/crds` → `pkg/core`. The `resources` and `crds` packages must not import each other.

A new resource can also be the only user of existing ones, such as a Secret that only the new resource references. Update the detectors of everything it references, or `kor` reports those as unused. [`.claude/skills/add-resource/SKILL.md`](.claude/skills/add-resource/SKILL.md) describes the whole process, and Claude Code uses it automatically.

#### Built-in resources

- `pkg/kor/resources/<resource>s.go` - add a new capability to map and manage unused objects of type \<resource>. Only write what is specific to the resource: listing it and deciding whether it is used. The shared functions in `pkg/core/scan.go` do the rest (filters, exceptions, `kor/used` labels, finalizers, deletion and output), see `pkg/kor/resources/daemonsets.go` for a short example.
- `pkg/kor/resources/<resource>s_test.go` - add a Go test suite to cover your new methods.
- `pkg/kor/resources/collect.go` - register it in `NamespacedCollectors` or `ClusterCollectors`. This adds it to `kor all`, `kor exporter` and comma-separated queries.
- `pkg/kor/resources/exceptions/<resource>s/<resource>s.json` - list default unused instances of type \<resource> to avoid false-positive results.
- `pkg/core/delete.go` - add a deletion functionality to apply on unused instances of type \<resource>.
- `pkg/testutils/resources.go` - create a test resource of type \<resource>.
- `cmd/kor/resources/<resource>s.go` - add a `New<Resource>Cmd` function that returns the command for your new functionalities, and add it to the list in `cmd/kor/resources/commands.go`.
- `charts/kor/values.yaml` - grant get/list/watch permissions to the new resource under `rbac.rules`.
- `README.md` - introduce your added capabilities to `kor`.

#### CRD-backed resources

These are instances of custom resources, such as ServiceMonitors. They are only part of `kor all` and `kor exporter` with `--include-crds`. CRDs themselves (`kor crd`) are a built-in resource. Use `servicemonitors.go` as the reference:

- `pkg/kor/crds/<resource>s.go` and `<resource>s_test.go` - add the detection, using the dynamic client. Return no results and no error when the CRD is not installed, and treat a resource as used when it is unclear.
- `pkg/kor/crds/collect.go` - register it in `NamespacedCollectors`.
- `pkg/kor/crds/delete.go` - add it to `customResources` to support `--delete`.
- `pkg/kor/crds/exceptions/<resource>s/<resource>s.json`, `pkg/testutils`, `cmd/kor/crds/<resource>s.go`, `charts/kor/values.yaml` and `README.md` - as for built-in resources.

### Code of Conduct

Our project follows the [MIT License](https://github.com/yonahd/kor/blob/main/LICENSE), allowing for open collaboration and distribution. We expect all participants to engage respectfully and professionally in discussions and contributions, ensuring a respectful and inclusive environment for everyone involved. Failure to comply may result in appropriate actions determined by project maintainers.

### Resources

- [Issue Tracker](https://github.com/yonahd/kor/issues): Report bugs and suggest enhancements.
- [Pull Requests](https://github.com/yonahd/kor/pulls): Submit pull requests with your contributions.
- [Release Process](RELEASE.md): Learn about the release process for applications and Helm charts.

Thank you for contributing to `kor`! We look forward to your involvement in our project. If you have any questions, feel free to reach out to us.
