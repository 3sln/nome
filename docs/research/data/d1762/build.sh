#!/bin/sh
# copy generated deflate/inflate/port into this module and build
set -e
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a43c13d9b79adc35a
H=$(cd "$(dirname "$0")" && pwd)
for m in deflate inflate; do mkdir -p $H/$m; cp $R/gen/go/$m/$m.go $H/$m/; done
mkdir -p $H/port; cp $R/host/go/port/*.go $H/port/
printf 'module nome\n\ngo 1.21\n' > $H/go.mod
cd $H && GOCACHE=$R/.cache/go-build go build -o $H/hb ./cmd
