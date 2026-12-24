#!/bin/sh
# Downloads the Go modules. The Fingerprinter's repository is private: it is read
# with a deploy key, given as a file, which can read that repository and nothing else.
#
#   deploy/download-modules.sh path/to/key
set -eu
key=${1:?usage: download-modules.sh path/to/key}
if [ ! -s "$key" ]; then
	echo "No deploy key for the Fingerprinter in $key: see docs/guide/operations.md. A pull request from a fork has none." >&2
	exit 1
fi

umask 077
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# ssh refuses a key others can read, or without its last newline, which a GitHub
# secret loses.
{ cat "$key"; echo; } >"$tmp/key"
# GitHub's own key, from https://api.github.com/meta: nothing else is trusted.
echo "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl" >"$tmp/hosts"

# In the environment of this command only: no configuration is left behind.
export GOPRIVATE=github.com/JoshuaMart/fingerprinter
export GIT_SSH_COMMAND="ssh -i '$tmp/key' -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile='$tmp/hosts'"
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0=url.ssh://git@github.com/JoshuaMart/Fingerprinter.insteadOf
export GIT_CONFIG_VALUE_0=https://github.com/JoshuaMart/fingerprinter
go mod download
