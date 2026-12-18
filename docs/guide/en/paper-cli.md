# ourfruit CLI

<!-- doc-summary: Download and verify ourfruit CLI, connect to a site, edit and publish papers, and check versions and exit codes -->

Open **ourfruit CLI** in the sidebar (`/-/cli`). Choose macOS / Linux or Windows PowerShell and run the copied install command in your terminal. The script selects the ZIP for your operating system and processor and verifies its SHA-256 before installing. Run the same command again to update. On macOS and Linux you need `curl`, `unzip` and either `sha256sum` or `shasum`.

Run `ourfruit --version` to check the installation. The copied command updates `PATH` for the current terminal only. If a new terminal cannot find `ourfruit`, add `~/.local/bin` (Windows `%USERPROFILE%\.local\bin`) to your user `PATH`.

Run `ourfruit uninstall` to remove the CLI. This keeps your papers and saved accounts. To sign out, run `ourfruit auth logout` first.

You can also download a ZIP manually. Verify its SHA-256 against the download page, then extract it and run `./ourfruit install` or `.\ourfruit.exe install` in PowerShell from that folder. Keep the CLI and server in separate directories because they share a filename.

## Connect to a site

The first time you run `ourfruit auth login`, the CLI opens [ourfruit.org](https://ourfruit.org) in your browser. Check the account and approve access. The CLI remembers the site after you sign in.

```sh
ourfruit auth login
ourfruit auth status
ourfruit cli version --check
ourfruit paper feed --limit 5
ourfruit paper --help
```

To connect to another site, run `ourfruit --url https://papers.example.org auth login` or set `OURFRUIT_URL`. Include any site subpath and omit `/api/v1`. Use HTTPS except on loopback.

Use `ourfruit auth login --no-browser` to print the link and open it on the same computer. Request organization access with `auth login --organization` to create organization papers. Unlock your system keyring so the CLI can save and refresh your login. Use `ourfruit auth switch @alice` to select a saved account and `ourfruit auth logout` to remove the active local login. Revoke access on the website under Settings → Applications.

For automation with a personal access token, specify the issuing site with `OURFRUIT_URL` or `--url`. Create a token in [Settings](settings.md#applications-and-tokens). Set `OURFRUIT_TOKEN` using a hidden terminal prompt or a CI secret, then run `ourfruit cli status` to check the account, site and scopes. Clear the token before switching sites.

Grant the scopes you need. Reading private manuscripts takes `read:repository`. Committing edits takes `write:repository` and write access to the repository. Listing private bookmarks takes `read:user`. Bookmarks require a token that permits private access.

Each command group accepts `--url`, `--token`, `--timeout` (default `30s` per HTTP request) and `--json`. Prefer an environment variable for the token to keep it out of your command history. With `--json`, a command prints its result or a single `error` object with `code`, `message`, `retryable` and `exit_code`.

## Write across the website and CLI

Install Git and create a paper from the parent directory. New papers are public by default. Add `--private` for a private paper. For an existing web draft, run `ourfruit repo clone alice/my-research` and enter its directory.

```sh
ourfruit init my-research --title "My research"
cd my-research
ourfruit author invite @bob
ourfruit author list
```

The creator appears on the byline automatically. Invitees sign in to their own account and run `ourfruit author invitations` and `ourfruit author accept --repo alice/my-research`. Replace `accept` with `decline` to decline. They can also respond under Co-author invitations on the site. Give them read access first for private papers. Authorship grants no editing rights.

Change the order under Draft authors or with `ourfruit author up @bob` or `down @bob`. Use `remove @bob` to cancel an invitation or remove a co-author. Co-authors can run `ourfruit author leave`. Check the accepted authors and their order before publishing. Earlier versions retain their original bylines.

Enter paper details in `paper.yaml`. A title is required. Add `body_format: latex` for LaTeX source.

```yaml
title: My research
abstract: We compared two methods.
keywords: [data, analysis]
language: en
```

Write the body in `paper.md` and a list of references in `references.yaml`. Use `[]` for an empty list. To cite `[@study]` in the body, add this reference.

```yaml
- cite_key: study
  doi: 10.1000/example
```

Work in the repository root on the default branch. Run `ourfruit sync` to fast-forward after web edits. Reconcile divergent histories with Git.

```sh
ourfruit preview
ourfruit preview -o preview.html
ourfruit submit -m "Update results"
ourfruit publish
```

Preview reads local files and the accepted byline from the site, showing LaTeX as source. Add `--offline` to skip the byline and work offline. `submit` pushes the three manuscript files plus optional `paper.pdf`, `figures/` and `materials/` together to the web draft. `publish` releases the submitted commit. Repeating it for the same commit returns the existing version. Use `ourfruit paper create` to create a remote paper only, or add `--legacy` for the old single-file format.

## Edit a draft

Replace `lab/scaling-atlas` with your repository. This downloads only `paper.md`, which contains the body for new papers and also includes metadata for legacy papers. For a particular snapshot, replace `--draft` with `--version v1`, `--revision ID` or `--commit SHA`. If the file exists, use `-o` to choose a new name or `--force` to replace it.

```sh
ourfruit paper source lab/scaling-atlas --draft -o paper.md --json
```

Edit the file and pass the returned file `sha` to `--sha`. The next example creates a branch for the changes. Omitting `--new-branch` commits to the base branch, which defaults to the repository's default branch. If someone else edited the file, download a fresh copy to another path and reconcile the changes before retrying. Use the reviewed `commit` when publishing.

```sh
ourfruit paper update lab/scaling-atlas --file paper.md --sha "$FILE_SHA" --new-branch revise-table --message "Expand Table 2" --json
ourfruit paper pr create lab/scaling-atlas --head revise-table --title "Expand Table 2"
```

To get the entire repository and its history, install Git and run `ourfruit repo clone lab/scaling-atlas`. This command clones over HTTP(S). Later pushes use your local Git credentials.

## Find and save papers

```sh
ourfruit paper feed --query scaling --page 1 --limit 10 --json
ourfruit paper citations lab/scaling-atlas --version v1
ourfruit paper attestations lab/scaling-atlas --verdict reproduced
ourfruit paper endorsements lab/scaling-atlas
ourfruit paper bookmark save lab/scaling-atlas --version v1 --collection "To read"
ourfruit paper bookmark list --json
ourfruit paper bookmark remove lab/scaling-atlas
```

Use the discussion ID for `--discussion` in an attestation. Use the topic number for replies and pull request links.

## Common workflows

```sh
# 1. Create a new paper repository
ourfruit paper create scaling-atlas --title "Scaling Atlas" --json

# 2. Read metadata, export a citation, download a version's PDF and list revisions
ourfruit paper get lab/scaling-atlas --version v1 --json
ourfruit paper cite lab/scaling-atlas --format bibtex
ourfruit paper pdf lab/scaling-atlas --version v1 --output scaling-atlas-v1.pdf
ourfruit paper revisions lab/scaling-atlas --json

# 3. Start an anchored discussion, preview a proposal, wait for the build, merge and publish
ourfruit paper discussion create lab/scaling-atlas --version v1 --section results --title "Check Table 2" --body "How were duplicates filtered?" --json
ourfruit paper pr preview lab/scaling-atlas 4 --json
ourfruit paper build status lab/scaling-atlas --pr 4 --wait --json
ourfruit paper pr merge lab/scaling-atlas 4 --expect-head "$REVIEWED_SHA" --json
ourfruit paper publish lab/scaling-atlas --commit "$MERGED_SHA" --title "Revise Table 2" --json
ourfruit paper star lab/scaling-atlas --json
```

## Verifying and reproducing versions

```sh
ourfruit paper feed --view materials --json
ourfruit paper endorse lab/scaling-atlas --version v1 --summary "Sample selection and exclusion criteria are clear" --json
ourfruit paper attest lab/scaling-atlas --version v1 --verdict reproduced --summary "Independent recomputation matches Table 2" --evidence "https://example.org/runs/42" --json
ourfruit paper create replication --cite lab/scaling-atlas@v1 --relation replicates --json
ourfruit paper pr create lab/scaling-atlas --head revise-table --title "Explain the sample" --discussion 4 --json
ourfruit paper pr review lab/scaling-atlas 5 --event COMMENT --body "Checked the sample notes" --json
ourfruit paper publish lab/scaling-atlas --commit "$MERGED_SHA" --title "Explain the sample" --request-id sample-note-1 --json
```

`ourfruit paper feed` orders papers by first publication by default, so publishing a new version does not move a paper back to the top. Use `--view materials` to find versions with materials, or `--view challenges` for versions with challenges. The old views `battle_tested` and `hot_unverified` are retired, and requesting them returns HTTP 410.

`ourfruit paper get --json` returns a version's `lifecycle` and `report_summary`. Each report counts as reproduced (`reproduced`), challenged (`challenged`) or counterevidence (`falsified`). Endorsements and open challenge discussions are counted separately. Each account keeps at most one current report per version, and submitting again updates it. Provide an evidence link when submitting, or use `--discussion` to name a discussion ID on the same commit. A discussion URL on the site must point at an anchor on the same published commit of this repository, and reading it needs access to discussions. With a token, that also takes the `read:issue` scope.

Co-authors can declare themselves with `--coauthor` on `ourfruit paper attest`, or use the verification page for legacy single-file papers. Report totals include related parties, and the details name known relationships. Withdraw your report with `ourfruit paper attest lab/scaling-atlas --version v1 --withdraw`, and an endorsement with the same option on `ourfruit paper endorse`. When retrying a publish request, reuse the same request ID, commit and title.

Bookmarks on the web are saved per account, can be grouped into collections and track reading progress. Maintainers give a reason when retracting in the revision history. Retracted snapshots, their evidence and citations stay available.

## Automated downloads and version checks

Send `GET /api/v1/cli` at the site root for the client name, documentation and `latest_release_url`. When downloads are available, `GET /api/v1/cli/releases/latest` returns the current version, `checksums_url` and `assets`. Select by `os` (`darwin`, `windows`, `linux`) and `arch` (`amd64`, `arm64`). Download from `browser_download_url` and compare the file's digest with `sha256`.

To pin a version, request `GET /api/v1/cli/releases/{version}`. Each site serves its current bundled version. When downloads are unavailable, discovery omits `latest_release_url`. Requests for unavailable releases return HTTP 404.

## Exit codes

| Exit code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | General, network or server error (retry when the JSON has `retryable: true`) |
| `2` | Invalid arguments, a malformed request (HTTP `400`) or a retired paper view (HTTP `410`) |
| `3` | Not authenticated or not permitted (HTTP `401` / `403`) |
| `4` | The resource does not exist (HTTP `404`) |
| `5` | An existing local file, a conflict or an outdated base commit (HTTP `409` / `412`) |
| `6` | Validation failed, including a stale file SHA (HTTP `422`) or the build failed (`build status`) |
