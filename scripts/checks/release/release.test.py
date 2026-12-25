"""Local unit tests of release safety contracts; no Docker/SSH/build required."""
from check_paths import RELEASE_SCRIPTS, REPOSITORY_ROOT, UI_CHECKS, FIXTURES
import importlib.util
import hashlib
import json
import os
from pathlib import Path
import tempfile
import subprocess
import unittest
from types import SimpleNamespace
from unittest.mock import Mock, patch

import release
import release_core as core
import release_remote as remote
import release_local as local
import release_baseline as baseline
import release_ui as ui
import task_plugins
from pricing_equivalence import compare as compare_pricing

spec = importlib.util.spec_from_file_location('release_checks', Path(__file__).with_name('release-checks.py'))
checks = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checks)


def attach_baseline(directory, plan, proof, record, old='old'):
    manifest = {'id': 'generation', 'result': 'passed', 'scope': baseline.SCOPE,
                'production': {'revision': 'baseline-revision', 'web_image': old},
                'files': {'database.sql': 'seed-sha256'}}
    release.save(Path(directory) / 'baseline.json', manifest)
    checksum = core.file_hash(Path(directory) / 'baseline.json')
    plan['baseline'] = 'baseline-revision'
    record.update(validation_contract='baseline-clone-v1', release_id='release-test',
                  container='newapi-upgrade-0123456789ab-web', baseline_generation='generation',
                  baseline_manifest_sha256=checksum)
    proof.update(container=record['container'], clone_owner='release-test', cloned_from_baseline=True,
                 clone_seed_sha256='seed-sha256', baseline_generation='generation', baseline_manifest_sha256=checksum)
    entry = record['checks'][0]
    release.save(Path(directory) / entry['file'], proof)
    entry['sha256'] = core.file_hash(Path(directory) / entry['file'])


class TokenQuotaMigrationTests(unittest.TestCase):
    def test_last_empty_extra_is_restored_after_shell_trimming(self):
        stack = Mock()
        old = 'deleted_at\tdatetime(3)\tYES\tMUL\tNULL\t'
        new = 'allow_user_quota_query\ttinyint(1)\tNO\t\t0\t'
        stack.sql.side_effect = [old.strip(), (old + '\n' + new).strip()]
        before = local.token_quota_columns(stack)
        after = local.token_quota_columns(stack)
        self.assertEqual(before, [old.split('\t')])
        local.verify_token_quota_upgrade(before, after, 'same', 'same')

    def test_only_adds_disabled_permission_to_unchanged_rows(self):
        stack = Mock()
        stack.sql.return_value = '1\t42\t0\n2\t23\t0'
        before = [['id', 'bigint', 'NO', 'PRI', 'NULL', 'auto_increment'],
                  ['remain_quota', 'bigint', 'YES', '', '0', '']]
        column = ['allow_user_quota_query', 'tinyint(1)', 'NO', '', '0', '']
        after = before + [column]
        expected = local.token_quota_expectation(stack, before)
        stack.sql.assert_called_once_with('SELECT *, 0 AS allow_user_quota_query FROM `tokens`')
        self.assertIsNone(local.token_quota_expectation(stack, after))
        local.verify_token_quota_upgrade(before, after, expected, expected)
        for schema in (before, list(reversed(before)) + [column],
                       before + [column[:4] + ['1', '']], before + [column, column]):
            with self.assertRaises(local.ReleaseError):
                local.verify_token_quota_upgrade(before, schema, expected, expected)
        for rows in (['1\t42\t1','2\t23\t0'], ['1\t43\t0','2\t23\t0'], ['1\t42\t0']):
            with self.assertRaises(local.ReleaseError):
                local.verify_token_quota_upgrade(before, after, expected,
                    {'rows': len(rows), 'sha256': local.digest(sorted(rows))})


