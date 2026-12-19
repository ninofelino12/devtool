#!/usr/bin/env bash
set -euo pipefail

echo "Building devtool..."
go build -o devtool .
echo "Build selesai: ./devtool"
