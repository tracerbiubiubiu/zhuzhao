#!/usr/bin/env python3
"""Commit-message policy; Python standard library + Git, no repository mutations.

All new commits, including merges, require Conventional Commit subjects and a
nonempty body. Automatic windows exclude a fixed, tracked adoption baseline;
first Core branch pushes also exclude a verified published main snapshot.
Explicit historical audits stay strict. Only ``ci --fetch-missing`` may fetch
exact required objects from origin.
"""

import argparse
from dataclasses import dataclass
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import subprocess
import sys


SHA = re.compile(r"(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})\Z")
SUBJECT = re.compile(
    r"(?:feat|fix|docs|refactor|test|chore|build|ci|perf)"
    r"(?:\([a-z0-9_-]+\))?: (?P<summary>[^\n]*)\Z")
CORE_REPOSITORY = "tracerbiubiubiu/zhuzhao"
MAIN_REF = "refs/heads/main"
CORE_URL = re.compile(
    r"(?:https://github\.com/|ssh://git@github\.com/|git@github\.com:)"
    + CORE_REPOSITORY + r"(?:\.git)?\Z", re.IGNORECASE | re.ASCII)
BASELINE_FILE = Path(__file__).resolve().with_name("commit-policy-baseline")


class PolicyError(Exception):
    """Configuration, object availability, or Git execution failure."""


@dataclass(frozen=True)
class Update:
    before: str
    after: str
    ref: str = ""

    def is_new_branch(self):
        return (self.ref.startswith("refs/heads/") and self.ref != MAIN_REF
                and is_zero(self.before) and not is_zero(self.after))


def git(*args, input_text=None, optional=False):
    # Keep GIT_INDEX_FILE: pathspec commits deliberately use a temporary index.
    env = dict(os.environ, GIT_NO_REPLACE_OBJECTS="1", GIT_GRAFT_FILE="",
               GIT_NO_LAZY_FETCH="1")
    result = subprocess.run(["git", *args], input=input_text, text=True, env=env,
                            encoding="utf-8", capture_output=True)
    if result.returncode and not optional:
        raise PolicyError("git " + args[0] + " failed: " + result.stderr.strip())
    return result


def validate_sha(value):
    if not isinstance(value, str) or not SHA.fullmatch(value):
        raise PolicyError("expected a full 40/64-digit hexadecimal object ID")
    return value.lower()


def is_zero(value):
    return set(validate_sha(value)) == {"0"}


def commit_oid(value, fetch_missing=False, *, peel=False):
    value = validate_sha(value)
    if is_zero(value):
        raise PolicyError("zero object ID cannot identify a commit")
    command = (("rev-parse", "--verify", "--end-of-options", value + "^{commit}")
               if peel else ("cat-file", "-t", value))
    result = git(*command, optional=True)
    if result.returncode and fetch_missing:
        # Exact validated OID only; never execute an event/ref as shell text.
        if git("fetch", "--no-tags", "origin", value, optional=True).returncode:
            raise PolicyError("cannot fetch required object " + value)
        result = git(*command, optional=True)
    if result.returncode:
        raise PolicyError("missing/non-commit object " + value +
                          "; fetch complete history or that exact object")
    output = result.stdout.strip()
    if peel:
        return validate_sha(output)
    if output != "commit":
        raise PolicyError("non-commit object " + value + " has type " + output)
    return value


def check_message(message):
    """Return existing hard-rule violations; Unicode length is locale-free."""
    lines = message.replace("\r\n", "\n").split("\n")
    subject = lines[0]
    match = SUBJECT.fullmatch(subject)
    reasons = []
    if not match or not match.group("summary").strip():
        reasons.append("[1] subject must be type(scope): nonempty summary")
    if match:
        summary = match.group("summary")
        if len(summary) > 50:
            reasons.append("[2] summary %d chars (limit 50)" % len(summary))
        if summary.endswith((".", "。", "。）")):
            reasons.append("[3] summary ends with a period")
    if len(lines) < 2 or lines[1].strip():
        reasons.append("[4] no blank line between subject and body")
    if not any(line.strip() for line in lines[2:]):
        reasons.append("[5] body empty or whitespace-only")
    return reasons