class ReleaseTests(unittest.TestCase):
    def test_task_pricing_proof_accepts_migrated_baseline_only_with_its_own_evidence(self):
        cases = [{'model': 'm', 'expected': 5}]
        base = {'task_priority_version': 1, 'preview': {'already_applied': True, 'blocked': False},
                'preview_options_unchanged': True, 'restart_idempotent': True, 'actor_restored': True,
                'after_http': {'cases': cases}}
        unmigrated = dict(base, migration_verified=True, http_equivalent=True, before_http={'cases': cases})
        self.assertTrue(core.task_pricing_proof_ok(unmigrated))
        self.assertFalse(core.task_pricing_proof_ok(dict(unmigrated, before_http={'cases': []})))
        migrated = dict(base, migrated_baseline=True, provenance_matches_current=True, repeat_apply_noop=True)
        self.assertTrue(core.task_pricing_proof_ok(migrated))
        # Prices edited after migration, no HTTP matrix or no repeat-apply check: reject.
        for key, value in (('provenance_matches_current', False), ('repeat_apply_noop', None),
                           ('after_http', {'cases': []}), ('restart_idempotent', None)):
            self.assertFalse(core.task_pricing_proof_ok(dict(migrated, **{key: value})), key)
        # A migrated-baseline proof cannot borrow the unmigrated path's flags alone.
        self.assertFalse(core.task_pricing_proof_ok(dict(base, migrated_baseline=True)))

    def test_retain_plans_from_before_always_handoff_are_refused_on_the_server(self):
        with self.assertRaises(core.ReleaseError):
            remote.require_unchanged_worker(Mock(), Path('.'), {'plan': {'mode': 'blue_green', 'worker': 'retain'}})
        for plan in ({'mode': 'blue_green', 'worker': 'handoff'}, {'mode': 'maintenance'}, {'mode': 'components'}):
            remote.require_unchanged_worker(Mock(), Path('.'), {'plan': plan})

    def test_backend_changes_are_blue_green_unless_contract_changes(self):
        for path in ('service/quota.go', 'controller/relay.go', 'model/main.go', 'unknown.cfg', 'Dockerfile'):
            self.assertEqual(core.classify([path])[0], 'blue_green', path)
            self.assertEqual(core.classify([path], True)[0], 'maintenance')
            self.assertEqual(core.classify([path], False, True)[0], 'maintenance')

    def test_known_scopes(self):
        for files, mode in [(['docs/example.md'], 'docs'), (['controller/relay_test.go'], 'validation'),
                            (['scripts/release/release.py'], 'validation'), (['scripts/release.ps1'], 'validation'),
                            (['scripts/checks/release/bluegreen-integration.py'], 'validation'),
                            (['scripts/release/rolling-deploy.py'], 'components'),
                            (['scripts/release/release_core.py', 'scripts/release/release.py'], 'components'),
                            (['web/src/main.tsx'], 'blue_green')]:
            self.assertEqual(core.classify(files)[0], mode, files)
        self.assertEqual(core.domain('plugins/tasks/provider/test.js'), 'application')
        self.assertEqual(core.domain('THIRD-PARTY-LICENSES.md'), 'application')
        for path in ('scripts/checks/release/billing-check.py', 'scripts/checks/ui/bluegreen-stage.cjs'):
            self.assertEqual(core.domain(path), 'tests', path)

    def test_maintenance_keeps_the_full_irreversible_gate_set(self):
        with patch.object(core, 'git', side_effect=['head', 'baseline', 'service/quota.go', '']), \
                patch.object(core, 'contract_at', return_value=None), \
                patch.object(core, 'fingerprints', return_value={'application': 'a', 'deployment': 'd', 'tests': 't'}):
            plan = core.make_plan('.', 'baseline')
        self.assertEqual(plan['mode'], 'maintenance')
        self.assertTrue(plan['build'])
        self.assertTrue({'backup', 'existing_database_upgrade', 'restart_idempotence', 'all_model_pricing',
                         'billing_equivalence', 'api_and_ui', 'backup_chain_restore', 'task_pricing_readiness'}
                        <= set(plan['checks']))
        # Rehearsals of the controller run only when the controller changes.
        self.assertFalse(set(core.SELFTEST_CHECKS) & set(plan['checks']))

    def make_plan(self, *changed, baseline_contract='c1', **kwargs):
        with patch.object(core, 'git', side_effect=['head', 'baseline', '\0'.join(changed), '']), \
                patch.object(core, 'application_contract', return_value='c1'), \
                patch.object(core, 'contract_at', return_value=baseline_contract), \
                patch.object(core, 'fingerprints', return_value={'application': 'a', 'deployment': 'd', 'tests': 't', 'docs': 'x'}):
            return core.make_plan('.', 'baseline', **kwargs)

    def test_blue_green_gates_guard_only_what_rollback_cannot_undo(self):
        backend = self.make_plan('model/usage_refund.go', live_contract='c1')
        self.assertEqual((backend['mode'], backend['worker'], backend['backend_changed']), ('blue_green', 'handoff', True))
        self.assertEqual(set(backend['checks']), {'targeted_tests', *core.CLONE_CHECKS, *core.BILLING_CHECKS})
        self.assertTrue(core.needs_clone(backend) and core.needs_baseline(backend))
        web = self.make_plan('web/src/a.tsx')
        self.assertEqual((web['mode'], web['worker'], web['backend_changed']), ('blue_green', 'handoff', False))
        self.assertEqual(web['checks'], ['targeted_tests'])
        self.assertFalse(core.needs_clone(web) or core.needs_baseline(web))
        for kwargs in ({'baseline_contract': 'c0'}, {'baseline_contract': None}, {'live_contract': 'c0'},
                       {'force_maintenance': True}):
            self.assertEqual(self.make_plan('model/option.go', **kwargs)['mode'], 'maintenance', kwargs)

    def test_controller_and_rehearsal_edits_add_the_self_tests(self):
        for path in ('scripts/release/rolling-deploy.py', 'scripts/checks/ui/bluegreen-probe.cjs',
                     'scripts/checks/release/maintenance-integration.py'):
            plan = self.make_plan('web/src/a.tsx', path)
            self.assertTrue(set(core.SELFTEST_CHECKS) <= set(plan['checks']), path)
            self.assertFalse(core.needs_clone(plan), path)
        tooling = self.make_plan('scripts/release/release.py')
        self.assertEqual((tooling['mode'], tooling['checks']), ('validation', ['targeted_tests']))
        billing = self.make_plan('scripts/checks/release/billing-check.py')
        self.assertEqual(set(billing['checks']), {'targeted_tests', *core.BILLING_CHECKS})
        ui = self.make_plan('scripts/checks/ui/release-ui.cjs')
        self.assertTrue({'api_and_ui', *core.CLONE_CHECKS} <= set(ui['checks']))
        for path in ('scripts/images/release-ui.Dockerfile', 'scripts/release/release_ui.py'):
            plan = self.make_plan('go.mod', path)
            self.assertTrue({'api_and_ui', 'task_pricing_readiness', *core.CLONE_CHECKS} <= set(plan['checks']))
        backup = self.make_plan('go.mod', 'scripts/images/backup-client.Dockerfile')
        self.assertIn('backup_chain_restore', backup['checks'])
        docs = self.make_plan('docs/a.md')
        self.assertEqual((docs['mode'], docs['checks']), ('docs', []))

    def test_handoff_release_checks_new_worker_and_rolls_web_back_on_failure(self):
        deployment = Mock()
        deployment.state = {'phase': 'stable', 'active': 'green', 'worker_image': 'old'}
        manifest = {'plan': {'mode': 'blue_green', 'worker': 'handoff', 'revision': 'new', 'baseline': 'base',
                             'fingerprints': {'application': 'fp-new'}},
                    'candidate_image_id': 'new', 'baseline_state_digest': 'd', 'release_id': 'release-x'}
        with tempfile.TemporaryDirectory() as directory:
            release.save(Path(directory) / 'prepared.json', {'worker_identity': {'id': 'w1', 'image': 'old', 'started': 't',
                                                                                 'fingerprint': 'f'}})
            deployment.inspect.return_value = {'Id': 'w1', 'Image': 'old', 'State': {'Running': True, 'StartedAt': 't'},
                                               'Config': {'Labels': {remote.WORKER_FINGERPRINT_LABEL: 'f'}}}
            with self.assertRaises(core.ReleaseError):
                remote.finish(deployment, Path(directory), manifest)
        self.assertEqual(remote.worker_source_fields(deployment, manifest),
                         {'worker_revision': 'new', 'worker_fingerprint': 'fp-new'})
        # Activation: a failed handoff rolls web back to the previous release.
        deployment = Mock()
        deployment.state = {'phase': 'stable'}
        deployment.handoff_worker.side_effect = remote.rolling.DeployError('new worker failed readiness')
        with patch.object(remote, 'require_unchanged_worker'), patch.object(remote, 'convert_state'), \
                patch.object(remote, 'finish') as finish, patch.object(remote, 'digest', return_value='d'), \
                patch.object(remote, 'file_hash', return_value='m'), tempfile.TemporaryDirectory() as directory:
            release.save(Path(directory) / 'prepared.json', {'manifest_sha256': 'm'})
            with self.assertRaises(core.ReleaseError):
                remote.activate(deployment, Path(directory), manifest)
        deployment.deploy.assert_called_once()
        deployment.rollback.assert_called_once()
        finish.assert_not_called()

    def test_finish_records_worker_source(self):
        deployment = Mock()
        deployment.state = {'release_revision': 'old', 'release_fingerprints': {'application': 'fp-old'}}
        for mode, extra in (('maintenance', {}), ('blue_green', {'worker': 'handoff'})):
            manifest = {'plan': {'mode': mode, 'revision': 'new', 'fingerprints': {'application': 'fp-new'}, **extra}}
            self.assertEqual(remote.worker_source_fields(deployment, manifest),
                             {'worker_revision': 'new', 'worker_fingerprint': 'fp-new'})
        components = {'plan': {'mode': 'components', 'revision': 'new', 'fingerprints': {'application': 'fp-new'}}}
        self.assertEqual(remote.worker_source_fields(deployment, components), {})

    def test_ssh_handshake_failure_is_recognized_only_before_any_command_output(self):
        ssh = [release.SSH, 'host', 'true']
        closed = b'Connection closed by 203.0.113.20 port 22\r\nConnection closed by UNKNOWN port 65535\r\n'
        kex = b'kex_exchange_identification: Connection closed by remote host\nConnection closed by 1.2.3.4 port 22\n'
        banner = b'Connection timed out during banner exchange\nConnection to UNKNOWN port 65535 timed out\n'
        for output in (closed, kex, banner):
            self.assertTrue(release.is_ssh_handshake_failure(ssh, 255, output), output)
        self.assertTrue(release.is_ssh_handshake_failure([release.SCP, 'a', 'host:b'], 255, closed))
        # Anything that may mean the remote command started is never retried.
        for args, code, output in ((ssh, 1, closed), (ssh, 255, b''), (['docker', 'ps'], 255, closed),
                                   (ssh, 255, b'partial output\n' + closed),
                                   (ssh, 255, b'client_loop: send disconnect: Connection reset\n'),
                                   (ssh, 255, b'Connection to 1.2.3.4 closed by remote host.\n')):
            self.assertFalse(release.is_ssh_handshake_failure(args, code, output), output)

    def test_run_retries_ssh_handshake_failures_then_succeeds(self):
        failure = Mock(returncode=255, stdout=b'', stderr=b'Connection closed by 1.2.3.4 port 22\n')
        success = Mock(returncode=0, stdout=b'ok\n', stderr=b'')
        with patch.object(release.subprocess, 'run', side_effect=[failure, failure, success]) as invoke, \
                patch.object(release.time, 'sleep') as pause:
            self.assertEqual(release.run([release.SSH, 'host', 'true']), 'ok')
        self.assertEqual(invoke.call_count, 3)
        self.assertEqual([c.args[0] for c in pause.call_args_list], [3, 6])

    def test_run_gives_up_after_retries_and_never_retries_other_failures(self):
        failure = Mock(returncode=255, stdout=b'', stderr=b'Connection closed by 1.2.3.4 port 22\n')
        with patch.object(release.subprocess, 'run', return_value=failure) as invoke, \
                patch.object(release.time, 'sleep'):
            with self.assertRaises(core.ReleaseError):
                release.run([release.SSH, 'host', 'true'])
        self.assertEqual(invoke.call_count, len(release.SSH_HANDSHAKE_RETRIES) + 1)
        broken = Mock(returncode=255, stdout=b'started\n', stderr=b'client_loop: send disconnect\n')
        with patch.object(release.subprocess, 'run', return_value=broken) as invoke, \
                patch.object(release.time, 'sleep'):
            with self.assertRaises(core.ReleaseError):
                release.run([release.SSH, 'host', 'migrate'])
        self.assertEqual(invoke.call_count, 1)

    def test_run_retries_logged_ssh_using_only_the_new_log_output(self):
        with tempfile.TemporaryDirectory() as folder:
            log = Path(folder) / 'remote.log'
            log.write_bytes(b'earlier job output\n')
            attempts = []

            def fake_run(args, **kwargs):
                attempts.append(args)
                kwargs['stdout'].write(b'Connection closed by 1.2.3.4 port 22\n' if len(attempts) == 1 else b'done\n')
                return Mock(returncode=255 if len(attempts) == 1 else 0)

            with patch.object(release.subprocess, 'run', side_effect=fake_run), patch.object(release.time, 'sleep'):
                self.assertEqual(release.run([release.SSH, 'host', 'job'], log=log), '')
            self.assertEqual(len(attempts), 2)

    def test_read_only_ssh_retries_stalled_and_dropped_connections(self):
        stalled = subprocess.TimeoutExpired('ssh', 30)
        # Authenticated, then dropped: unsafe to repeat for a write, harmless for a read.
        dropped = Mock(returncode=255, stdout=b'', stderr=b'Connection to 1.2.3.4 closed by remote host.\n')
        answer = Mock(returncode=0, stdout=b'{"phase": "stable"}\n', stderr=b'')
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow'})
        with patch.object(release.subprocess, 'run', side_effect=[stalled, dropped, answer]) as invoke, \
                patch.object(release.time, 'sleep') as pause:
            self.assertEqual(item.ssh(['cat', 'state.json'], read_only=True), '{"phase": "stable"}')
        self.assertEqual([c.args[0] for c in pause.call_args_list], list(release.READ_ONLY_RETRIES[:2]))
        for call in invoke.call_args_list:
            self.assertEqual(call.kwargs['stdin'], subprocess.DEVNULL)
            self.assertEqual(call.kwargs['timeout'], 30)
            self.assertIn('ConnectTimeout=15', call.args[0])

    def test_read_only_ssh_resends_the_program_on_every_attempt(self):
        answer = Mock(returncode=0, stdout=b'{}', stderr=b'')
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow'})
        with patch.object(release.subprocess, 'run',
                          side_effect=[subprocess.TimeoutExpired('ssh', 120), answer]) as invoke, \
                patch.object(release.time, 'sleep'):
            item.ssh(['python3', '-'], input_data=b'print({})', read_only=True, timeout=120)
        for call in invoke.call_args_list:
            self.assertEqual(call.kwargs['input'], b'print({})')
            self.assertNotIn('stdin', call.kwargs)

    def test_read_only_ssh_reports_unreachable_only_when_nothing_answered(self):
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow'})
        with patch.object(release.subprocess, 'run', side_effect=subprocess.TimeoutExpired('ssh', 30)) as invoke, \
                patch.object(release.time, 'sleep'):
            with self.assertRaisesRegex(release.Unreachable, 'Cannot reach production'):
                item.ssh(['cat', 'state.json'], read_only=True)
        self.assertEqual(invoke.call_count, len(release.READ_ONLY_RETRIES) + 1)
        # The server answered "no such file": a real result, neither retried nor "unreachable".
        missing = Mock(returncode=1, stdout=b'', stderr=b'cat: state.json: No such file or directory\n')
        with patch.object(release.subprocess, 'run', return_value=missing) as invoke:
            with self.assertRaisesRegex(core.ReleaseError, 'No such file') as caught:
                item.ssh(['cat', 'state.json'], read_only=True)
        self.assertNotIsInstance(caught.exception, release.Unreachable)
        self.assertEqual(invoke.call_count, 1)

    def test_writes_over_ssh_are_never_repeated_after_a_timeout(self):
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow'})
        with patch.object(release.subprocess, 'run', side_effect=subprocess.TimeoutExpired('ssh', 120)) as invoke:
            with self.assertRaises(subprocess.TimeoutExpired):
                item.ssh(['sh', 'rolling-remote.sh', 'release'])
        self.assertEqual(invoke.call_count, 1)

    def test_release_tests_delegate_scopes_to_docker_entry_only(self):
        for changes, scopes in [(['docs/example.md'], []), (['web/src/main.tsx'], ['--web']),
                                (['relaykit/go.mod'], ['--go']),
                                (['model/main.go', 'web/src/main.tsx'], ['--web', '--go'])]:
            with self.subTest(changes=changes), patch.dict(os.environ, NEW_API_BASH='/bin/bash'), \
                    patch.object(checks.Path, 'is_file', return_value=True), \
                    patch.object(checks.subprocess, 'run', return_value=Mock(returncode=0)) as invoke:
                checks.targeted_tests(changes)
                invoke.assert_called_once_with(['/bin/bash', 'scripts/docker-check.sh', 'release-tests', *scopes],
                                               cwd=release.ROOT, timeout=1800)

    def test_docker_release_test_failure_propagates(self):
        with patch.dict(os.environ, NEW_API_BASH='/bin/bash'), \
                patch.object(checks.Path, 'is_file', return_value=True), \
                patch.object(checks.subprocess, 'run', return_value=Mock(returncode=1)):
            with self.assertRaises(core.ReleaseError):
                checks.targeted_tests(['model/main.go'])

    def test_missing_bash_does_not_fall_back_to_host_tests(self):
        with patch.dict(os.environ, NEW_API_BASH='/missing/bash'), \
                patch.object(checks.Path, 'is_file', return_value=False), \
                patch.object(checks.subprocess, 'run') as invoke:
            with self.assertRaises(core.ReleaseError):
                checks.targeted_tests(['model/main.go'])
            invoke.assert_not_called()

    def test_ui_runs_through_docker_and_propagates_failure(self):
        with tempfile.TemporaryDirectory() as folder:
            directory = Path(folder)
            release.save(directory / 'state.json', {'candidate_image_id': 'candidate'})
            for code in (0, 1):
                with patch.object(checks, 'docker_check_command', return_value=['bash', 'scripts/docker-check.sh', 'release-ui']), \
                        patch.object(checks.subprocess, 'run', return_value=Mock(returncode=code)) as invoke:
                    if code:
                        with self.assertRaises(core.ReleaseError):
                            checks.main('api_and_ui', directory)
                    else:
                        checks.main('api_and_ui', directory)
                    invoke.assert_called_once_with(['bash', 'scripts/docker-check.sh', 'release-ui', str(directory)],
                                                   cwd=release.ROOT, timeout=300)

    def test_path_traversal_and_symlink_evidence_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaises(core.ReleaseError):
                core.contained(directory, '../outside.json')

    def test_schema1_cannot_silently_grant_permission(self):
        with self.assertRaises(core.ReleaseError):
            core.validate_evidence({}, {'schema': 1, 'result': 'passed'}, '.', 'a', 'a')

    def test_evidence_checks_content_candidate_and_real_upgrade(self):
        with tempfile.TemporaryDirectory() as directory:
            plan = {'id': 'id', 'checks': ['existing_database_upgrade'], 'fingerprints': {'application': 'a', 'deployment': 'b', 'tests': 'c', 'docs': 'd'}}
            proof = {'result': 'passed', 'candidate_image_id': 'new', 'fingerprints': {'application': 'a', 'deployment': 'b', 'tests': 'c'},
                     'container': 'new-api-dev', 'previous_image_id': 'old', 'previous_version': 'v1', 'candidate_version': 'v2'}
            path = Path(directory) / 'check.json'
            proof['input_fingerprint'] = core.check_binding('existing_database_upgrade', plan)
            release.save(path, proof)
            record = {'schema': 2, 'result': 'passed', 'plan_id': 'id', 'candidate_image_id': 'new',
                      'container': 'new-api-dev', 'checks': [{'name': 'existing_database_upgrade', 'file': 'check.json', 'sha256': core.file_hash(path)}]}
            attach_baseline(directory, plan, proof, record)
            self.assertTrue(core.validate_evidence(plan, record, directory, 'new', 'new'))
            for field, value in [('container', 'empty-db'), ('candidate_image_id', 'other')]:
                with self.assertRaises(core.ReleaseError):
                    core.validate_evidence(plan, dict(record, **{field: value}), directory, 'new', 'new')
            proof.pop('previous_image_id')
            release.save(path, proof)
            record['checks'][0]['sha256'] = core.file_hash(path)
            with self.assertRaises(core.ReleaseError):
                core.validate_evidence(plan, record, directory, 'new', 'new')

    def test_prune_removes_only_this_releases_rehearsal_environment(self):
        with tempfile.TemporaryDirectory() as directory:
            runner = release.Release({})
            runner.directory = Path(directory)
            runner.state = {'validation_target': {'prefix': 'newapi-upgrade-0123456789ab'},
                            'drill_prefixes': ['pricing-drill-abcdef12']}
            (runner.directory / 'pricing-drill-abcdef12-072jx7a7').mkdir()
            (runner.directory / 'gateway-dns-0badc0de-1i8yeccc').mkdir()
            (runner.directory / 'clone').mkdir()
            existing = {
                'container': ['newapi-upgrade-0123456789ab-web', 'pricing-drill-abcdef12-worker',
                              'new-api-dev', 'newapi-check-mysql', 'unrelated'],
                'volume': ['newapi-upgrade-0123456789ab_app-data', 'pricing-drill-abcdef12_mysql-data',
                           'new-api_dev_data', 'newapi-src', 'newapi-gomod'],
                'network': ['newapi-upgrade-0123456789ab_front', 'pricing-drill-abcdef12-front',
                            '1panel-network'],
            }
            removed, commands = [], []

            def fake_list(kind):
                return existing[kind]

            def fake_run(args, **kwargs):
                commands.append(args)
                return ''

            with patch.object(release, 'docker_list', fake_list), patch.object(release, 'run', fake_run):
                runner.prune()
            for args in commands:
                removed += [name for name in args if name.startswith(('newapi-upgrade-0123456789ab',
                                                                       'pricing-drill-abcdef12'))]
            self.assertIn('newapi-upgrade-0123456789ab-web', removed)
            self.assertIn('pricing-drill-abcdef12-worker', removed)
            self.assertIn('newapi-upgrade-0123456789ab_front', removed)
            for keep in ('new-api-dev', 'newapi-check-mysql', 'new-api_dev_data', 'newapi-src',
                         'newapi-gomod', '1panel-network', 'unrelated'):
                self.assertNotIn(keep, removed)
            # Evidence folders for drills are deleted; release records stay.
            self.assertFalse((runner.directory / 'pricing-drill-abcdef12-072jx7a7').exists())
            self.assertFalse((runner.directory / 'gateway-dns-0badc0de-1i8yeccc').exists())
            self.assertTrue((runner.directory / 'clone').exists())
            self.assertTrue(release.read(runner.directory / 'state.json').get('pruned'))

    def test_prune_never_touches_a_named_resource_without_a_release_prefix(self):
        with tempfile.TemporaryDirectory() as directory:
            runner = release.Release({})
            runner.directory = Path(directory)
            runner.state = {'validation_target': {'prefix': 'newapi-upgrade-0123456789ab'}}
            existing = {'container': ['newapi-upgrade-0123456789ab-web', 'newapi-upgrade-other-web'],
                        'volume': [], 'network': []}
            commands = []
            with patch.object(release, 'docker_list', lambda kind: existing[kind]), \
                    patch.object(release, 'run', lambda args, **kwargs: commands.append(args) or ''):
                runner.prune()
            removed = [name for args in commands for name in args if name.startswith('newapi-upgrade-')]
            self.assertEqual(removed, ['newapi-upgrade-0123456789ab-web'])

    def test_failed_prune_never_fails_the_release(self):
        with tempfile.TemporaryDirectory() as directory:
            runner = release.Release({})
            runner.directory = Path(directory)
            runner.state = {'validation_target': {'prefix': 'newapi-upgrade-0123456789ab'}}
            with patch.object(release, 'docker_list', lambda kind: {'container': ['newapi-upgrade-0123456789ab-web'],
                                                                    'volume': [], 'network': []}[kind]), \
                    patch.object(release, 'run', side_effect=release.ReleaseError('daemon busy')):
                runner.prune()
            self.assertFalse(runner.state.get('pruned'))

    def test_completed_stage_is_not_repeated_after_disconnect(self):
        with tempfile.TemporaryDirectory() as directory:
            runner = release.Release({})
            runner.directory = Path(directory)
            runner.state = {'stages': {}}
            action = Mock()
            runner.step('build', action)
            runner.state = release.read(runner.directory / 'state.json')
            runner.step('build', action)
            action.assert_called_once()

    def test_failed_stage_is_never_marked_passed(self):
        with tempfile.TemporaryDirectory() as directory:
            runner = release.Release({})
            runner.directory = Path(directory)
            runner.state = {'stages': {}}
            with self.assertRaises(RuntimeError):
                runner.step('switch', Mock(side_effect=RuntimeError('disconnect')))
            self.assertEqual(release.read(runner.directory / 'state.json')['stages']['switch']['result'], 'failed')

    def test_remote_path_validation(self):
        for path in ('/', '/opt/../etc', '/opt/a;bad'):
            runner = release.Release({'remote_root': path})
            runner.id = 'release-test'
            with self.assertRaises(core.ReleaseError):
                runner.remote_path()

    def test_one_time_state_conversion_backs_up_before_atomic_identity_change(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment = remote.rolling.Deployment(directory)
            deployment.save(phase='stable', active='green', worker_image='old')
            previous = dict(deployment.state)
            remote.convert_state(deployment, 'release-test', 'previous-commit')
            self.assertEqual(json.loads((deployment.directory / 'state-before-schema2.json').read_text()), previous)
            self.assertEqual(deployment.state['schema'], 2)
            self.assertEqual(deployment.state['release_revision'], 'previous-commit')
            self.assertEqual(deployment.state['release_operation'], 'release-test')
            remote.convert_state(deployment, 'release-next')
            self.assertEqual(json.loads((deployment.directory / 'state-before-schema2.json').read_text()), previous)

    def test_interrupted_or_unknown_state_cannot_be_converted(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment = remote.rolling.Deployment(directory)
            deployment.save(phase='migrating')
            with self.assertRaises(core.ReleaseError):
                remote.convert_state(deployment)
            self.assertFalse((deployment.directory / 'state-before-schema2.json').exists())

    def cancelled_release(self, directory, mode='maintenance', prepared_baseline=True):
        """A maintenance attempt of release-x cancelled before migration, as resume leaves it."""
        baseline_state = {'schema': core.SCHEMA, 'phase': 'stable', 'active': 'green', 'previous': 'blue',
                          'worker_image': 'sha256:old', 'contract': 'c1', 'release_revision': 'base',
                          'release_operation': 'release-before', 'last_maintenance': 'maintenance-' + '1' * 32,
                          'maintenance_step': 'restored', 'migration_started': None, 'maintenance_context': None}
        release_dir = Path(directory) / 'release'
        release_dir.mkdir()
        manifest = {'release_id': 'release-x', 'candidate_image_id': 'sha256:new',
                    'baseline_state_digest': core.digest(baseline_state),
                    'plan': {'mode': mode, 'revision': 'new', 'baseline': 'base', 'backup_strategy': 'zfs_snapshot'}}
        release.save(release_dir / 'manifest.json', manifest)
        prepared = {'manifest_sha256': core.file_hash(release_dir / 'manifest.json')}
        if prepared_baseline:
            prepared['baseline_state'] = baseline_state
        release.save(release_dir / 'prepared.json', prepared)
        deployment = remote.rolling.Deployment(directory)
        deployment.save(**baseline_state)
        deployment.save(release_operation='release-x', previous=None, last_maintenance='maintenance-' + '2' * 32)
        deployment.inspect = Mock(return_value={'Image': 'sha256:old'})
        deployment.maintenance = Mock()
        return deployment, release_dir, manifest

    def test_same_id_retries_maintenance_cancelled_before_migration(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment, release_dir, manifest = self.cancelled_release(directory)
            cancelled = dict(deployment.state)
            self.assertTrue(remote.retryable(deployment, release_dir, manifest))
            with patch.object(remote, 'finish') as finish:
                remote.activate(deployment, release_dir, manifest)
            deployment.maintenance.assert_called_once_with(None, 'sha256:new', backup_strategy='zfs_snapshot')
            finish.assert_called_once()
            evidence = list(release_dir.glob('state-before-retry-*.json'))
            self.assertEqual(len(evidence), 1)
            self.assertEqual(json.loads(evidence[0].read_text()), cancelled)
            self.assertEqual(deployment.state['release_operation'], 'release-x')

    def test_same_id_retry_refuses_anything_but_cancellation_before_migration(self):
        cases = {
            'candidate serving after a disconnected cutover': lambda d: setattr(
                d, 'inspect', Mock(side_effect=lambda name: {'Image': 'sha256:new' if name.endswith('worker') else 'sha256:old'})),
            'migration intent recorded': lambda d: d.save(migration_started=True),
            'maintenance context still open': lambda d: d.save(maintenance_context='maintenance-' + '3' * 32),
            'worker changed': lambda d: d.save(worker_image='sha256:other'),
            'contract changed': lambda d: d.save(contract='c2'),
            'cleanup pending': lambda d: d.save(pending_cleanup='blue'),
            'active slot changed': lambda d: d.save(active='blue'),
            'rollback slot changed': lambda d: d.save(previous='green'),
            'another operation': lambda d: d.save(release_operation='release-other'),
        }
        for name, change in cases.items():
            with self.subTest(name), tempfile.TemporaryDirectory() as directory:
                deployment, release_dir, manifest = self.cancelled_release(directory)
                change(deployment)
                self.assertFalse(remote.retryable(deployment, release_dir, manifest))
                with patch.object(remote, 'finish') as finish, self.assertRaises(core.ReleaseError):
                    remote.activate(deployment, release_dir, manifest)
                deployment.maintenance.assert_not_called()
                finish.assert_not_called()
                self.assertEqual(list(release_dir.glob('state-before-retry-*.json')), [])
        with tempfile.TemporaryDirectory() as directory:
            deployment, release_dir, manifest = self.cancelled_release(directory)
            deployment.save(phase='migrating')
            with self.assertRaisesRegex(core.ReleaseError, 'interrupted'):
                remote.activate(deployment, release_dir, manifest)
            deployment.maintenance.assert_not_called()
        for kwargs in ({'mode': 'blue_green'}, {'prepared_baseline': False}):
            with self.subTest(**kwargs), tempfile.TemporaryDirectory() as directory:
                deployment, release_dir, manifest = self.cancelled_release(directory, **kwargs)
                with self.assertRaisesRegex(core.ReleaseError, 'explicit recovery'):
                    remote.activate(deployment, release_dir, manifest)
                deployment.maintenance.assert_not_called()

    def test_drain_budget_defaults_for_plans_without_grace(self):
        self.assertEqual(remote.drain_budget({'drain_seconds': 120}), (120, remote.rolling.MAINTENANCE_GRACE_SECONDS))
        self.assertEqual(remote.drain_budget({}), (120, 10))
        self.assertEqual(remote.drain_budget({'drain_seconds': 90, 'drain_grace_seconds': 5}), (90, 5))
        for plan in ({'drain_grace_seconds': -1}, {'drain_seconds': '120'}, {'drain_grace_seconds': True}):
            with self.assertRaises(core.ReleaseError):
                remote.drain_budget(plan)
        with patch.object(core, 'git', side_effect=['head', 'baseline', 'service/quota.go', '']), \
                patch.object(core, 'contract_at', return_value=None), \
                patch.object(core, 'fingerprints', return_value={'application': 'a', 'deployment': 'd', 'tests': 't'}):
            plan = core.make_plan('.', 'baseline')
        self.assertEqual(remote.drain_budget(plan), (120, 10))

    def test_recovery_to_old_service_is_not_a_successful_release(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment = remote.rolling.Deployment(directory)
            deployment.save(phase='stable', active='green', release_operation='release-test')
            deployment.recover = Mock()
            deployment.inspect = Mock(return_value={'Image': 'old'})
            manifest = {'release_id': 'release-test', 'plan': {'mode': 'maintenance'}, 'candidate_image_id': 'new'}
            with self.assertRaises(core.ReleaseError):
                remote.recover(deployment, Path(directory), manifest)
            self.assertFalse((Path(directory) / 'receipt.json').exists())

    def test_test_changes_do_not_invalidate_database_upgrade_proof(self):
        before = {'fingerprints': {'application': 'a', 'deployment': 'd', 'tests': 't1'}}
        after = {'fingerprints': {'application': 'a', 'deployment': 'd', 'tests': 't2'}}
        self.assertEqual(core.check_binding('existing_database_upgrade', before), core.check_binding('existing_database_upgrade', after))
        self.assertNotEqual(core.check_binding('targeted_tests', before), core.check_binding('targeted_tests', after))

    def test_committing_deleted_entry_does_not_change_build_inputs(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'runtime.go'
            path.write_text('package main')
            with patch.object(core, 'git', return_value='runtime.go\0removed.go'):
                before = core.fingerprints(directory)
            with patch.object(core, 'git', return_value='runtime.go'):
                self.assertEqual(before, core.fingerprints(directory))

    def test_rehearsal_edits_belong_to_test_fingerprint(self):
        for path in ('scripts/checks/release/maintenance-integration.py', 'scripts/checks/ui/release-ui.cjs',
                     'scripts/checks/release/backup-integration.py', 'scripts/checks/release/pricing_equivalence.py'):
            self.assertEqual(core.domain(path), 'tests')

    def test_current_candidate_cannot_masquerade_as_baseline_upgrade(self):
        with tempfile.TemporaryDirectory() as directory:
            plan = {'id': 'id', 'checks': ['existing_database_upgrade'],
                    'fingerprints': {'application': 'a', 'deployment': 'b', 'tests': 'c'}}
            proof = {'result': 'passed', 'candidate_image_id': 'new', 'previous_image_id': 'new',
                     'baseline_image_id': 'old', 'previous_version': 'v2', 'candidate_version': 'v2',
                     'container': 'new-api-dev', 'input_fingerprint': core.check_binding('existing_database_upgrade', plan)}
            path = Path(directory) / 'upgrade.json'
            release.save(path, proof)
            record = {'schema': 2, 'result': 'passed', 'plan_id': 'id', 'container': 'new-api-dev',
                      'candidate_image_id': 'new', 'checks': [{'name': 'existing_database_upgrade',
                          'file': path.name, 'sha256': core.file_hash(path)}]}
            attach_baseline(directory, plan, proof, record)
            with self.assertRaises(core.ReleaseError):
                core.validate_evidence(plan, record, directory, 'new', 'new')


class ContainerLogTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.directory = Path(self.temp.name)
        self.info = {'Id': 'container-id', 'Image': 'old-image',
                     'State': {'Running': False, 'FinishedAt': 'stopped-at'},
                     'HostConfig': {'LogConfig': {'Type': 'json-file'}}}

    def capture(self, argv, **kwargs):
        self.assertEqual(argv, ['docker', 'logs', '--timestamps', 'container-id'])
        kwargs['stdout'].write(b'2026-09-25 stdout\x00\xff\n')
        kwargs['stderr'].write(b'2026-09-25 stderr\r\n')
        return Mock(returncode=0)

    def archive(self):
        with patch.object(local, 'run', return_value=json.dumps([self.info])), \
                patch.object(local.subprocess, 'run', side_effect=self.capture):
            return local.archive_container_logs(self.directory)

    def test_preserves_both_streams_and_rechecks_complete_bytes(self):
        archive = self.archive()
        self.assertEqual(archive['container_id'], 'container-id')
        self.assertEqual(len(archive['files']), 4)
        for name, expected in archive['files'].items():
            self.assertEqual(core.file_hash(self.directory / name), expected)
        with patch.object(local, 'run', return_value=json.dumps([self.info])):
            local.verify_container_logs(self.directory, archive)

    def test_capture_failure_retains_partial_logs(self):
        def fail(argv, **kwargs):
            self.capture(argv, **kwargs)
            return Mock(returncode=1)
        with patch.object(local, 'run', return_value=json.dumps([self.info])), \
                patch.object(local.subprocess, 'run', side_effect=fail):
            with self.assertRaises(core.ReleaseError):
                local.archive_container_logs(self.directory)
        self.assertEqual(len(list(self.directory.glob('*.log'))), 2)

    def test_running_container_cannot_be_archived(self):
        self.info['State']['Running'] = True
        with patch.object(local, 'run', return_value=json.dumps([self.info])), \
                patch.object(local.subprocess, 'run') as capture:
            with self.assertRaises(core.ReleaseError):
                local.archive_container_logs(self.directory)
            capture.assert_not_called()

    def test_modified_archive_blocks_recreation(self):
        archive = self.archive()
        (self.directory / next(iter(archive['files']))).write_bytes(b'tampered')
        with patch.object(local, 'run', return_value=json.dumps([self.info])):
            with self.assertRaises(core.ReleaseError):
                local.verify_container_logs(self.directory, archive)

    def test_replaced_or_restarted_container_invalidates_archive(self):
        archive = self.archive()
        for info in (dict(self.info, Id='replacement'),
                     dict(self.info, State={'Running': False, 'FinishedAt': 'later'})):
            with patch.object(local, 'run', return_value=json.dumps([info])):
                with self.assertRaises(core.ReleaseError):
                    local.verify_container_logs(self.directory, archive)

    def test_backup_gate_checks_actual_archive_bytes(self):
        archive = self.archive()
        for name in ('database.sql', 'data.tar.gz'):
            (self.directory / name).write_bytes(b'backup fixture')
        plan = {'id': 'plan', 'checks': ['backup'],
                'fingerprints': {'application': 'a', 'deployment': 'd', 'tests': 't'}}
        proof = {'result': 'passed', 'candidate_image_id': 'new', 'previous_image_id': 'old-image',
                 'input_fingerprint': core.check_binding('backup', plan), 'container_logs': archive,
                 'files': {n: core.file_hash(self.directory / n) for n in ('database.sql', 'data.tar.gz')} | archive['files']}
        release.save(self.directory / 'backup.json', proof)
        record = {'schema': 2, 'result': 'passed', 'plan_id': 'plan', 'candidate_image_id': 'new',
                  'container': 'new-api-dev', 'checks': [{'name': 'backup', 'file': 'backup.json',
                    'sha256': core.file_hash(self.directory / 'backup.json')}]}
        attach_baseline(self.directory, plan, proof, record, old='old-image')
        self.assertTrue(core.validate_evidence(plan, record, self.directory, 'new', 'new'))
        (self.directory / next(iter(archive['files']))).write_bytes(b'changed')
        with self.assertRaises(core.ReleaseError):
            core.validate_evidence(plan, record, self.directory, 'new', 'new')


class DockerUITests(unittest.TestCase):
    def setUp(self):
        prefix = 'newapi-upgrade-0123456789ab'
        self.state = {'id': 'release-ui-test', 'candidate_image_id': 'candidate', 'baseline_generation': 'base',
                      'plan': {'mode': 'maintenance', 'build': True}, 'baseline_state': {'worker_image': 'old'},
                      'validation_target': {'prefix': prefix, 'owner': 'release-ui-test', 'baseline_generation': 'base',
                                            **{role: prefix + '-' + role for role in ('web', 'worker', 'mysql')}}}
        self.objects = {prefix + '-' + role: {'Name': '/' + prefix + '-' + role, 'State': {'Running': True},
            'Image': 'candidate', 'Config': {'Labels': {'cc.e-flowcode.validation-owner': 'release-ui-test',
                                                       'cc.e-flowcode.validation-stack': prefix},
                                             'Env': ['MYSQL_ROOT_PASSWORD=synthetic']},
            'NetworkSettings': {'Networks': {prefix + '_runtime': {}}}} for role in ('web', 'worker', 'mysql', 'gateway')}

    def test_ui_accepts_owned_candidate_clone_and_keeps_credentials_out_of_argv(self):
        result = ui.validate_target(self.state, self.objects.__getitem__)
        self.assertEqual(result['mysql']['password'], 'synthetic')
        self.assertEqual(result['origin'], 'http://newapi-upgrade-0123456789ab-gateway:3000')

    def test_ui_rejects_foreign_mysql_owner_and_wrong_candidate(self):
        name = self.state['validation_target']['mysql']
        self.objects[name]['Config']['Labels']['cc.e-flowcode.validation-owner'] = 'another-release'
        with self.assertRaises(core.ReleaseError):
            ui.validate_target(self.state, self.objects.__getitem__)
        self.setUp()
        self.objects[self.state['validation_target']['web']]['Image'] = 'wrong'
        with self.assertRaises(core.ReleaseError):
            ui.validate_target(self.state, self.objects.__getitem__)

    def test_ui_expects_candidate_worker_for_built_releases(self):
        worker = self.objects[self.state['validation_target']['worker']]
        self.state['plan'] = {'mode': 'components', 'build': False}
        with self.assertRaises(core.ReleaseError):
            ui.validate_target(self.state, self.objects.__getitem__)
        self.state['plan'] = {'mode': 'blue_green', 'worker': 'handoff', 'build': True}
        ui.validate_target(self.state, self.objects.__getitem__)
        worker['Image'] = 'old'
        with self.assertRaises(core.ReleaseError):
            ui.validate_target(self.state, self.objects.__getitem__)

    def test_ui_rejects_dev_and_wrong_network(self):
        self.state['validation_target']['prefix'] = 'new-api-dev'
        with self.assertRaises(core.ReleaseError):
            ui.validate_target(self.state, self.objects.__getitem__)
        self.setUp()
        self.objects[self.state['validation_target']['mysql']]['NetworkSettings']['Networks'] = {'foreign': {}}
        with self.assertRaises(core.ReleaseError):
            ui.validate_target(self.state, self.objects.__getitem__)


class BaselineTests(unittest.TestCase):
    def test_rehearsals_share_explicit_nonoverlapping_subnet_policy(self):
        responses = ['owned-network', json.dumps([{'IPAM': {'Config': [{'Subnet': '198.19.0.0/28'}]}}])]
        with patch.dict(os.environ, {'NEW_API_VALIDATION_SUBNET_POOL': '198.19.0.0/16'}), patch.object(baseline, 'run', side_effect=responses):
            result = baseline.validation_networks({'runtime': {'internal': True}, 'front': {}, 'external': {'external': True}})
        self.assertEqual(result['runtime']['ipam']['config'][0]['subnet'], '198.19.0.16/28')
        self.assertEqual(result['front']['ipam']['config'][0]['subnet'], '198.19.0.32/28')
        self.assertEqual(result['external'], {'external': True})

    def test_migrated_baseline_requires_and_preserves_price_provenance(self):
        for filename in ('baseline-snapshot.py', 'pricing-snapshot.py'):
            spec = importlib.util.spec_from_file_location('pricing_capture_test', (RELEASE_SCRIPTS / filename))
            module = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(module)
            pricing = {'ModelPricing': '{"version":2,"task_priority_version":1,"models":{}}'}
            with self.assertRaisesRegex(RuntimeError, 'provenance'):
                module.sanitize_migration_provenance(pricing)
            record = {'source_hash': 'source', 'target_hash': 'target', 'original': '{"version":2,"models":{}}',
                      'entries': [{'model': 'm', 'channel_id': 900, 'status': 'ready'}]}
            pricing['ModelPricingTaskMigrationV1'] = json.dumps(record)
            result = module.sanitize_migration_provenance(pricing)
            saved = json.loads(result['ModelPricingTaskMigrationV1'])
            self.assertEqual(saved['original'], record['original'])
            self.assertEqual(saved['source_hash'], 'source')
            self.assertNotIn('channel_id', saved['entries'][0])

    def test_planned_contract_binds_application_and_deployment(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            app = root / 'internal/deployment/lifecycle.go'
            app.parent.mkdir(parents=True)
            app.write_text('const Contract = "v8"\n')
            controller = root / 'scripts/release/rolling-deploy.py'
            controller.parent.mkdir(parents=True)
            controller.write_text('CONTRACT = "v8"\n')
            self.assertEqual(core.application_contract(root), 'v8')
            controller.write_text('CONTRACT = "v7"\n')
            with self.assertRaises(core.ReleaseError):
                core.application_contract(root)

    def test_validation_subnets_skip_overlaps_and_do_not_expand_exhausted_pool(self):
        self.assertEqual(baseline.select_validation_subnets('198.19.0.0/24', ['198.19.0.0/27']),
                         ['198.19.0.32/28', '198.19.0.48/28'])
        with self.assertRaisesRegex(core.ReleaseError, 'exhausted'):
            baseline.select_validation_subnets('198.19.0.0/27', ['198.19.0.0/28'])
        for pool in ('0.0.0.0/0', '8.8.0.0/16'):
            with self.assertRaises(core.ReleaseError):
                baseline.select_validation_subnets(pool, [])

    def test_explicit_subnets_accept_docker_host_network_null_ipam(self):
        with tempfile.TemporaryDirectory() as folder, patch.object(baseline, 'run', side_effect=[
                'host-id', json.dumps([{'IPAM': {'Config': None}}])]):
            stack = baseline.Stack.create(folder, 'newapi-upgrade-0123456789ab', 'old', 'old',
                'v7', 'release-test', subnet_pool='198.19.0.0/24')
            config = release.read(stack.path)
            self.assertTrue(config['networks']['runtime']['internal'])
            self.assertEqual(config['networks']['runtime']['ipam']['config'], [{'subnet': '198.19.0.0/28'}])
            self.assertEqual(config['networks']['front']['ipam']['config'], [{'subnet': '198.19.0.16/28'}])

    def test_seed_empty_mapping_is_a_string_not_an_invalid_hex_literal(self):
        self.assertEqual(baseline.value_sql(''), "''")
        self.assertEqual(baseline.value_sql(None), 'NULL')
        self.assertEqual(baseline.value_sql("'"), 'CONVERT(0x27 USING utf8mb4)')

    def test_task_snapshot_retains_paused_and_dangling_bindings_without_source_ids(self):
        spec = importlib.util.spec_from_file_location('snapshot', (RELEASE_SCRIPTS / 'baseline-snapshot.py'))
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        captured = {'channels': [{'id': 74, 'type': 1, 'status': 2, 'models': 'gpt',
                                  'model_mapping': '{"gpt":"other"}', 'group': 'vip'}],
                    'bindings': [{'channel_id': 900, 'key': 'sora', 'enabled': False}],
                    'control': [{'revision': 4, 'enabled': False}], 'plugins': [], 'sources': []}
        result = module.sanitize_task_pricing(captured)
        self.assertEqual(result['channels'][0]['id'], 1000)
        self.assertEqual(result['bindings'][0]['channel_id'], 1001)
        self.assertEqual(result['channels'][0]['status'], 2)
        self.assertEqual(result['channels'][0]['model_mapping'], '{"gpt":"other"}')
        self.assertEqual(captured['channels'][0]['id'], 74)

    def test_fixed_source_must_match_reviewed_deployed_blob(self):
        import hashlib
        source = b'fixed reviewed source\n'
        checksum = hashlib.sha256(source).hexdigest()
        row = {'key': 'happyhorse', 'version': '1', 'source_hash': checksum, 'api_version': 1}
        snapshot = {'task_pricing': {'schema': 1, 'control': [{}], 'bindings': [row],
                                    'plugins': [], 'sources': [dict(row, actual_source_hash=checksum)]}}
        with patch.object(baseline.subprocess, 'run', return_value=SimpleNamespace(returncode=0, stdout=source)):
            self.assertEqual(baseline.resolve_task_sources(snapshot, 'reviewed')[checksum]['source'], source.decode())
        with patch.object(baseline.subprocess, 'run', return_value=SimpleNamespace(returncode=0, stdout=b'changed')):
            with self.assertRaisesRegex(core.ReleaseError, 'reviewed Git blob'):
                baseline.resolve_task_sources(snapshot, 'reviewed')
        snapshot['task_pricing']['sources'][0]['actual_source_hash'] = 'bad'
        with self.assertRaisesRegex(core.ReleaseError, 'hash mismatch'):
            baseline.resolve_task_sources(snapshot, 'reviewed')

    def test_seed_keeps_complete_task_topology_with_synthetic_credentials(self):
        task = {'channels': [{'id': 1000, 'type': 17, 'status': 2, 'models': 'wan',
                             'model_mapping': '{"wan":"wan-v2"}', 'group': 'vip'}],
                'control': [{'revision': 9, 'enabled': 0, 'factory_enabled': 1, 'disabled_factory': '["alibaba"]'}],
                'plugins': [], 'bindings': [{'channel_id': 1000, 'key': 'alibaba', 'enabled': 0}]}
        seed = baseline.seed_sql({'setup': {'version': 'v7', 'initialized_at': 123}, 'pricing': {},
            'task_pricing': task, 'samples': {key: [] for key in ('users', 'tokens', 'logs', 'tasks')}}, 'hash').decode()
        self.assertEqual(seed.count('INSERT INTO `channels`'), 1)
        self.assertIn('`model_mapping`', seed)
        self.assertIn('INSERT INTO `task_plugin_production_bindings`', seed)
        self.assertIn('INSERT INTO `task_plugin_controls`', seed)
        self.assertIn('local-mock-only'.encode().hex(), seed)
        self.assertNotIn('baseline-sample-channel'.encode().hex(), seed)

    def test_amount_expression_migration_preserves_prices(self):
        expression = 'v1:tier("video", ceil(param("seconds")) * 10000)'
        before = {'ModelPricing': {'version': 1, 'models': {
            'video': {'expression': expression, 'unit_price': 0},
            'inactive': {'expression': 'tier("zero", 0)'}}}, 'GroupRatio': {'vip': 0.125}}
        after = {'ModelPricing': {'version': 2, 'models': {
            'video': {'expression': 'v2:(' + expression[3:] + '\n) / 1000000', 'unit_price': 0},
            'inactive': {'expression': 'v2:(tier("zero", 0)\n) / 1000000'}}}, 'GroupRatio': {'vip': 0.125}}
        proof = compare_pricing(before, after)
        self.assertEqual(len(proof['amount_unit_changes']), 2)
        self.assertEqual(compare_pricing(after, after)['amount_unit_changes'], [])
        for bad in ('v2:0.01', 'v2:(' + expression[3:] + '\n) / 1000',
                    'v2:(' + expression[3:] + '\n) / 1000000 + 1'):
            changed = json.loads(json.dumps(after))
            changed['ModelPricing']['models']['video']['expression'] = bad
            with self.assertRaises(AssertionError):
                compare_pricing(before, changed)

    def test_baseline_rejects_missing_or_invented_initialization_state(self):
        for record in (None, {}, {'version': 'v7', 'initialized_at': 0},
                       {'version': '', 'initialized_at': 123}, {'version': 'v7', 'initialized_at': True}):
            with self.subTest(record=record), self.assertRaises(core.ReleaseError):
                baseline.seed_sql({'setup': record}, 'unused')

    def test_root_user_alone_does_not_satisfy_initialized_readiness(self):
        for response in ({'success': True, 'data': {'status': False, 'root_init': True}},
                         {'success': False, 'data': {'status': True}}, {'success': True, 'data': {}}):
            with self.subTest(response=response), self.assertRaises(core.ReleaseError):
                baseline.require_initialized(response)
        baseline.require_initialized({'success': True, 'data': {'status': True, 'root_init': False}})

    def test_capture_and_cutover_observe_the_same_authorization_inputs(self):
        modules = []
        for name in ('baseline-snapshot', 'pricing-snapshot'):
            spec = importlib.util.spec_from_file_location(name, (RELEASE_SCRIPTS / (name + '.py')))
            module = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(module)
            modules.append(module)
        captured, cutover = set(modules[0].PRICING_KEYS), set(modules[1].KEYS)
        self.assertEqual(captured, cutover)
        self.assertTrue({'UserUsableGroups', 'group_ratio_setting.group_special_usable_group',
                         'AutoGroups', 'DefaultUseAutoGroup'} <= captured)

    def test_rehearsal_identity_uses_existing_authorization_without_mutation(self):
        options = {'GroupRatio': '{"media":1.3}', 'UserUsableGroups': '{}',
                   'group_ratio_setting.group_special_usable_group': '{"vip":{"+:media":"media"}}'}
        original = dict(options)
        self.assertEqual(baseline.rehearsal_user_tier(options, 'media'), 'vip')
        self.assertEqual(options, original)
        options['UserUsableGroups'] = '{"media":"media"}'
        self.assertEqual(baseline.rehearsal_user_tier(options, 'media'), 'default')

    def test_rehearsal_identity_rejects_unauthorized_or_unpriced_groups(self):
        options = {'GroupRatio': '{"media":1.3}', 'UserUsableGroups': '{"media":"media"}',
                   'group_ratio_setting.group_special_usable_group': '{"default":{"-:media":"removed"}}'}
        with self.assertRaises(core.ReleaseError):
            baseline.rehearsal_user_tier(options, 'media')
        with self.assertRaises(core.ReleaseError):
            baseline.rehearsal_user_tier(options, 'missing')
        with self.assertRaises(core.ReleaseError):
            baseline.rehearsal_user_tier({'GroupRatio': options['GroupRatio']}, 'media')

    def test_rehearsal_identity_does_not_choose_ambiguous_aliases(self):
        options = {'GroupRatio': '{"media":1}', 'UserUsableGroups': '{}',
                   'group_ratio_setting.group_special_usable_group': '{"vip":{"+:media":"yes","-:media":"no"}}'}
        with self.assertRaises(core.ReleaseError):
            baseline.rehearsal_user_tier(options, 'media')

    def test_plugin_pricing_equivalence_preserves_every_override(self):
        before = {'billing_setting.task_expressions': {'alias': {'alibaba': 'v2:0.1', 'sora': 'v2:0'}}}
        after = {'ModelPricing': {'version': 2, 'models': {'alias': {'task_expressions': before['billing_setting.task_expressions']['alias']}}}}
        self.assertTrue(compare_pricing(before, after)['prices_and_groups_preserved'])
        for rules in ({'alibaba': 'v2:0.2', 'sora': 'v2:0'}, {'alibaba': 'v2:0.1'}, {}):
            with self.assertRaises(AssertionError):
                compare_pricing(before, {'ModelPricing': {'version': 2, 'models': {'alias': {'task_expressions': rules}}}})

    def test_task_rule_format_equivalence_is_exact(self):
        before = {'ModelPricing': {'version': 2, 'models': {'alias': {'task_expressions': {'sora': 'v2:0.1'}}}}}
        rule = {'version': 1, 'kind': 'amount', 'expression': 'v2:0.1'}
        after = {'ModelPricing': {'version': 2, 'models': {'alias': {'task_expressions': {'sora': rule}}}}}
        self.assertTrue(compare_pricing(before, after)['prices_and_groups_preserved'])
        for changed in ({**rule, 'expression': 'v2:0.2'}, {**rule, 'version': 2}, {**rule, 'unit_price': 0.1}):
            with self.assertRaises(AssertionError):
                compare_pricing(before, {'ModelPricing': {'version': 2, 'models': {'alias': {'task_expressions': {'sora': changed}}}}})
        after['ModelPricing']['task_priority_version'] = 1
        with self.assertRaisesRegex(AssertionError, 'priority'):
            compare_pricing(before, after)

    def test_pricing_equivalence_rejects_changed_authorization_and_routing(self):
        for key, value in {'UserUsableGroups': {'media': 'Media'},
                           'group_ratio_setting.group_special_usable_group': {'vip': {'media': 'Media'}},
                           'AutoGroups': ['media'], 'DefaultUseAutoGroup': True}.items():
            with self.subTest(key=key):
                before = {'ModelPricing': {'models': {}}, key: value}
                self.assertTrue(compare_pricing(before, dict(before))['group_authorization_preserved'])
                with self.assertRaisesRegex(AssertionError, 'authorization/routing'):
                    compare_pricing(before, {'ModelPricing': {'models': {}}})

    def test_compatible_clone_roles_follow_the_build(self):
        roles = baseline.candidate_roles({'mode': 'components', 'build': False}, 'candidate', 'different-old-worker')
        self.assertEqual(roles, {'web': 'candidate', 'worker': 'different-old-worker'})
        for mode in ('blue_green', 'maintenance'):
            roles = baseline.candidate_roles({'mode': mode, 'build': True}, 'candidate', 'old')
            self.assertEqual(set(roles.values()), {'candidate'}, mode)

    def test_seed_keeps_prices_and_replaces_all_identities(self):
        snapshot = {'setup': {'version': 'original-installation-version', 'initialized_at': 1700000042},
            'task_pricing': {'channels': [{'id': 1000, 'type': 1, 'status': 2, 'models': 'sample', 'group': 'default'}],
                'bindings': [], 'plugins': [], 'control': [{'revision': 1, 'enabled': 0,
                    'factory_enabled': 1, 'disabled_factory': '[]'}]},
            'pricing': {'ModelPricing': '{"models":{}}', 'GroupRatio': '{"default":1.3}',
                               'UserUsableGroups': '{"media":"Media"}',
                               'group_ratio_setting.group_special_usable_group': '{"vip":{"+:media":"Media"}}'},
            'samples': {'users': [{'quota': -10, 'used_quota': 13, 'request_count': 2, 'status': 1}],
                        'tokens': [{'remain_quota': 12, 'used_quota': 3, 'status': 1, 'unlimited_quota': 0}],
                        'logs': [{'quota': 9, 'prompt_tokens': 10, 'completion_tokens': 2, 'type': 2}],
                        'tasks': [{'quota': 4, 'status': 'SUCCESS', 'platform': 'suno'}]}}
        text = baseline.seed_sql(snapshot, 'synthetic-bcrypt').decode()
        self.assertIn('INSERT INTO `setups`', text)
        self.assertIn(baseline.value_sql('original-installation-version'), text)
        self.assertIn('1700000042', text)
        self.assertIn(baseline.value_sql(snapshot['pricing']['GroupRatio']), text)
        for key in ('UserUsableGroups', 'group_ratio_setting.group_special_usable_group'):
            self.assertIn(baseline.value_sql(key), text)
            self.assertIn(baseline.value_sql(snapshot['pricing'][key]), text)
        self.assertIn('-10', text)
        self.assertIn(baseline.value_sql('http://upstream:8080'), text)
        self.assertIn(baseline.value_sql('local-sample-100'), text)
        self.assertNotIn('DELETE', text)
        self.assertNotIn('TRUNCATE', text)

    def test_corrupt_frozen_generation_is_rejected(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / 'database.sql'
            path.write_bytes(b'baseline')
            manifest = {'result': 'passed', 'scope': baseline.SCOPE, 'files': {path.name: core.file_hash(path)}}
            baseline.verify_files(folder, manifest)
            path.write_bytes(b'candidate data')
            with self.assertRaises(core.ReleaseError):
                baseline.verify_files(folder, manifest)

    def test_stack_uses_fresh_owned_resources_and_internal_network(self):
        with tempfile.TemporaryDirectory() as folder:
            stack = baseline.Stack.create(folder, 'newapi-upgrade-0123456789ab', 'old-web', 'old-worker', 'v7', 'release-test')
            config = release.read(stack.path)
            self.assertTrue(config['networks']['runtime']['internal'])
            self.assertEqual(config['services']['web']['image'], 'old-web')
            self.assertEqual(config['services']['worker']['image'], 'old-worker')
            self.assertNotIn('front', config['services']['web']['networks'])
            self.assertNotIn('external', str(config['volumes']))
            self.assertNotIn('new-api-dev', json.dumps(config))
            with patch.object(baseline, 'run', return_value=json.dumps([{'Config': {'Labels': {}}}])):
                with self.assertRaises(core.ReleaseError):
                    stack.inspect(stack.spec['web'])

    def test_dev_is_never_accepted_as_clone(self):
        with self.assertRaises(core.ReleaseError):
            baseline.Stack.create('.', 'new-api-dev', 'old', 'old', 'v7', 'release-test')

    def test_baseline_from_other_production_revision_is_rejected(self):
        with tempfile.TemporaryDirectory() as folder:
            plan = {'id': 'plan', 'checks': ['existing_database_upgrade'], 'baseline': 'different'}
            record = {'schema': 2, 'result': 'passed', 'plan_id': 'plan', 'candidate_image_id': 'candidate',
                      'container': 'newapi-upgrade-0123456789ab-web', 'validation_contract': 'baseline-clone-v1',
                      'baseline_generation': 'one'}
            release.save(Path(folder) / 'baseline.json', {'id': 'one', 'result': 'passed', 'scope': baseline.SCOPE,
                                                        'production': {'revision': 'original'}})
            record['baseline_manifest_sha256'] = core.file_hash(Path(folder) / 'baseline.json')
            with self.assertRaises(core.ReleaseError):
                core.validate_evidence(plan, record, folder, 'candidate', 'candidate')


class SnapshotBackupTests(unittest.TestCase):
    TARGET = {'dataset': 'data/vmdata/vm-100-disk-1', 'fs_uuid': 'uuid-1', 'mount': '/srv/mysql'}

    def drill_root(self, directory, **evidence):
        root = Path(directory)
        (root / 'scripts/release').mkdir(parents=True)
        for name in core.SNAPSHOT_BOUND_FILES:
            (root / name).write_text(name, encoding='utf-8')
        record = {'result': 'passed', 'finished': 1000.0, 'target': dict(self.TARGET),
                  'files': {name: core.file_hash(root / name) for name in core.SNAPSHOT_BOUND_FILES}}
        record.update(evidence)
        (root / '.releases').mkdir()
        release.save(root / core.SNAPSHOT_DRILL_EVIDENCE, record)
        return root

    def test_configuration_alone_never_grants_snapshot_backup(self):
        config = {'backup_strategy': 'zfs_snapshot', 'snapshot_backup': dict(self.TARGET)}
        with tempfile.TemporaryDirectory() as directory:
            self.assertEqual(core.backup_strategy(directory, config, now=1000)[0], 'stopped_full')
            self.assertEqual(core.backup_strategy(directory, {}, now=1000), ('stopped_full', None))
            with self.assertRaises(core.ReleaseError):
                core.backup_strategy(directory, {'backup_strategy': 'binlog'})

    def test_snapshot_backup_requires_fresh_matching_drill_of_the_same_tools(self):
        config = {'backup_strategy': 'zfs_snapshot', 'snapshot_backup': dict(self.TARGET)}
        with tempfile.TemporaryDirectory() as directory:
            root = self.drill_root(directory)
            self.assertEqual(core.backup_strategy(root, config, now=1000), ('zfs_snapshot', None))
            self.assertEqual(core.backup_strategy(root, config, now=1000 + core.SNAPSHOT_DRILL_MAX_AGE + 1)[0], 'stopped_full')
            other = {**config, 'snapshot_backup': {**self.TARGET, 'fs_uuid': 'uuid-2'}}
            self.assertEqual(core.backup_strategy(root, other, now=1000)[0], 'stopped_full')
            (root / 'scripts/release/rolling-deploy.py').write_text('edited', encoding='utf-8')
            strategy, reason = core.backup_strategy(root, config, now=1000)
            self.assertEqual(strategy, 'stopped_full')
            self.assertIn('rolling-deploy.py', reason)
        with tempfile.TemporaryDirectory() as directory:
            root = self.drill_root(directory, result='failed')
            self.assertEqual(core.backup_strategy(root, config, now=1000)[0], 'stopped_full')

    def test_only_maintenance_plans_carry_the_snapshot_strategy(self):
        with patch.object(core, 'git', side_effect=['head', 'baseline', 'service/quota.go', '']), \
                patch.object(core, 'contract_at', return_value=None), \
                patch.object(core, 'fingerprints', return_value={'application': 'a', 'deployment': 'd', 'tests': 't'}), \
                patch.object(core, 'backup_strategy', return_value=('zfs_snapshot', None)):
            self.assertEqual(core.make_plan('.', 'baseline', {})['backup_strategy'], 'zfs_snapshot')
        with patch.object(core, 'git', side_effect=['head', 'baseline', 'web/src/main.tsx', '']), \
                patch.object(core, 'contract_at', return_value=core.application_contract('.')), \
                patch.object(core, 'fingerprints', return_value={'application': 'a', 'deployment': 'd', 'tests': 't'}), \
                patch.object(core, 'backup_strategy', return_value=('zfs_snapshot', None)):
            self.assertEqual(core.make_plan('.', 'baseline', {})['backup_strategy'], 'stopped_full')

    def snapshot_deployment(self, directory):
        deployment = remote.rolling.Deployment(directory)
        deployment.check_snapshot_target = Mock(return_value={**self.TARGET})
        return deployment

    def test_snapshot_always_thaws_even_when_the_guard_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment = self.snapshot_deployment(directory)
            deployment.snapshot_guard = Mock(side_effect=remote.rolling.DeployError('guard refused snapshot'))
            with patch.object(remote.rolling, 'run') as run:
                with self.assertRaises(remote.rolling.DeployError):
                    deployment.snapshot_database('maint-' + '0' * 32)
            calls = [c.args for c in run.call_args_list]
            self.assertIn(('fsfreeze', '--freeze', '/srv/mysql'), calls)
            self.assertEqual(calls[-1], ('fsfreeze', '--unfreeze', '/srv/mysql'))

    def test_snapshot_maintenance_backup_is_bound_to_the_recorded_snapshot(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment = self.snapshot_deployment(directory)
            context = deployment.directory / ('maintenance-' + 'a' * 32)
            context.mkdir()
            remote.rolling.atomic_json(context / 'original.json', {'config': {'services': {'worker': {'environment': {}}}}})
            deployment.save(maintenance_context=context.name, maintenance_backup_strategy='zfs_snapshot')
            deployment.snapshot_guard = Mock(return_value={'ok': True, 'name': 'maint-' + 'a' * 32, 'guid': '42'})
            deployment.capture_backup = Mock(side_effect=lambda target, args: target.write_bytes(b'tar'))
            with patch.object(remote.rolling, 'run'):
                deployment.backup_maintenance()
            manifest = json.loads((context / 'backup.json').read_text())
            self.assertEqual(manifest['strategy'], 'zfs_snapshot')
            self.assertEqual({f['file'] for f in manifest['files']}, {'original.json', 'snapshot.json', 'data.tar.gz'})
            self.assertEqual(deployment.snapshot_guard.call_args_list[0].args, ('snapshot', 'maint-' + 'a' * 32))
            # /data is archived with the live worker's image, never the possibly retired migrate image.
            tar_args = deployment.capture_backup.call_args_list[-1].args[1]
            self.assertEqual(tar_args[tar_args.index('tar') + 1], 'worker')
            self.assertNotIn('migrate', tar_args)
            deployment.snapshot_guard = Mock(return_value={'ok': True, 'guid': '42'})
            deployment.verify_maintenance_backup()
            deployment.snapshot_guard = Mock(return_value={'ok': True, 'guid': 'replaced'})
            with self.assertRaises(remote.rolling.DeployError):
                deployment.verify_maintenance_backup()
            deployment.save(maintenance_backup_strategy='stopped_full')
            with self.assertRaises(remote.rolling.DeployError):
                deployment.verify_maintenance_backup()

    def test_unknown_strategy_is_rejected_before_admission_changes(self):
        with tempfile.TemporaryDirectory() as directory:
            deployment = remote.rolling.Deployment(directory)
            deployment.require_stable = Mock()
            with self.assertRaises(remote.rolling.DeployError):
                deployment.maintenance(None, 'image', backup_strategy='binlog')
            deployment.require_stable.assert_not_called()


class CheckLaneTests(unittest.TestCase):
    """eflow: parallel check lanes."""

    def test_every_standard_check_belongs_to_exactly_one_lane(self):
        members = [name for _, names in release.Release.LANES for name in names]
        self.assertEqual(len(members), len(set(members)))
        self.assertEqual(set(members) | {'targeted_tests'}, set(release.standard_checks()))
        lanes = dict(release.Release.LANES)
        self.assertIn('api_and_ui', lanes['clone'])
        self.assertEqual(set(lanes['billing']), set(core.BILLING_CHECKS) | {release.PLUGIN_CHECK})

    def test_lane_subnet_pools_do_not_overlap_and_stay_in_the_pool(self):
        import ipaddress
        item = release.Release.__new__(release.Release)
        item.state = {'validation_subnet_pool': '198.19.0.0/16'}
        pools = [ipaddress.ip_network(p) for p in item.lane_pools().values()]
        self.assertEqual(len(pools), len(release.Release.LANES))
        for index, pool in enumerate(pools):
            self.assertTrue(pool.subnet_of(ipaddress.ip_network('198.19.0.0/16')))
            self.assertFalse(any(pool.overlaps(other) for other in pools[index + 1:]))


class AcceptanceRollbackTests(unittest.TestCase):
    def runner(self, mode):
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow'})
        item.id = 'release-test'
        item.state = {'plan': {'mode': mode}}
        item.persist = Mock()
        item.acceptance = Mock(side_effect=core.ReleaseError('public check failed'))
        item.ssh = Mock(return_value='rolled back')
        return item

    def test_failed_smoke_check_rolls_blue_green_back(self):
        item = self.runner('blue_green')
        with self.assertRaisesRegex(core.ReleaseError, '自动回滚'):
            item.acceptance_or_rollback()
        self.assertIn('rollback', item.ssh.call_args.args[0])
        item.persist.assert_called_once()

    def test_unreachable_production_is_not_a_failed_release(self):
        for mode in ('blue_green', 'maintenance'):
            item = self.runner(mode)
            item.acceptance.side_effect = release.Unreachable('Cannot reach production over SSH')
            with self.assertRaisesRegex(core.ReleaseError, '未回滚.*resume'):
                item.acceptance_or_rollback()
            item.ssh.assert_not_called()
            item.persist.assert_not_called()

    def test_stalled_state_read_after_the_switch_does_not_roll_back(self):
        """2026-12-22: the receipt was read, then the state.json read hung and rolled a healthy release back."""
        item = self.runner('blue_green')
        del item.acceptance, item.ssh
        receipt = json.dumps({'result': 'passed', 'release_id': 'release-test'}).encode()
        commands = []

        def fake_run(args, **kwargs):
            commands.append(args[-1])
            if args[-1].endswith('receipt.json'):
                return subprocess.CompletedProcess(args, 0, stdout=receipt, stderr=b'')
            raise subprocess.TimeoutExpired(args, kwargs['timeout'])

        with patch.object(release.subprocess, 'run', side_effect=fake_run), patch.object(release.time, 'sleep'):
            with self.assertRaisesRegex(core.ReleaseError, '未回滚'):
                item.acceptance_or_rollback()
        self.assertFalse([c for c in commands if 'rollback' in c])

    def test_maintenance_is_never_rolled_back_automatically(self):
        item = self.runner('maintenance')
        with self.assertRaisesRegex(core.ReleaseError, 'public check failed'):
            item.acceptance_or_rollback()
        item.ssh.assert_not_called()


class ResumeAfterRemoteSwitchTests(unittest.TestCase):
    """The server finished the switch but the local process lost SSH before recording it."""
    STALE = 'Production baseline is stale; sync and validate a new clone'

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.directory = Path(temp.name)

    def runner(self, receipt=None, returncode=0, operation='release-test', phase='stable'):
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow'})
        item.id = 'release-test'
        item.directory = self.directory
        item.state = {'plan': {'mode': 'blue_green', 'checks': ['backup', 'targeted_tests']},
                      'stages': {name: {'result': 'passed'} for name in
                                 ('tag', 'fixtures', 'build', 'validation', 'upload')}}
        item.persist = Mock()
        item.assert_inputs = Mock()
        item.gate = Mock()
        item.production_pricing = Mock()
        state = json.dumps({'release_operation': operation, 'phase': phase})
        item.ssh = Mock(side_effect=lambda args, **kwargs: state if args[-1].endswith('state.json') else 'job done')
        stdout = json.dumps(receipt).encode() if receipt is not None else b''
        self.read = patch.object(release.subprocess, 'run', return_value=subprocess.CompletedProcess(
            [], returncode, stdout=stdout, stderr=b'cat: receipt.json: No such file or directory'))
        self.read.start()
        self.addCleanup(self.read.stop)
        return item

    def server_job_started(self, item):
        return any('rolling-remote.sh' in ' '.join(call.args[0]) for call in item.ssh.call_args_list)

    def test_passed_receipt_skips_gate_and_resume_reaches_acceptance(self):
        item = self.runner({'result': 'passed', 'release_id': 'release-test'})
        item.acceptance = Mock()
        item.prune = Mock()
        with patch.dict(os.environ):
            item.execute()
        item.gate.assert_not_called()
        item.production_pricing.assert_not_called()
        self.assertFalse(self.server_job_started(item), 'a finished switch is never started again')
        item.acceptance.assert_called_once()
        self.assertEqual(item.state['stages']['switch']['result'], 'passed')
        self.assertEqual(item.state['stages']['acceptance']['result'], 'passed')
        item.prune.assert_called_once()

    def test_without_receipt_a_stale_baseline_still_blocks_the_cutover(self):
        item = self.runner(returncode=1)
        item.gate.side_effect = core.ReleaseError(self.STALE)
        with self.assertRaisesRegex(core.ReleaseError, 'stale'):
            item.activate()
        item.gate.assert_called_once()
        item.ssh.assert_not_called()

    def test_receipt_of_another_release_runs_the_gate_and_the_server_job(self):
        item = self.runner({'result': 'passed', 'release_id': 'release-other'})
        item.activate()
        item.gate.assert_called_once()
        self.assertTrue(self.server_job_started(item))

    def test_failed_receipt_runs_the_gate(self):
        item = self.runner({'result': 'failed', 'release_id': 'release-test'})
        item.gate.side_effect = core.ReleaseError(self.STALE)
        with self.assertRaisesRegex(core.ReleaseError, 'stale'):
            item.activate()
        self.assertFalse(self.server_job_started(item))

    def test_passed_receipt_but_another_operation_owns_production(self):
        item = self.runner({'result': 'passed', 'release_id': 'release-test'}, operation='release-later')
        with self.assertRaisesRegex(core.ReleaseError, 'Another operation'):
            item.activate()
        item.gate.assert_not_called()
        self.assertFalse(self.server_job_started(item))

    def test_passed_receipt_but_production_not_stable(self):
        item = self.runner({'result': 'passed', 'release_id': 'release-test'}, phase='worker_handoff')
        with self.assertRaisesRegex(core.ReleaseError, 'Another operation'):
            item.activate()
        item.gate.assert_not_called()

    def test_unreachable_production_never_decides_blind(self):
        item = self.runner(returncode=255)
        with patch.object(release.time, 'sleep'), \
                self.assertRaisesRegex(release.Unreachable, 'Cannot reach production'):
            item.activate()
        item.gate.assert_not_called()
        item.ssh.assert_not_called()


class UIEvidenceTests(unittest.TestCase):
    def test_resumed_ui_check_replaces_release_level_evidence(self):
        source = Path(ui.__file__).read_text(encoding='utf-8')
        copy = source.split('ARTIFACTS):', 1)[1].split('save(folder', 1)[0]
        self.assertNotIn("'xb'", copy)
        self.assertIn('os.replace(temp, destination)', copy)
        self.assertIn('destination.unlink(missing_ok=True)', copy)


class TaskPluginReleaseTests(unittest.TestCase):
    """eflow: changed task plugins, billing replay verdicts and binding moves."""
    OLD, NEW, OTHER = 'a' * 64, 'b' * 64, 'c' * 64

    def plan(self, changes, mode='blue_green'):
        return {'schema': core.SCHEMA, 'mode': mode, 'changes': changes, 'checks': ['targeted_tests'], 'reasons': [],
                'fingerprints': {'application': 'a', 'deployment': 'b', 'tests': 'c', 'docs': 'd'}, 'id': 'original'}

    def report(self, verdict, old=None, new=None, key='doubao'):
        return {'key': key, 'verdict': verdict, 'old_hash': old or self.OLD, 'new_hash': new or self.NEW,
                'old_version': '1', 'new_version': '2', 'reasons': ['why']}

    def test_plan_adds_replay_only_for_application_releases_with_plugin_changes(self):
        plan = release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js', 'model/x.go']), [], [
            {'channel_id': 901, 'key': 'doubao', 'version': '1', 'source_hash': self.OLD, 'enabled': True, 'stored': True},
            {'channel_id': 58, 'key': 'happyhorse', 'version': '1', 'source_hash': self.OTHER, 'enabled': True, 'stored': True}])
        self.assertIn(release.PLUGIN_CHECK, plan['checks'])
        self.assertEqual(plan['task_plugins']['changed'], ['doubao'])
        self.assertEqual([b['channel_id'] for b in plan['task_plugins']['affected_bindings']], [901])
        self.assertEqual(plan['id'], release.plan_id(plan))
        accepted = release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js']), ['doubao'])
        self.assertNotEqual(accepted['id'], release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js']))['id'],
                            'acceptance is part of the plan identity')
        unchanged = self.plan(['model/x.go'])
        self.assertIs(release.with_task_plugins(unchanged), unchanged)
        validation = release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js'], 'validation'))
        self.assertNotIn(release.PLUGIN_CHECK, validation['checks'])
        with self.assertRaisesRegex(core.ReleaseError, 'does not change: kling'):
            release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js']), ['kling'])
        self.assertEqual(task_plugins.parse_accepted('doubao, kling,doubao'), ['doubao', 'kling'])
        with self.assertRaises(task_plugins.PluginReleaseError):
            task_plugins.parse_accepted('doubao;rm')

    def test_verdicts_decide_upgrades(self):
        bound = [{'channel_id': 901, 'key': 'doubao', 'source_hash': self.OLD}]
        ok, upgrades, problems = task_plugins.evaluate({'plugins': [self.report('equivalent')]}, ['doubao'], [], bound)
        self.assertTrue(ok)
        self.assertEqual(upgrades, [{'key': 'doubao', 'from': [self.OLD], 'to': self.NEW, 'to_version': '2', 'verdict': 'equivalent'}])
        ok, upgrades, problems = task_plugins.evaluate({'plugins': [self.report('different')]}, ['doubao'], [], bound)
        self.assertFalse(ok)
        self.assertIn('-AcceptPluginChange doubao', problems[0])
        ok, upgrades, _ = task_plugins.evaluate({'plugins': [self.report('different')]}, ['doubao'], ['doubao'], bound)
        self.assertTrue(ok)
        self.assertEqual(upgrades[0]['verdict'], 'different')
        ok, _, problems = task_plugins.evaluate({'plugins': [self.report('blocked')]}, ['doubao'], ['doubao'], bound)
        self.assertFalse(ok, 'acceptance never overrides a blocked plugin')
        ok, upgrades, _ = task_plugins.evaluate({'plugins': [self.report('blocked', key='kling')]}, ['kling'], [], bound)
        self.assertTrue(ok, 'an unbound plugin never blocks')
        self.assertEqual(upgrades, [])
        ok, _, problems = task_plugins.evaluate({'plugins': []}, ['doubao'], [], bound)
        self.assertFalse(ok)
        with self.assertRaises(task_plugins.PluginReleaseError):
            task_plugins.evaluate({'plugins': [dict(self.report('equivalent'), verdict='maybe')]}, ['doubao'], [], bound)

    def test_proof_must_match_plan(self):
        plan = release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js']), ['doubao'])
        bound = [{'channel_id': 901, 'key': 'doubao', 'source_hash': self.OLD}]
        report = {'plugins': [self.report('different')]}
        _, upgrades, _ = task_plugins.evaluate(report, ['doubao'], ['doubao'], bound)
        proof = {'result': 'passed', 'changed': ['doubao'], 'accepted': ['doubao'], 'report': report, 'bindings': bound, 'upgrades': upgrades}
        self.assertTrue(release.task_plugin_proof_ok(plan, proof))
        self.assertFalse(release.task_plugin_proof_ok(plan, dict(proof, accepted=[])))
        self.assertFalse(release.task_plugin_proof_ok(plan, dict(proof, upgrades=[])))
        self.assertFalse(release.task_plugin_proof_ok(release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js'])), proof))

    def test_moves_follow_live_bindings_and_revert(self):
        upgrades = [{'key': 'doubao', 'from': [self.OLD], 'to': self.NEW, 'to_version': '2'}]
        live = [{'channel_id': 901, 'key': 'doubao', 'version': '1', 'source_hash': self.OLD},
                {'channel_id': 902, 'key': 'doubao', 'version': '0', 'source_hash': self.OTHER},
                {'channel_id': 903, 'key': 'doubao', 'version': '2', 'source_hash': self.NEW},
                {'channel_id': 58, 'key': 'happyhorse', 'version': '1', 'source_hash': self.OLD}]
        moves, skipped = task_plugins.binding_moves(upgrades, live)
        self.assertEqual(moves, [{'channel_id': 901, 'key': 'doubao', 'from': self.OLD, 'from_version': '1', 'to': self.NEW, 'to_version': '2'}])
        self.assertEqual(skipped, [902], 'a binding at a hash the replay never compared is left alone')
        self.assertEqual(task_plugins.revert_moves(moves), [{'channel_id': 901, 'key': 'doubao', 'from': self.NEW,
                                                             'from_version': '2', 'to': self.OLD, 'to_version': '1'}])

    def runner(self, live):
        item = release.Release({'remote_root': '/opt/app', 'host': 'eflow', 'mysql_container': 'mysql'})
        item.id = 'release-test'
        plan = release.with_task_plugins(self.plan(['plugins/tasks/doubao/plugin.js']))
        bound = [{'channel_id': 901, 'key': 'doubao', 'source_hash': self.OLD}]
        report = {'plugins': [self.report('equivalent')]}
        _, upgrades, _ = task_plugins.evaluate(report, ['doubao'], [], bound)
        item.state = {'plan': plan}
        item.persist = lambda **fields: item.state.update(fields)
        item.plugin_state = Mock(side_effect=lambda: {'bindings': [dict(b) for b in live]})
        item.apply_plugin_moves = Mock()
        return item, {'result': 'passed', 'changed': ['doubao'], 'accepted': [], 'report': report, 'bindings': bound, 'upgrades': upgrades}

    def test_upgrade_after_switch_records_intent_and_resumes(self):
        live = [{'channel_id': 901, 'key': 'doubao', 'version': '1', 'source_hash': self.OLD}]
        item, proof = self.runner(live)
        with tempfile.TemporaryDirectory() as folder:
            item.directory = Path(folder)
            release.save(item.directory / (release.PLUGIN_CHECK + '.json'), proof)
            item.upgrade_plugin_bindings()
            self.assertEqual(item.apply_plugin_moves.call_args.args[0], 'task_plugin.binding_upgrade')
            self.assertEqual(item.state['plugin_binding_changes'][0]['to'], self.NEW)
            # Lost reply after commit: a retry sees the binding moved and keeps the record.
            live[0]['source_hash'] = self.NEW
            item.apply_plugin_moves.reset_mock()
            item.upgrade_plugin_bindings()
            item.apply_plugin_moves.assert_not_called()
            self.assertEqual(len(item.state['plugin_binding_changes']), 1)
            # Someone else moved it meanwhile: refuse.
            live[0]['source_hash'] = self.OTHER
            with self.assertRaisesRegex(core.ReleaseError, 'changed during the release'):
                item.upgrade_plugin_bindings()
            # Rollback reverts only what is still at the release's target.
            live[0]['source_hash'] = self.NEW
            item.revert_plugin_bindings()
            action, moves, _ = item.apply_plugin_moves.call_args.args
            self.assertEqual(action, 'task_plugin.binding_revert')
            self.assertEqual((moves[0]['from'], moves[0]['to'], moves[0]['to_version']), (self.NEW, self.OLD, '1'))
            self.assertTrue(item.state['plugin_binding_reverted'])
            item.apply_plugin_moves.reset_mock()
            item.revert_plugin_bindings()
            item.apply_plugin_moves.assert_not_called()

    def test_upgrade_requires_matching_evidence(self):
        item, proof = self.runner([])
        with tempfile.TemporaryDirectory() as folder:
            item.directory = Path(folder)
            release.save(item.directory / (release.PLUGIN_CHECK + '.json'), dict(proof, accepted=['doubao']))
            with self.assertRaisesRegex(core.ReleaseError, 'does not match this plan'):
                item.upgrade_plugin_bindings()
            item.apply_plugin_moves.assert_not_called()

    def test_fixed_source_found_in_history(self):
        import hashlib
        source = b'older reviewed source\n'
        checksum = hashlib.sha256(source).hexdigest()

        def git(args, **kwargs):
            if args[1] == 'log':
                return SimpleNamespace(returncode=0, stdout=b'newer\nolder\n')
            return SimpleNamespace(returncode=0, stdout=source if args[2].startswith('older:') else b'newer source\n')
        with patch.object(task_plugins.subprocess, 'run', side_effect=git):
            self.assertEqual(task_plugins.source_by_hash(REPOSITORY_ROOT, 'doubao', checksum, ['deployed']), source.decode())
            self.assertIsNone(task_plugins.source_by_hash(REPOSITORY_ROOT, 'doubao', 'd' * 64, ['deployed']))

    def test_binding_script_is_compare_and_swap(self):
        spec = importlib.util.spec_from_file_location('task_plugin_bindings', RELEASE_SCRIPTS / 'task-plugin-bindings.py')
        script = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(script)
        good = {'release': 'release-test', 'action': 'task_plugin.binding_upgrade',
                'moves': [{'channel_id': 901, 'key': 'doubao', 'from': self.OLD, 'to': self.NEW, 'to_version': '1.0.3-eflow.1'}]}
        self.assertEqual(len(script.validate_spec(good)), 1)
        for bad in ({**good, 'action': 'drop'}, {**good, 'release': 'x'},
                    {**good, 'moves': [dict(good['moves'][0], to="b' OR 1=1 -- ")]},
                    {**good, 'moves': [dict(good['moves'][0], to_version="1'; DROP")]},
                    {**good, 'moves': [dict(good['moves'][0], to=self.OLD)]},
                    {**good, 'moves': good['moves'] * 2}):
            with self.assertRaises(RuntimeError):
                script.validate_spec(bad)
        calls = []

        def mysql(args, input, **kwargs):
            text = input.decode()
            calls.append(text)
            if 'START TRANSACTION READ ONLY' in text:
                rows = ['binding\t{"channel_id":901,"key":"doubao","version":"1","source_hash":"%s","enabled":1,"stored":1}' % (
                    self.NEW if len(calls) > 2 else self.OLD), 'revision\t7']
                return SimpleNamespace(returncode=0, stdout='\n'.join(rows).encode(), stderr=b'')
            return SimpleNamespace(returncode=0, stdout=b'', stderr=b'')
        with patch.object(script.subprocess, 'run', side_effect=mysql):
            result = script.apply('mysql', ('u', 'p', 'new_api'), ('u', 'p', 'new_api'), good)
        self.assertEqual(result['result'], 'applied')
        write = calls[1]
        statements = write.split(';\n')
        self.assertEqual(statements[1], 'START TRANSACTION')
        self.assertIn('FOR UPDATE', statements[2])
        self.assertTrue(statements[3].endswith('AS guard_binding_901'))
        self.assertIn("source_hash = '%s'" % self.OLD, statements[3])
        self.assertTrue(statements[4].endswith('AS guard_source_901'))
        self.assertIn('SHA2(source, 256)', statements[4])
        self.assertIn("WHERE channel_id = 901 AND source_hash = '%s'" % self.OLD, statements[5])
        self.assertIn('factory = 1', statements[5])
        self.assertIn('revision = revision + 1', statements[6])
        self.assertIn('INSERT INTO audit_logs', statements[7])
        self.assertIn('task_plugin.binding_upgrade', statements[7])
        self.assertEqual(statements[8], 'COMMIT')
        self.assertEqual(script.failed_guard('ERROR 1242 (21000) at line 4: Subquery returns more than 1 row', statements), 'binding_901')
        self.assertIsNone(script.failed_guard('ERROR 1045 at line 1: denied', statements))


if __name__ == '__main__':
    unittest.main()
