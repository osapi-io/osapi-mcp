set allow-duplicate-variables

# Optional modules: mod? allows `just fetch` to work before .just/remote/ exists.
import? '.just/remote/go.just'
import? '.just/remote/md.just'
import? '.just/remote/just.just'

# No documentation site, so md formats every markdown file in the repository.
md_site_dir := ""

# --- Fetch ---

# List the recipes
default:
    @just --list

# Fetch shared justfiles from osapi-justfiles
#
# It clones the latest commit of main from github.com. The raw URL of a branch
# is cached for five minutes, so a run just after a merge got the old modules
# and said nothing (osapi-io/osapi-justfiles#108). raw.githubusercontent.com
# also answered 503 for more than a minute on 25 December 2026. A clone has
# neither problem. The commit goes to .just/remote/VERSION, so a build records
# what it used.
fetch:
    #!/usr/bin/env bash
    set -euo pipefail
    src=$(mktemp -d)
    trap 'rm -rf "$src"' EXIT
    for try in 1 2 3; do
        git clone -q --depth 1 https://github.com/osapi-io/osapi-justfiles "$src" && break
        [ "$try" = 3 ] && exit 1
        sleep 10
    done
    sha=$(git -C "$src" rev-parse HEAD)
    mkdir -p .just/remote
    for module in go md just; do
        cp "$src/$module/$module.just" .just/remote/
    done
    echo "$sha" > .just/remote/VERSION
    echo "osapi-justfiles $sha"

# The checks of this repository, after the shared checks of the go module.
# `just test` runs them, and CI reads them (`just go-ci-checks`): a check added
# here runs on a laptop and in CI, with no change to the workflow.
go_extra_slow_checks := "go-generate-check"

# Fail when what go generate writes is not what is committed
#
# The mocks are generated. Each generated file is compared, before and after
# regenerating, so uncommitted work elsewhere does not trip it.
go-generate-check:
    #!/usr/bin/env bash
    set -euo pipefail
    generated() {
        find . \( -path ./.worktrees -o -path ./.git \) -prune -o \
            -type f \( -name '*.gen.go' -o -name '*.gen_test.go' \) -print | sort | xargs shasum
    }
    before=$(generated)
    go generate ./...
    if [ "$before" != "$(generated)" ]; then
        diff <(echo "$before") <(generated) || true
        echo "generated code is stale: run go generate ./... and commit the result" >&2
        exit 1
    fi

# --- Top-level orchestration ---

# Install all dependencies
deps:
    just go-deps

# Run all tests
#
# md-fmt-check runs here, not in go_slow_checks: CI checks markdown in its own
# workflow, and the Go check jobs have no uv.
test:
    just go-test
    just md-fmt-check

# Generate code
generate:
    just go-generate

# Format, lint, and generate before committing
ready:
    just generate
    just md-fmt
    just go-fmt
    just go-vet
    just just-fmt