def baseline_oid(args):
    if getattr(args, "strict", False):
        return None
    value = getattr(args, "baseline", None)
    if value is None:
        path = Path(getattr(args, "baseline_file", BASELINE_FILE))
        try:
            value = path.read_text(encoding="utf-8").strip()
        except OSError as exc:
            raise PolicyError("cannot read adoption baseline: " + str(exc))
    return commit_oid(value, getattr(args, "fetch_missing", False))


def select_commits(update, baseline, published_main, fetch_missing=False):
    if is_zero(update.after):
        return []
    peel = not update.ref.startswith("refs/heads/")
    after = commit_oid(update.after, fetch_missing, peel=peel)
    exclusions = []
    if not is_zero(update.before):
        exclusions.append(commit_oid(update.before, fetch_missing, peel=peel))
    if baseline:
        exclusions.append(baseline)
    if published_main and update.is_new_branch():
        exclusions.append(published_main)
    command = ["rev-list", "--reverse", after]
    if exclusions:
        command.extend(["--not", *exclusions])
    return git(*command, "--").stdout.splitlines()


def config(key):
    result = git("config", "--get-all", key, optional=True)
    if result.returncode not in (0, 1):
        raise PolicyError("cannot read Git configuration for " + key)
    return result.stdout.splitlines()


def core_url(url):
    return bool(CORE_URL.fullmatch(url))


def remote_urls(remote, *options):
    result = git("remote", "get-url", *options, "--all", "--", remote, optional=True)
    return result.stdout.splitlines() if result.returncode == 0 else []


def core_remote(remote, push=False):
    # These are Git's effective URLs after insteadOf/pushInsteadOf resolution.
    fetch_urls = remote_urls(remote)
    push_urls = remote_urls(remote, "--push") if push else fetch_urls
    return bool(fetch_urls and push_urls and all(map(core_url, fetch_urls + push_urls)))


def hook_authority(remote, url):
    if not remote or not url or not core_url(url):
        return None
    if remote == url:  # Git uses the actual URL as both arguments for a direct push.
        fetch = git("ls-remote", "--get-url", "--", url, optional=True)
        return url if fetch.returncode == 0 and core_url(fetch.stdout.strip()) else None
    if core_remote(remote, push=True) and url in remote_urls(remote, "--push"):
        return remote
    return None


def remote_snapshot(remote, *refs):
    result = git("ls-remote", "--refs", "--", remote, *refs, optional=True)
    observed = datetime.now(timezone.utc).isoformat(timespec="seconds")
    if result.returncode:
        raise PolicyError("cannot read Core remote ref snapshot for " + ", ".join(refs))
    snapshot = {}
    for line in result.stdout.splitlines():
        oid, sep, ref = line.partition("\t")
        if not sep:
            raise PolicyError("invalid Core remote ref advertisement")
        # ls-remote also matches refname tails. Only exact names are authoritative.
        if ref in refs:
            if ref in snapshot:
                raise PolicyError("duplicate Core remote ref advertisement for " + ref)
            snapshot[ref] = oid
    return snapshot, observed


def published_main_oid(snapshot, observed, width, fetch_missing, main_update=None):
    if MAIN_REF not in snapshot:
        raise PolicyError("Core first push: remote refs/heads/main is missing")
    try:
        oid = validate_sha(snapshot[MAIN_REF])
        if len(oid) != width:
            raise PolicyError("object ID length does not match repository format")
        if is_zero(oid):
            raise PolicyError("zero object ID")
    except PolicyError as exc:
        raise PolicyError("Core first push: invalid remote refs/heads/main: " + str(exc)) from exc
    if main_update is not None and main_update.before != oid:
        raise PolicyError("Core first push: remote main differs from pre-push old main; retry")
    # Unlike a pushed tag, a branch boundary must name a commit directly.
    try:
        commit_oid(oid, fetch_missing)
    except PolicyError as exc:
        raise PolicyError("Core first push: unusable remote refs/heads/main: " + str(exc)) from exc
    print("[INFO] Core published refs/heads/main at " + observed + ": " + oid,
          file=sys.stderr, flush=True)
    return oid


