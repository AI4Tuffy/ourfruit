# ourfruit Paper CLI

The paper CLI gives researchers and AI agents scriptable access to paper repositories without a browser. Run it via `ourfruit paper ...` or build the standalone client binary with `go build -o paper ./cmd/paper`.

## Authentication and Instance Target

Set your instance URL and access token via flags or environment variables:

```sh
export OURFRUIT_URL="https://papers.example.org"
export OURFRUIT_TOKEN="your-access-token"
```

Global flags supported by every subcommand:

- `--url` (`OURFRUIT_URL`)
- `--token` (`OURFRUIT_TOKEN`)
- `--json` for machine-readable JSON output (errors also emit JSON with `code`, `message`, `retryable`, and `exit_code`)
- `--timeout` HTTP request timeout (default `30s`)

## Common Workflows

```sh
# Create a new paper and generate an Actions PDF workflow
ourfruit paper create scaling-atlas --title "Scaling Atlas" --json
ourfruit paper workflow init --engine typst

# Read metadata, citations, revisions, or download compiled PDF
ourfruit paper get lab/scaling-atlas --version v1 --json
ourfruit paper cite lab/scaling-atlas --format bibtex
ourfruit paper pdf lab/scaling-atlas --version v1 --output scaling-atlas-v1.pdf
ourfruit paper revisions lab/scaling-atlas --json

# Collaborate via anchored discussions and pull requests
ourfruit paper discussion create lab/scaling-atlas --version v1 --section results --title "Check Table 2" --body "How were duplicates filtered?" --json
ourfruit paper pr preview lab/scaling-atlas 4 --json
ourfruit paper build status lab/scaling-atlas --pr 4 --wait --json
ourfruit paper pr merge lab/scaling-atlas 4 --expect-head "$REVIEWED_SHA" --json
ourfruit paper publish lab/scaling-atlas --commit "$MERGED_SHA" --title "Revise Table 2" --json
ourfruit paper star lab/scaling-atlas --json
```

## Exit Codes

- `0`: Success
- `1`: General / network / server error (retryable when `retryable: true`)
- `2`: Invalid CLI usage or bad request (`400`)
- `3`: Authentication or permission denied (`401` / `403`)
- `4`: Resource not found (`404`)
- `5`: Conflict or stale head / commit (`409` / `412`)
- `6`: Validation failure (`422`) or failed build status (`build status`)
