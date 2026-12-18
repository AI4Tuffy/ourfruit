# Team development guide

[简体中文](CONTRIBUTING.zh-cn.md)

This guide is for team members with access to the private **ourfruit** repository. It covers changes to the platform. To propose edits to a paper, see [Proposing and reviewing revisions](docs/guide/en/proposals.md).

## Reporting security issues

Report vulnerabilities and possible data leaks directly to the maintainers as described in the [security policy](SECURITY.md). Keep sensitive details out of issues and pull requests.

## AI-assisted contributions

AI tools are welcome, but you are fully responsible for what you submit and must disclose their use:

1. Review AI-generated code carefully before asking for review, and make sure you understand it well enough to explain and change its design.
2. Verify the change by hand, and add automated tests where needed.
3. Add an `Assisted-by: AGENT_NAME:MODEL_VERSION` trailer to commit messages and pull request descriptions as described in [AGENTS.md](AGENTS.md).
4. Keep discussions and replies to reviews short and accurate. Don't answer reviewers with AI text you haven't checked yourself.

## Issues and design discussions

### Reporting a problem

Search this repository’s issues first. If the problem is new, open an issue with the smallest steps that reproduce it and details about your environment.

### Common issue types

- `bug`: unexpected behavior in the frontend or backend
- `feature`: a new feature (explain the use case and the expected interaction first)
- `enhancement`: improving an existing feature or experience
- `refactoring`: restructuring for maintainability

### Discuss large changes first

Before building a large feature or changing a core flow, discuss the approach in an issue, so the work doesn't have to be redone because of a conflicting direction. Pull requests should focus on the concrete change, not on architecture debates from scratch.

### Closed issues and pull requests

Don't start new topics under closed or merged issues and pull requests. Open a new issue and link the old one instead.

## Building, formatting and testing

Install Git, [GNU Make](https://www.gnu.org/software/make/) and the [Go](https://go.dev/doc/install) toolchain specified in [`go.mod`](go.mod). Use the Node.js and pnpm versions specified by `engines.node` and `packageManager` in [`package.json`](package.json). Building CLI downloads requires `zip` and either `sha256sum` or `shasum`. Template and YAML checks also require [uv](https://docs.astral.sh/uv/).

```sh
make build            # build bin/ourfruit with the frontend embedded
./bin/ourfruit web    # run it, then open http://localhost:3000
make help             # list every build, lint and test target
```

Before submitting, run `make fmt` and the linters for what you changed (`make lint-backend`, `make lint-frontend`, or `make lint` for everything), and the related tests:

- Go unit tests: `go test -run '^TestName$' ./modulepath/`
- Integration tests on SQLite: `make test-integration#TestName`
- Frontend tests: `pnpm exec vitest <path-filter>`

## Copyright headers

New `.go` files need a copyright and license header with the current year:

```go
// Copyright <current year> The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT
```

Existing headers don't change when someone else edits the file.

## Interface text

Interface text always comes in English and Simplified Chinese. Edit [`locale_en-US.json`](options/locale/locale_en-US.json) and [`locale_zh-CN.json`](options/locale/locale_zh-CN.json) together. Other languages are updated by the sync process, so don't edit them by hand in regular pull requests.

## Pull requests

### Keep them focused and small

- **Small steps**: solve one clear problem per pull request, and don't mix in unrelated refactoring or formatting.
- **Branches**: if you have write access, push a branch to this repository and open a pull request against `main` for review.

### Title and description

Titles follow [Conventional Commits](https://www.conventionalcommits.org/), plus the ourfruit/Gitea `enhance` type:

```text
type(scope)!: subject
```

Common types:

- `feat`: a significant new user-facing feature
- `enhance`: a small user-facing improvement (wording, style tweaks, interaction)
- `fix`: a bug, security or experience fix
- `docs`: documentation only
- `refactor`: restructuring without changing external behavior
- `perf`: performance
- `test`: adding or fixing tests
- `build` / `ci` / `chore` / `style` / `revert`: build, CI, housekeeping, formatting or reverts (never combined with the `!` breaking marker)

The description briefly says **what changed and why**:

- For interface changes, include before and after screenshots in the dark theme.
- To close an issue, end the description with `Fixes: <full issue URL>`.

### Breaking changes

If a change breaks API output, removes a configuration option or changes a default in a way that needs manual action, explain why in the description and add a prominent section on the impact and how to migrate:

```md
## :warning: BREAKING :warning:
```

### Updating an open pull request

Once review has started, respond to feedback with **new commits**. Don't rebase or squash away the review history, so reviewers can see what changed since they last looked. History is handled when merging.

## Documentation

If a change affects how people use ourfruit, the CLI, the API or configuration, update the user guide in the same pull request, in both [`docs/guide/`](docs/guide/getting-started.md) (Chinese) and [`docs/guide/en/`](docs/guide/en/getting-started.md) (English). Developer and design docs are kept in Chinese only.

## Developer Certificate of Origin

By submitting a pull request you agree to the [DCO](https://developercertificate.org/) and the [MIT license](LICENSE).