def checked_update(before, after, width, ref=""):
    before, after = validate_sha(before), validate_sha(after)
    if len(before) != width or len(after) != width:
        raise PolicyError("object ID length does not match repository format")
    return Update(before, after, ref)


def verify_ref(ref):
    if (not isinstance(ref, str) or not ref.startswith("refs/")
            or git("check-ref-format", ref, optional=True).returncode):
        raise PolicyError("invalid push destination ref")
    return ref


def pending_core_target(branch):
    """Resolve a single-branch target only for the Core first-push check."""
    short = branch.removeprefix("refs/heads/")
    upstream = config("branch." + short + ".remote")
    candidates = config("branch." + short + ".pushRemote") or config("remote.pushDefault") or upstream
    if candidates:
        remote = candidates[-1]
    else:
        remotes = git("remote").stdout.splitlines()
        remote = remotes[0] if len(remotes) == 1 else "origin"
    if not core_remote(remote, push=True):
        return None, None

    mode = (config("push.default") or ["simple"])[-1]
    mirror = git("config", "--type=bool", "--get", "remote." + remote + ".mirror",
                 optional=True)
    if mirror.returncode not in (0, 1) or mirror.stdout.strip() == "true":
        return None, None
    refspecs = config("remote." + remote + ".push")
    if refspecs:
        if len(refspecs) == 1:
            source, _, target = refspecs[0].removeprefix("+").partition(":")
            if source in ("HEAD", branch) and target.startswith("refs/heads/") and "*" not in target:
                return remote, verify_ref(target)
        return None, None
    merges = config("branch." + short + ".merge")
    same_remote = not upstream or upstream[-1] == remote
    if mode == "upstream":
        if same_remote and len(merges) == 1 and merges[0].startswith("refs/heads/"):
            return remote, verify_ref(merges[0])
    elif mode == "current" or (mode == "simple" and
                               (not same_remote or not merges or merges == [branch])):
        return remote, branch
    return None, None


def tracking_oid(remote, ref):
    tracking = "refs/remotes/" + remote + "/" + ref.removeprefix("refs/heads/")
    old = git("rev-parse", "--verify", "--end-of-options", tracking, optional=True)
    return old.stdout.strip() if old.returncode == 0 else None


def pending_window(width):
    after = git("rev-parse", "--verify", "HEAD").stdout.strip()
    head = git("symbolic-ref", "--quiet", "HEAD", optional=True)
    if head.returncode or not head.stdout.startswith("refs/heads/"):
        return checked_update("0" * width, after, width), None

    branch = head.stdout.strip()
    # Preserve the established offline window before interpreting any push config.
    old = tracking_oid("origin", branch)
    update = checked_update(old or "0" * width, after, width, branch)
    if old is not None:
        return update, None

    remote, ref = pending_core_target(branch)
    if ref is None or ref == MAIN_REF:
        return update, None
    if (remote, ref) != ("origin", branch) and tracking_oid(remote, ref) is not None:
        return update, None
    snapshot, observed = remote_snapshot(remote, ref, MAIN_REF)
    if ref in snapshot:
        # The remote ref only establishes that this is not a first push.
        return update, None
    first_push = Update(update.before, update.after, ref)
    return first_push, published_main_oid(snapshot, observed, width, False)


def pre_push_updates(width):
    updates = []
    seen = set()
    for line in sys.stdin:
        fields = line.split()
        if len(fields) != 4:
            raise PolicyError("malformed pre-push input; expected four fields")
        local_ref, after, ref, before = fields
        update = checked_update(before, after, width, verify_ref(ref))
        if (ref in seen or (local_ref == "(delete)") != is_zero(update.after)
                or (is_zero(update.before) and is_zero(update.after))):
            raise PolicyError("inconsistent pre-push ref update")
        seen.add(ref)
        updates.append(update)
    return updates


def ci_repository(event):
    repository = event.get("repository")
    return repository if isinstance(repository, dict) else {}


