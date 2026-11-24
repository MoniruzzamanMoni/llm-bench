#!/usr/bin/env bash
# Create (or reset) the gitask demo repository, outside llm-bench:
#
#   ~/llm-bench-demo/repo         the working repo: cd here for the demo
#   ~/llm-bench-demo/origin.git   a local bare repo used as "origin", so a push touches no network
#
# State after it runs (the same facts the git-helper task set uses):
#   branches main, fix/login-timeout (merged into main) and feature/rate-limits (current, no upstream, one commit
#   ahead of main: "WIP: rate limits"); app.py modified and notes.txt untracked.
#
# Usage: examples/apps/demo/git-demo.sh [folder]     (default ~/llm-bench-demo)
set -euo pipefail

DEMO="${1:-$HOME/llm-bench-demo}"
case "$DEMO" in
  "#"* | -*)
    echo "usage: git-demo.sh [folder]   (default ~/llm-bench-demo)" >&2
    echo "Got '$DEMO'. zsh doesn't treat # as a comment in a terminal: put comments on their own line." >&2
    exit 2 ;;
esac
case "$DEMO" in
  /*) ;;
  *) DEMO="$PWD/$DEMO" ;;  # an absolute path, so "origin" resolves from inside the repo
esac
case "$DEMO" in
  "" | "/" | "$HOME" | "$HOME/") echo "git-demo.sh: refusing to use '$DEMO'" >&2; exit 1 ;;
esac
mkdir -p "$DEMO"
rm -rf "$DEMO/repo" "$DEMO/origin.git"

git init -q --bare -b main "$DEMO/origin.git"
git init -q -b main "$DEMO/repo"
cd "$DEMO/repo"
git config user.name "Demo User"
git config user.email "demo@example.com"
git config commit.gpgsign false
git remote add origin "$DEMO/origin.git"

cat > app.py <<'PY'
from login import login


def main():
    user = login("demo", "secret")
    print(f"Hello, {user}!")


if __name__ == "__main__":
    main()
PY
cat > login.py <<'PY'
TIMEOUT_SECONDS = 5


def login(name, password):
    return name
PY
printf '# Demo app\n\nA tiny app for the gitask demo.\n' > README.md
git add . && git commit -q -m "Initial commit"
git push -q -u origin main

git switch -q -c fix/login-timeout
sed -i '' 's/TIMEOUT_SECONDS = 5/TIMEOUT_SECONDS = 30/' login.py
git commit -q -am "Fix login timeout"
git switch -q main
git merge -q --no-ff -m "Merge fix/login-timeout" fix/login-timeout
git push -q origin main

git switch -q -c feature/rate-limits
cat > rate_limits.py <<'PY'
MAX_REQUESTS_PER_MINUTE = 60
PY
git add rate_limits.py && git commit -q -m "WIP: rate limits"

# uncommitted work for the demo
printf '\n# TODO: apply MAX_REQUESTS_PER_MINUTE\n' >> app.py
printf 'Ideas: burst limit, per-user limits\n' > notes.txt

echo "Demo repo ready: $DEMO/repo"
git status --short
git log --oneline -4
