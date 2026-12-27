#!/bin/sh
# The one check of the repo. Until code exists, it checks only documents and issues.
set -eu
cd "$(dirname "$0")/.."
sisyphus lint