def is_core_repository(name):
    return isinstance(name, str) and name.lower() == CORE_REPOSITORY


def claims_core_first_push(event):
    # Classify claims before validating them, so a partial or contradictory
    # Core first-push payload cannot silently bypass the strict route.
    if not (is_core_repository(ci_repository(event).get("full_name"))
            or is_core_repository(os.environ.get("GITHUB_REPOSITORY"))):
        return False
    before = event.get("before")
    zero_before = isinstance(before, str) and bool(before) and not before.strip("0")
    if event.get("created") is not True and not zero_before:
        return False
    refs = [ref for ref in (event.get("ref"), os.environ.get("GITHUB_REF")) if ref]
    # Main and non-branch refs keep the general before/after window. A
    # competing ordinary branch claim, or missing evidence, is checked below.
    return not refs or any(
        not isinstance(ref, str) or not ref.startswith("refs/")
        or (ref.startswith("refs/heads/") and ref != MAIN_REF)
        for ref in refs
    )


def validate_core_first_push(event, args, width):
    context = os.environ
    repository = ci_repository(event)
    repo_id = repository.get("id")
    if (context.get("GITHUB_ACTIONS") != "true"
            or context.get("GITHUB_EVENT_NAME") != "push"
            or not context.get("GITHUB_EVENT_PATH")
            or context.get("GITHUB_SERVER_URL") != "https://github.com"
            or not is_core_repository(context.get("GITHUB_REPOSITORY"))
            or not is_core_repository(repository.get("full_name"))
            or type(repo_id) is not int or repo_id <= 0
            or context.get("GITHUB_REPOSITORY_ID") != str(repo_id)
            or not core_remote("origin")):
        raise PolicyError("CI push repository, runner context, or origin does not identify Core")
    if Path(args.event_file).resolve() != Path(context["GITHUB_EVENT_PATH"]).resolve():
        raise PolicyError("CI event does not match runner context")

    ref = verify_ref(event.get("ref"))
    if not ref.startswith("refs/heads/"):
        raise PolicyError("invalid push destination ref for Core first push")
    update = checked_update(event["before"], event["after"], width, ref)
    if (not update.is_new_branch() or event.get("created") is not True
            or event.get("deleted") is not False or event.get("forced") is not False):
        raise PolicyError("inconsistent CI push before/after, destination or created/deleted/forced fields")
    if (context.get("GITHUB_REF") != ref
            or validate_sha(context.get("GITHUB_SHA")) != update.after):
        raise PolicyError("CI push ref or object ID does not match runner context")
    return update


def get_ci_updates(args, width):
    if not args.event_file:
        raise PolicyError("CI event file is required")
    event = json.loads(Path(args.event_file).read_text(encoding="utf-8"))
    if not isinstance(event, dict):
        raise PolicyError("CI event must be a JSON object")
    if args.event_name == "push":
        if claims_core_first_push(event):
            return [validate_core_first_push(event, args, width)], "origin"
        return [checked_update(event["before"], event["after"], width)], None
    if args.event_name == "pull_request":
        pr = event["pull_request"]
        before, after = pr["base"]["sha"], pr["head"]["sha"]
        update = checked_update(before, after, width)
        if is_zero(update.before) or is_zero(update.after):
            raise PolicyError("zero object ID in CI pull request")
        return [update], None
    raise PolicyError("unsupported CI event: " + str(args.event_name))


