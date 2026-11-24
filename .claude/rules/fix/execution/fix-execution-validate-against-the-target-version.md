---
description: Validate code, config or artifacts against the version the target runs (CI images, Docker base images, pinned dependencies) — never against the local version lying around
paths: ["back/**", "front/**", "services/**", "**/Dockerfile", "**/docker-compose*.yml", "**/compose*.yml", ".github/**"]
trigger: always_on
---

# RULE: Validate against the VERSION the target runs — never against the local version lying around

## Rule

1. **Establish the version the target runs before validating**: the Go version in `go.mod` and in the Docker base image, the Node and Flutter versions of the CI, the Android API levels of the mobile build, the dependencies **pinned** by `go.sum`, the web lockfile and `pubspec.lock`.
2. **For every "recent" feature** (a Go standard library function, a browser API, a Flutter or React API, a Compose field), check when it was introduced and whether the target runs that version before adopting it. A browser API that works in your Chrome may be missing from another common browser the subject requires.
3. **State the validated version in the report**: "build green" means nothing; "build green under Go <the number `go version` printed> and Node <the number `node --version` printed>, CI to be confirmed" is a result. Untested parity is stated as a residual risk.

### Read the latest stable release on the official source too, and say how it differs

1. **Before relying on a library API in a plan**, read it on the library's official source (its repository at the release tag, its official documentation) for **both** the pinned version and the latest stable release, and state the two version numbers.
2. **Compare what the plan uses between the two**: say whether it is identical, and list what differs. A tag of the official repository is a source; memory is not.
3. **A newer release is information, never a mandate**: no pinned version is changed unless the user asks for it.

### A tool version is copied from that tool's own output

1. **Before writing a version anywhere** (a report, a pull request, `.context/context.md`), run the tool's `--version` (or `go version`) in the setup that produced the result and copy the number it prints. Inside Docker, ask the container, not the host.
2. **A version written in a rule, an example or an earlier report is never yours**: it was true for someone else's machine on another day.

## Example

- ❌ **Before (wrong)**: using a Go standard library function added in a recent release because the local Go has it → the Docker build, on the older Go of its base image, fails.
- ✅ **After (right)**: check in the Go release notes when it was added, compare with `go.mod` and the base image, and cite the tested versions in the PR.
