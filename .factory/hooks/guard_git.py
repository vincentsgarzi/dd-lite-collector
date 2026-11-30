#!/usr/bin/env python3
"""PreToolUse hook for Droid's Execute tool.

Blocks git and gh commands that would bypass review: pushing to the default
branch, force pushes, remote branch deletion, merging pull requests, and
skipping git hooks. Exit code 2 blocks the tool call; stderr is the reason
Droid sees. Permission rules in .factory/settings.json cover the common
spellings; this hook also catches `git -C <dir> push`, chained commands, and a
bare `git push` while the default branch is checked out.
"""
import json
import re
import shlex
import subprocess
import sys

PROTECTED_BRANCHES = {"main", "master"}
GIT_OPTS_WITH_VALUE = {"-C", "-c", "--git-dir", "--work-tree", "--namespace"}


def block(reason: str) -> None:
    print(f"Blocked by repository policy (.factory/hooks/guard_git.py): {reason}", file=sys.stderr)
    sys.exit(2)


def segments(command: str):
    for part in re.split(r"&&|\|\||;|\||\n", command):
        try:
            tokens = shlex.split(part)
        except ValueError:
            tokens = part.split()
        while tokens and re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", tokens[0]):
            tokens = tokens[1:]
        if tokens:
            yield tokens


def git_subcommand(tokens):
    """Return (subcommand, args, -C dir) for a git invocation, else None."""
    if not tokens or tokens[0].rsplit("/", 1)[-1] != "git":
        return None
    i, workdir = 1, None
    while i < len(tokens) and tokens[i].startswith("-"):
        if tokens[i] in GIT_OPTS_WITH_VALUE:
            if tokens[i] == "-C" and i + 1 < len(tokens):
                workdir = tokens[i + 1]
            i += 2
        else:
            i += 1
    if i >= len(tokens):
        return None
    return tokens[i], tokens[i + 1:], workdir


def current_branch(cwd):
    try:
        out = subprocess.run(
            ["git", "rev-parse", "--abbrev-ref", "HEAD"],
            cwd=cwd or None, capture_output=True, text=True, timeout=5,
        )
        return out.stdout.strip()
    except (OSError, subprocess.SubprocessError):
        return ""


def check_push(args, cwd):
    for a in args:
        if a in ("-f", "--force", "--mirror", "--delete", "-d") or a.startswith("--force"):
            block("force pushes, mirror pushes, and remote branch deletions are not allowed.")
    positional = [a for a in args if not a.startswith("-")]
    refspecs = positional[1:]
    for ref in refspecs:
        if ref.startswith("+"):
            block("force pushes are not allowed.")
        dest = ref.split(":")[-1]
        if dest.startswith("refs/heads/"):
            dest = dest[len("refs/heads/"):]
        if dest in PROTECTED_BRANCHES or (ref.startswith(":") and dest):
            block("never push to the default branch or delete remote branches; push a fix branch and open a pull request.")
    if not refspecs and current_branch(cwd) in PROTECTED_BRANCHES:
        block("the default branch is checked out; create a fix branch before pushing.")


def main() -> None:
    data = json.load(sys.stdin)
    if data.get("tool_name") != "Execute":
        sys.exit(0)
    command = (data.get("tool_input") or {}).get("command") or ""
    cwd = data.get("cwd")
    for tokens in segments(command):
        if "--no-verify" in tokens and tokens[0].rsplit("/", 1)[-1] == "git":
            block("do not bypass git hooks with --no-verify.")
        if tokens[:3] == ["gh", "pr", "merge"]:
            block("Droid never merges pull requests. A person merges after review and green CI.")
        if tokens[:3] == ["gh", "repo", "delete"]:
            block("deleting repositories is not allowed.")
        sub = git_subcommand(tokens)
        if sub and sub[0] == "push":
            check_push(sub[1], sub[2] or cwd)
    sys.exit(0)


if __name__ == "__main__":
    main()