def check_commits(commits):
    failures = 0
    for oid in commits:
        message = git("show", "-s", "--format=%B", oid).stdout
        reasons = check_message(message)
        if reasons:
            failures += 1
            print("[FAIL] " + oid[:12] + ": " + "; ".join(reasons))
    count = len(commits)
    if failures:
        print("[FAIL] commit-policy: %d/%d commits violate rules 1-5" %
              (failures, count))
        return 1
    print("[OK] commit-policy: %d commits checked (empty window is valid)" % count)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="mode", required=True)
    message_parser = sub.add_parser("message", help="check proposed commit file")
    message_parser.add_argument("file", help="message path, or - for standard input")
    message_parser.add_argument("--raw", action="store_true",
                                help="stored Git message: do not strip editor comments")
    explicit = sub.add_parser("explicit", help="list a user-specified strict Git range")
    explicit.add_argument("revision")
    for mode in ("range", "pending", "pre-push", "ci"):
        p = sub.add_parser(mode)
        if mode == "range":
            baseline = p.add_mutually_exclusive_group()
            baseline.add_argument("--baseline")
            baseline.add_argument("--baseline-file", default=str(BASELINE_FILE))
            p.add_argument("--before", required=True)
            p.add_argument("--after", required=True)
            baseline.add_argument("--strict", action="store_true")
        elif mode == "pending":
            p.add_argument("--list", action="store_true", help="print only selected OIDs on stdout")
        elif mode == "pre-push":
            p.add_argument("remote", nargs="?")
            p.add_argument("url", nargs="?")
        elif mode == "ci":
            p.add_argument("--event-file", default=os.environ.get("GITHUB_EVENT_PATH"))
            p.add_argument("--event-name", default=os.environ.get("GITHUB_EVENT_NAME"))
            p.add_argument("--fetch-missing", action="store_true")
    args = parser.parse_args(argv)
    if args.mode == "message":
        raw = (sys.stdin.read() if args.file == "-" else
               Path(args.file).read_text(encoding="utf-8"))
        # Optional editor cleanup is a tool convenience, not a way to replace
        # an invalid original subject with a later non-comment line. Hooks use
        # --raw because Git -F preserves literal Markdown/comment lines; final
        # stored text is independently checked by pre-push and CI.
        cleaned = raw if args.raw else git(
            "stripspace", "--strip-comments", input_text=raw).stdout
        reasons = check_message(cleaned)
        if not args.raw:
            for reason in check_message(raw):
                if reason.startswith(("[1]", "[2]", "[3]")) and reason not in reasons:
                    reasons.append(reason)
        for reason in reasons:
            print("[FAIL] " + reason)
        return int(bool(reasons))

    if git("rev-parse", "--is-shallow-repository").stdout.strip() != "false":
        raise PolicyError("shallow history cannot establish an exact window; fetch --unshallow")
    if args.mode == "explicit":
        revision = args.revision if ".." in args.revision else args.revision + "..HEAD"
        print(git("rev-list", "--reverse", "--end-of-options", revision, "--").stdout, end="")
        return 0

    width = {"sha1": 40, "sha256": 64}.get(git("rev-parse", "--show-object-format").stdout.strip())
    if width is None:
        raise PolicyError("unsupported repository object format")
    fetch_missing = getattr(args, "fetch_missing", False)
    published_main = authority = None
    if args.mode == "range":
        updates = [checked_update(args.before, args.after, width)]
    elif args.mode == "pending":
        update, published_main = pending_window(width)
        updates = [update]
    elif args.mode == "pre-push":
        updates = pre_push_updates(width)
        if any(update.is_new_branch() for update in updates):
            authority = hook_authority(args.remote, args.url)
    else:
        updates, authority = get_ci_updates(args, width)
    if authority:
        try:
            snapshot, observed = remote_snapshot(authority, MAIN_REF)
        except PolicyError as exc:
            raise PolicyError("Core first push: " + str(exc)) from exc
        main_update = next((update for update in updates if update.ref == MAIN_REF), None)
        published_main = published_main_oid(snapshot, observed, width, fetch_missing, main_update)

    baseline = baseline_oid(args)
    stream = sys.stderr if getattr(args, "list", False) else sys.stdout
    if baseline:
        print("[INFO] adoption baseline ancestors excluded: " + baseline, file=stream)
    else:
        print("[INFO] strict historical audit; no baseline exemptions", file=stream)
    commits = list(dict.fromkeys(
        oid for update in updates
        for oid in select_commits(update, baseline, published_main, fetch_missing)))
    if getattr(args, "list", False):
        if commits:
            print(*commits, sep="\n")
        return 0
    return check_commits(commits)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (PolicyError, OSError, UnicodeError, ValueError, KeyError, TypeError) as exc:
        print("[FAIL] commit-policy: " + str(exc), file=sys.stderr)
        sys.exit(2)
