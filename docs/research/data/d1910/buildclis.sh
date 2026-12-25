#!/bin/sh
set -e
python3 /private/tmp/claude-501/s/268018980778/scratchpad/d1910/src/buildcli.py /private/tmp/claude-501/s/268018980778/scratchpad/d1910/mainsrc /private/tmp/claude-501/s/268018980778/scratchpad/d1910 && mv /private/tmp/claude-501/s/268018980778/scratchpad/d1910/bin/nome /private/tmp/claude-501/s/268018980778/scratchpad/d1910/bin/cli-base
python3 /private/tmp/claude-501/s/268018980778/scratchpad/d1910/src/buildcli.py /Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa498f008fe2f5061 /private/tmp/claude-501/s/268018980778/scratchpad/d1910 && mv /private/tmp/claude-501/s/268018980778/scratchpad/d1910/bin/nome /private/tmp/claude-501/s/268018980778/scratchpad/d1910/bin/cli-new
echo both
