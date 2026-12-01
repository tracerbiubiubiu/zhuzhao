#!/usr/bin/env python3
"""Exercise the main-repository wrapper, including its Swagger failure path."""
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent
CORE = SCRIPTS.parent
CORE_REPO = 'tracerbiubiubiu/zhuzhao'
CORE_URL = 'https://github.com/' + CORE_REPO + '.git'
OTHER_REPO = 'fixture/another-project'
OTHER_URL = 'https://github.com/' + OTHER_REPO + '.git'
ZERO = '0' * 40
MAIN = 'refs/heads/main'
TOPIC = 'refs/heads/feature/policy'


class WrapperTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='zz-commit-window-')
        self.addCleanup(self.tmp.cleanup)
        self.repo = Path(self.tmp.name)
        self.env = {k: v for k, v in os.environ.items()
                    if not k.startswith(('GIT_', 'GITHUB_', 'MAKE')) and k != 'RANGE'}
        self.env.update(GIT_AUTHOR_NAME='Fixture', GIT_COMMITTER_NAME='Fixture',
                        GIT_AUTHOR_EMAIL='fixture@example.invalid',
                        GIT_COMMITTER_EMAIL='fixture@example.invalid',
                        GIT_AUTHOR_DATE='2026-10-30T00:00:00Z',
                        GIT_COMMITTER_DATE='2026-10-30T00:00:00Z',
                        GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
                        GIT_ALLOW_PROTOCOL='file')
        self.git('init', '-q', '-b', 'main')
        self.base = self.commit('docs: 初始化', '正文')
        self.legacy = self.commit('legacy invalid subject', '旧历史')
        control = self.repo / 'control'
        control.mkdir()
        for name in ('commit-lint.sh', 'commit-policy.py', 'check-fix-body.awk'):
            shutil.copy2(SCRIPTS / name, control / name)
        (control / 'commit-policy-baseline').write_text(self.legacy + '\n')
        self.script = control / 'commit-lint.sh'

    def git(self, *args):
        return subprocess.check_output(
            ['git', '-c', 'core.hooksPath=/dev/null', '-c', 'commit.gpgSign=false', *args],
            cwd=self.repo, env=self.env, text=True, stderr=subprocess.STDOUT).strip()

    def commit(self, subject, body, path='fixture.txt'):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(target.read_text() + 'next\n' if target.exists() else 'first\n')
        message = self.repo / 'message.txt'
        message.write_text(subject + '\n\n' + body + '\n')
        self.git('add', '--', path)
        self.git('commit', '-q', '-F', str(message), '--', path)
        return self.git('rev-parse', 'HEAD')

    def lint(self, *args, env=None, cwd=None):
        return subprocess.run(['sh', str(self.script), *args], cwd=cwd or self.repo,
                              env=env or self.env, text=True, capture_output=True)

    def published_main(self, side_path="published-side.txt"):
        """Use real Git objects and proxy only read-only ref queries to a bare fixture."""
        self.git('switch', '-q', '-c', 'published-side')
        self.published_side = self.commit('docs: 已发布旁支', '正文', side_path)
        self.git('switch', '-q', 'main')
        self.commit('docs: 已发布主线', '正文', 'published-main.txt')
        self.git('merge', '--no-ff', 'published-side', '-m', "Merge branch 'published-side'")
        self.published = self.git('rev-parse', MAIN)
        self.bare = self.repo / 'authority.git'
        self.git('clone', '-q', '--bare', '--no-hardlinks', '.', str(self.bare))
        self.git('--git-dir=' + str(self.bare), 'pack-refs', '--all')
        self.git('switch', '-q', '-c', TOPIC.removeprefix('refs/heads/'))
        self.git('remote', 'add', 'origin', CORE_URL)
        self.git('update-ref', 'refs/remotes/origin/main', self.legacy)
        scripts = self.repo / 'scripts'
        shutil.copytree(self.script.parent, scripts)
        self.script = scripts / self.script.name
        hooks = self.repo / '.githooks'
        hooks.mkdir()
        shutil.copy2(CORE / '.githooks/pre-push', hooks)
        shutil.copy2(CORE / 'Makefile', self.repo)
        binary = self.repo / 'git-bin'
        binary.mkdir()
        adapter = binary / 'git'
        adapter.write_text("""#!/bin/sh
if [ "$1" = ls-remote ] && [ "$2" = --refs ] && [ "$3" = -- ] &&
   { [ "$4" = "$CORE_FIXTURE_URL" ] || [ "$4" = origin ] || [ "$4" = publication ]; }; then
    shift 4
    exec "$REAL_FIXTURE_GIT" ls-remote --refs "$CORE_FIXTURE_BARE" "$@"
fi
exec "$REAL_FIXTURE_GIT" "$@"
""")
        adapter.chmod(0o755)
        self.env.update(CORE_FIXTURE_URL=CORE_URL, CORE_FIXTURE_BARE=str(self.bare),
                        REAL_FIXTURE_GIT=shutil.which('git'),
                        PATH=str(binary) + os.pathsep + self.env['PATH'])

    def entry(self, mode, after, ref=TOPIC, before=ZERO, **kwargs):
        env = dict(self.env)
        stdin = None
        policy = ['python3', str(self.script.with_name('commit-policy.py'))]
        if mode == 'make':
            cmd = ['make', 'commit-lint']
        elif mode == 'pending':
            cmd = [*policy, 'pending']
        elif mode == 'pre-push':
            cmd = [str(self.repo / '.githooks/pre-push'),
                   kwargs.get('remote', 'origin'), kwargs.get('url', CORE_URL)]
            local_ref = '(delete)' if after == ZERO else MAIN
            stdin = f'{local_ref} {after} {ref} {before}\n' + kwargs.get('extra', '')
        else:
            event = self.repo / 'event.json'
            payload = dict(before=before, after=after, ref=ref,
                           created=before == ZERO, deleted=after == ZERO, forced=False,
                           repository={'full_name': CORE_REPO, 'id': 123})
            payload.update(kwargs.get('payload', {}))
            event.write_text(json.dumps(payload))
            env.update(GITHUB_ACTIONS='true', GITHUB_EVENT_NAME='push',
                       GITHUB_EVENT_PATH=str(event), GITHUB_REPOSITORY=CORE_REPO,
                       GITHUB_REPOSITORY_ID='123', GITHUB_SERVER_URL='https://github.com',
                       GITHUB_REF=ref if after != ZERO else MAIN,
                       GITHUB_SHA=after if after != ZERO else before)
            env.update(kwargs.get('context', {}))
            cmd = [*policy, 'ci', '--fetch-missing']
            if kwargs.get('legacy'):
                event.write_text(json.dumps(dict(before=before, after=after)))
                env = dict(self.env)
                cmd.extend(['--event-name', 'push', '--event-file', str(event)])
        trace = self.repo / 'git-trace'
        trace.unlink(missing_ok=True)
        env['GIT_TRACE'] = str(trace)
        result = subprocess.run(cmd, cwd=self.repo, env=env, input=stdin,
                                text=True, capture_output=True)
        self.trace = trace.read_text() if trace.exists() else ''
        checked = set(re.findall(r"--format=%B'? ([0-9a-f]{40})\b", self.trace))
        if os.environ.get('COMMIT_WINDOW_EVIDENCE'):
            queries = self.trace.count('built-in: git ls-remote ')
            print(f'\n{mode} exit={result.returncode} checked={sorted(checked)} '
                  f'remote_queries={queries}\n{result.stdout}{result.stderr}', flush=True)
        return result, checked

    def test_ci_non_core_existing_update_uses_old_oid_without_query(self):
        self.git('remote', 'add', 'origin', OTHER_URL)
        before = self.commit('old invalid title on an existing branch', '正文')
        after = self.commit('docs: 合规的非 Core 更新', '正文')
        checked = self.assert_entry(
            'ci', after, 0, '1 commits checked', before=before,
            payload={'repository': {'full_name': OTHER_REPO, 'id': 456}},
            context={'GITHUB_REPOSITORY': OTHER_REPO, 'GITHUB_REPOSITORY_ID': '456'})
        self.assertEqual(checked, {after})
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        self.assertNotIn('built-in: git remote get-url ', self.trace)

    def test_ci_non_core_first_push_audits_all_post_baseline_commits(self):
        self.git('remote', 'add', 'origin', OTHER_URL)
        payload = {'repository': {'full_name': OTHER_REPO, 'id': 456}}
        context = {'GITHUB_REPOSITORY': OTHER_REPO, 'GITHUB_REPOSITORY_ID': '456'}
        first = self.commit('docs: 非 Core 首推第一笔', '正文')
        second = self.commit('docs: 非 Core 首推第二笔', '正文')
        checked = self.assert_entry('ci', second, 0, '2 commits checked',
                                    payload=payload, context=context)
        self.assertEqual(checked, {first, second})
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        bad = self.commit('bad new non-Core title', '正文')
        checked = self.assert_entry('ci', bad, 1, bad[:12], payload=payload, context=context)
        self.assertEqual(checked, {first, second, bad})
        self.assertNotIn('built-in: git ls-remote ', self.trace)

    def test_ci_legacy_push_payload_uses_before_and_after_alone(self):
        self.git('remote', 'add', 'origin', CORE_URL)
        before = self.commit('legacy CI old invalid title', '正文')
        after = self.commit('docs: 原 CI 调用格式', '正文')
        self.assertEqual(self.assert_entry('ci', after, 0, '1 commits checked',
                                          before=before, legacy=True), {after})
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        self.assertEqual(self.assert_entry('ci', ZERO, 0, '0 commits checked',
                                          before=after, legacy=True), set())
        self.assertNotIn('built-in: git ls-remote ', self.trace)

    def test_pending_core_tracking_is_a_local_window_without_query(self):
        self.git('remote', 'add', 'origin', CORE_URL)
        self.git('switch', '-qc', 'feature/tracked')
        before = self.commit('old invalid title on a tracked branch', '正文')
        self.git('update-ref', 'refs/remotes/origin/feature/tracked', before)
        after = self.commit('docs: 合规的已跟踪分支更新', '正文')
        self.assertEqual(self.assert_entry('pending', after, 0, '1 commits checked'), {after})
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        self.assertNotIn('built-in: git remote get-url ', self.trace)
        self.assertNotIn('built-in: git fetch ', self.trace)

    def test_first_push_uses_same_published_main_window_at_all_entries(self):
        self.published_main()
        added = {self.commit('docs: 新分支第一笔', '正文'),
                 self.commit('docs: 新分支第二笔', '正文')}
        after = self.git('rev-parse', 'HEAD')
        # Neither the local main nor its stale tracking ref describes publication.
        self.git('update-ref', MAIN, after)
        if os.environ.get('COMMIT_WINDOW_EVIDENCE'):
            print(f'\nbaseline={self.legacy} published-main={self.published}'
                  f' expected={sorted(added)}', flush=True)
        for mode in ('make', 'pre-push', 'ci'):
            with self.subTest(entry=mode):
                result, checked = self.entry(mode, after)
                output = result.stdout + result.stderr
                self.assertEqual(result.returncode, 0, output)
                self.assertIn(self.published, output)
                self.assertEqual(checked, added)
                self.assertEqual(self.trace.count('built-in: git ls-remote --refs '), 1)
                self.assertNotIn('built-in: git fetch ', self.trace)

    def assert_entry(self, mode, after, code, contains, **kwargs):
        result, checked = self.entry(mode, after, **kwargs)
        output = result.stdout + result.stderr
        self.assertEqual(result.returncode, code, output)
        self.assertIn(contains, output)
        return checked

    def reject_new_commits(self, after, failed, rule):
        for mode in ('make', 'pre-push', 'ci'):
            with self.subTest(entry=mode, failed=failed):
                checked = self.assert_entry(mode, after, 2 if mode == 'make' else 1, rule)
                self.assertIn(failed, checked)
                self.assertNotIn(self.published, checked)

    def test_rejects_bad_new_title_body_and_merged_side_ancestor(self):
        self.published_main()
        bad = self.commit('new invalid title', '正文')
        self.reject_new_commits(bad, bad, '[1]')
        self.git('reset', '--hard', self.published)
        empty = self.commit('docs: 缺正文', '')
        self.reject_new_commits(empty, empty, '[5]')
        self.git('reset', '--hard', self.published)
        self.git('switch', '-q', '-c', 'unpublished-side', self.legacy)
        bad_side = self.commit('unpublished invalid title', '正文', 'unpublished.txt')
        self.git('switch', '-q', TOPIC.removeprefix('refs/heads/'))
        self.git('merge', '--no-ff', 'unpublished-side', '-m', 'chore: 合并旁支\n\n正文')
        self.reject_new_commits(self.git('rev-parse', 'HEAD'), bad_side, '[1]')

    def test_pending_tracking_and_receiving_windows_stay_independent(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        tracking = 'refs/remotes/origin/' + TOPIC.removeprefix('refs/heads/')
        self.git('update-ref', tracking, self.published)
        self.assertEqual(self.assert_entry('make', after, 0, '1 commits all pass'), {after})
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        # Stale local tracking does not affect the windows supplied by receipt.
        for mode in ('pre-push', 'ci'):
            checked = self.assert_entry(mode, after, 1, self.published[:12], before=self.legacy)
            self.assertIn(self.published, checked)
            self.assertNotIn('built-in: git ls-remote ', self.trace)

    def test_pending_untracked_existing_core_target_keeps_baseline_window(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        # The advertised old OID would hide the bad merge if used as an exclusion.
        self.git('--git-dir=' + str(self.bare), 'update-ref', TOPIC, self.published)
        checked = self.assert_entry('make', after, 2, 'Merge branch')
        self.assertIn(self.published, checked)
        self.assertIn(after, checked)
        self.assertEqual(self.trace.count('built-in: git ls-remote --refs '), 1)
        self.assertNotIn('built-in: git fetch ', self.trace)

    def test_pending_uses_configured_single_branch_refspec(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        bare = '--git-dir=' + str(self.bare)
        self.git(bare, 'update-ref', TOPIC, self.legacy)
        self.git('config', 'remote.origin.push', 'HEAD:refs/heads/feature/other')
        self.assertEqual(self.assert_entry('make', after, 0, self.published), {after})
        self.git('config', 'remote.origin.push', 'HEAD:' + MAIN)
        self.git(bare, 'update-ref', '-d', MAIN)
        self.assertIn(self.published, self.assert_entry('make', after, 2, 'Merge branch'))
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        self.git('config', '--add', 'remote.origin.push', 'HEAD:refs/heads/feature/other')
        self.assert_entry('make', after, 2, 'Merge branch')
        self.assertNotIn('built-in: git ls-remote --refs ', self.trace)

    def test_verified_direct_and_named_hook_destinations(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        self.assertEqual(self.assert_entry('pre-push', after, 0, self.published,
                                         remote=CORE_URL), {after})
        self.git('remote', 'rename', 'origin', 'publication')
        self.assertEqual(self.assert_entry('pre-push', after, 0, self.published,
                                         remote='publication'), {after})

    def test_other_remote_overrides_and_ambiguous_destinations_get_no_boundary(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        lookalike = CORE_URL + '/other'
        self.git('remote', 'add', 'other', lookalike)
        self.git('config', 'branch.feature/policy.pushRemote', 'other')
        self.assertIn(self.published, self.assert_entry('make', after, 2, 'Merge branch'))
        self.assertIn(self.published, self.assert_entry(
            'pre-push', after, 1, self.published[:12], remote='other', url=lookalike))
        self.assert_entry('pre-push', after, 1, self.published[:12], url=lookalike)
        self.git('config', '--unset', 'branch.feature/policy.pushRemote')
        self.git('config', 'url.' + lookalike + '.pushInsteadOf', CORE_URL)
        self.assert_entry('make', after, 2, 'Merge branch')
        self.assert_entry('pre-push', after, 1, self.published[:12])
        self.git('config', '--unset', 'url.' + lookalike + '.pushInsteadOf')
        self.git('remote', 'set-url', '--add', '--push', 'origin', CORE_URL)
        self.git('remote', 'set-url', '--add', '--push', 'origin', lookalike)
        self.assert_entry('make', after, 2, 'Merge branch')
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        self.assert_entry('pre-push', after, 1, self.published[:12])
        self.assertNotIn('built-in: git ls-remote --refs ', self.trace)

    def test_missing_non_commit_and_unavailable_published_main(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        bare = '--git-dir=' + str(self.bare)
        self.git(bare, 'update-ref', '-d', MAIN)
        self.assert_entry('make', after, 2, 'remote refs/heads/main is missing')
        self.assert_entry('pre-push', after, 2, 'remote refs/heads/main is missing')
        self.assert_entry('ci', after, 2, 'remote refs/heads/main is missing')
        tree = self.git(bare, 'rev-parse', self.published + '^{tree}')
        # A deliberately invalid branch advertisement, with a real object.
        (self.bare / MAIN).write_text(tree + '\n')
        self.assert_entry('pre-push', after, 2, 'has type tree')
        self.assert_entry('ci', after, 2, 'has type tree')
        self.assertNotIn('built-in: git fetch ', self.trace)
        (self.bare / MAIN).unlink()
        unpublished_locally = self.git(bare, 'commit-tree', tree, '-p', self.published,
                                       '-m', 'docs: 仅权威库持有')
        self.git(bare, 'update-ref', MAIN, unpublished_locally)
        self.assert_entry('make', after, 2, 'unusable remote refs/heads/main')
        self.assertNotIn('built-in: git fetch ', self.trace)
        self.assert_entry('pre-push', after, 2, unpublished_locally)
        self.assertNotIn('built-in: git fetch ', self.trace)
        self.assert_entry('ci', after, 2, 'cannot fetch required object ' + unpublished_locally)
        self.assertEqual(self.trace.count('built-in: git fetch --no-tags origin ' +
                                         unpublished_locally), 1)
        self.bare.rename(self.repo / 'offline.git')
        self.assert_entry('pre-push', after, 2, 'Core first push: cannot read Core remote ref snapshot')

    def test_invalid_advertised_main_object_id_fails_before_git_lookup(self):
        policy = runpy.run_path(str(SCRIPTS / 'commit-policy.py'))
        for bad in (ZERO, 'z' * 40, 'f' * 64):
            with self.subTest(oid=bad), self.assertRaisesRegex(
                    policy['PolicyError'], 'invalid remote refs/heads/main'):
                policy['published_main_oid']({MAIN: bad}, 'fixture time', 40, False)

    def test_push_context_validation(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        cases = [
            ({'repository': {'full_name': OTHER_REPO, 'id': 123}}, {}, 'does not identify Core'),
            ({}, {'GITHUB_REPOSITORY': OTHER_REPO}, 'does not identify Core'),
            ({'repository': None}, {}, 'does not identify Core'),
            ({}, {'GITHUB_REPOSITORY': ''}, 'does not identify Core'),
            ({}, {'GITHUB_ACTIONS': ''}, 'does not identify Core'),
            ({}, {'GITHUB_REPOSITORY_ID': '456'}, 'does not identify Core'),
            ({}, {'GITHUB_SERVER_URL': 'https://github.example.invalid'}, 'does not identify Core'),
            ({'ref': 'refs/pull/1/merge'}, {}, 'invalid push destination ref'),
            ({'ref': 'refs/heads/../topic'}, {}, 'invalid push destination ref'),
            ({'ref': None}, {}, 'invalid push destination ref'),
            ({'ref': None}, {'GITHUB_REF': ''}, 'invalid push destination ref'),
            ({'ref': MAIN}, {}, 'inconsistent CI push'),
            ({'before': 'main'}, {}, 'hexadecimal'),
            ({'after': 'a' * 64}, {}, 'does not match repository format'),
            ({'created': False}, {}, 'inconsistent CI push'),
            ({'created': None}, {}, 'inconsistent CI push'),
            ({'before': self.published}, {}, 'inconsistent CI push'),
            ({'deleted': True}, {}, 'inconsistent CI push'),
            ({'forced': 'false'}, {}, 'inconsistent CI push'),
            ({'forced': True}, {}, 'inconsistent CI push'),
            ({'after': ZERO, 'deleted': True}, {}, 'inconsistent CI push'),
            ({}, {'GITHUB_REF': MAIN}, 'does not match runner context'),
            ({}, {'GITHUB_SHA': self.published}, 'does not match runner context'),
        ]
        for payload, context, expected in cases:
            with self.subTest(payload=payload, context=context):
                self.assert_entry('ci', after, 2, expected, payload=payload, context=context)
                self.assertNotIn('built-in: git ls-remote --refs ', self.trace)
                self.assertNotIn('built-in: git fetch ', self.trace)
        self.git('remote', 'set-url', 'origin', CORE_URL + '/other')
        self.assert_entry('ci', after, 2, 'does not identify Core')

    def test_tags_new_main_and_strict_range_still_check_legacy_merge(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        self.git('tag', '-am', 'fixture annotated tag', 'new-tag', after)
        tag = self.git('rev-parse', 'refs/tags/new-tag')
        for mode in ('pre-push', 'ci'):
            for ref, oid in ((MAIN, after), ('refs/tags/new-tag', tag)):
                with self.subTest(entry=mode, ref=ref):
                    context = {'GITHUB_SHA': tag} if mode == 'ci' and oid == tag else {}
                    checked = self.assert_entry(mode, oid, 1, self.published[:12], ref=ref,
                                                context=context)
                    self.assertIn(self.published, checked)
                    self.assertNotIn('built-in: git ls-remote --refs ', self.trace)
        self.assertIn(self.published, self.assert_entry(
            'ci', tag, 1, self.published[:12], ref='refs/tags/new-tag', context={'GITHUB_SHA': after}))
        self.assertIn(self.published, self.assert_entry(
            'ci', after, 1, self.published[:12], ref='refs/notes/fixture'))
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        self.git('--git-dir=' + str(self.bare), 'update-ref', '-d', MAIN)
        self.git('update-ref', MAIN, after)
        self.git('switch', '-q', 'main')
        self.assertIn(self.published, self.assert_entry('make', after, 2, 'Merge branch'))
        self.assertNotIn('built-in: git ls-remote ', self.trace)
        for span in (self.legacy + '..HEAD', self.legacy + '...HEAD', self.legacy):
            result = self.lint(span)
            self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
            self.assertIn('Merge branch', result.stdout)

    def test_ci_pull_request_uses_base_and_can_detect_legacy_merge(self):
        self.published_main()
        after = self.commit('docs: 合法候选', '正文')
        event = self.repo / 'pr.json'
        event.write_text(json.dumps({'pull_request': {
            'base': {'sha': self.legacy}, 'head': {'sha': after}}}))
        env = dict(self.env, GITHUB_EVENT_NAME='pull_request', GITHUB_EVENT_PATH=str(event))
        result = subprocess.run(
            ['python3', str(self.script.with_name('commit-policy.py')), 'ci', '--fetch-missing'],
            cwd=self.repo, env=env, text=True, capture_output=True)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn(self.published[:12], result.stdout)
        self.assertNotIn('Core published', result.stderr)

    def test_old_oid_windows_cover_updates_force_push_and_deletion(self):
        self.published_main()
        first = self.commit('docs: 合法功能', '正文')
        second = self.commit('docs: 合法追加', '正文')
        for mode in ('pre-push', 'ci'):
            self.assertEqual(self.assert_entry(mode, second, 0, '1 commits checked',
                                              before=first), {second})
            self.assertEqual(self.assert_entry(mode, ZERO, 0, '0 commits checked',
                                              before=first), set())
            self.assertNotIn('built-in: git ls-remote --refs ', self.trace)
        self.git('reset', '--hard', self.published)
        bad_force = self.commit('invalid replacement', '正文')
        for mode in ('pre-push', 'ci'):
            self.assertEqual(self.assert_entry(mode, bad_force, 1, '[1]', before=second,
                                              payload={'forced': True}), {bad_force})
        missing = 'a' * 40
        self.assert_entry('pre-push', bad_force, 2, 'missing/non-commit', before=missing)
        self.assertNotIn('built-in: git fetch ', self.trace)
        self.assert_entry('ci', bad_force, 2, 'cannot fetch required object ' + missing,
                          before=missing, payload={'forced': True})
        self.assertEqual(self.trace.count('built-in: git fetch --no-tags origin ' + missing), 1)

    def test_same_batch_main_update_keeps_its_own_audit(self):
        self.published_main()
        bad_main = self.commit('bad main update', '正文')
        after = self.commit('docs: 合法功能', '正文')
        main_update = f'{MAIN} {bad_main} {MAIN} {self.published}\n'
        checked = self.assert_entry('pre-push', after, 1, '[1]', extra=main_update)
        self.assertEqual(checked, {bad_main, after})
        self.assertEqual(self.trace.count('built-in: git ls-remote --refs '), 1)
        mismatched_main = f'{MAIN} {bad_main} {MAIN} {self.legacy}\n'
        self.assert_entry('pre-push', after, 2, 'differs from pre-push old main',
                          extra=mismatched_main)
        # CI sees the new published main after receipt. Its per-ref event must
        # still check the old-to-new main range, independently of the branch.
        shutil.copytree(self.repo / '.git/objects', self.bare / 'objects', dirs_exist_ok=True)
        self.git('--git-dir=' + str(self.bare), 'update-ref', MAIN, bad_main)
        self.assertEqual(self.assert_entry('ci', after, 0, bad_main), {after})
        self.assertEqual(self.assert_entry('ci', bad_main, 1, '[1]', ref=MAIN,
                                          before=self.published), {bad_main})
        self.assertNotIn('built-in: git ls-remote --refs ', self.trace)

    def test_swag_only_checks_selected_commits_including_reverted_api_change(self):
        self.published_main(side_path='internal/model/published.go')
        swag = self.repo / 'git-bin/swag'
        swag.write_text('#!/bin/sh\nexit 23\n')
        swag.chmod(0o755)
        candidate = self.commit('docs: 仅说明更新', '正文')
        self.assertEqual(self.assert_entry('make', candidate, 0, '1 commits all pass'),
                         {candidate})
        api = self.commit('docs: 修改接口夹具', '正文', 'internal/handler/fixture.go')
        self.git('revert', '--no-commit', api)
        self.git('commit', '-qm', 'docs: 撤回接口变更\n\n正文')
        self.assertEqual(self.git('diff', self.published, 'HEAD', '--', 'internal'), '')
        self.assert_entry('make', self.git('rev-parse', 'HEAD'), 2, 'swagger gate: generator failed')

    def test_default_initial_window_exempts_legacy(self):
        self.commit('docs: 更新说明', '正文')
        result = self.lint()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('adoption baseline ancestors excluded', result.stderr)

    def test_explicit_history_remains_strict(self):
        self.commit('docs: 更新说明', '正文')
        result = self.lint(self.base + '..HEAD')
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn('legacy invalid subject', result.stdout)

    def test_initial_window_does_not_guess_twenty(self):
        self.commit('new invalid subject', '正文')
        for index in range(21):
            self.commit('docs: 更新%d' % index, '正文')
        result = self.lint()
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn('new invalid subject', result.stdout)

    def test_swag_failure_is_not_false_green(self):
        self.commit('docs: 更新接口夹具', '正文', 'internal/handler/fixture.go')
        binary = self.repo / 'stub-bin'
        binary.mkdir()
        (binary / 'swag').write_text('#!/bin/sh\nexit 23\n')
        (binary / 'swag').chmod(0o755)
        result = self.lint(self.legacy + '..HEAD', env={
            **self.env, 'PATH': str(binary) + os.pathsep + self.env['PATH']})
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn('swagger gate: generator failed', result.stdout)

    def test_selected_api_change_checks_generated_artifacts(self):
        old = self.commit('docs: 初始化生成物', '正文', 'docs/swagger.json')
        self.commit('docs: 更新接口夹具', '正文', 'internal/model/fixture.go')
        binary = self.repo / 'stub-bin'
        binary.mkdir()
        swag = binary / 'swag'
        swag.write_text('#!/bin/sh\nexit 0\n')
        swag.chmod(0o755)
        env = dict(self.env, PATH=str(binary) + os.pathsep + self.env['PATH'])
        revision = old + '..HEAD'
        fresh = self.lint(revision, env=env)
        self.assertEqual(fresh.returncode, 0, fresh.stdout + fresh.stderr)
        swag.write_text('#!/bin/sh\nprintf "updated" > docs/swagger.json\n')
        stale = self.lint(revision, env=env)
        self.assertEqual(stale.returncode, 1, stale.stdout + stale.stderr)
        self.assertIn('swagger gate: artifacts stale', stale.stdout)

    def test_explicit_empty_range_in_shallow_clone_is_rejected(self):
        clone = self.repo / 'shallow'
        self.git('clone', '-q', '--depth=1', self.repo.as_uri(), str(clone))
        result = self.lint('HEAD..HEAD', cwd=clone)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn('shallow history', result.stderr)


if __name__ == '__main__':
    unittest.main(verbosity=2)
