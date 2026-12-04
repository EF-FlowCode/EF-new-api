"""Repository tool relocation contracts; run inside the Docker check volume."""
from check_paths import REPOSITORY_ROOT, RELEASE_SCRIPTS
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import release
import release_core as core


MOVED = {
    'dev': ('build-version.ps1', 'menu-actions.ps1'),
    'release': (
        'backup_chain.py', 'backup-archive.py', 'backup-audit.py', 'backup-restore.py',
        'backup-snapshot-drill.py', 'backup-zfs-guard.sh', 'baseline-snapshot.py',
        'maintenance-page.js', 'maintenance.html', 'pricing-snapshot.py',
        'release_baseline.py', 'release_core.py', 'release_local.py',
        'release_remote.py', 'release_ui.py', 'release.py', 'rolling-deploy.py',
        'rolling-remote.sh', 'static_assets.py'),
    'checks/release': (
        'backup-chain.test.py', 'backup-integration.py', 'billing-check.py',
        'bluegreen-integration.py', 'maintenance-integration.py', 'menu.test.ps1',
        'pricing_equivalence.py', 'release-checks.py', 'release-supervisor-integration.py',
        'release.test.py', 'rolling-deploy.test.py', 'rolling-gateway-integration.py',
        'rolling-integration.py', 'rolling-remote.test.sh', 'static-assets.test.py'),
    'checks/ui': (
        'bluegreen-probe.cjs', 'bluegreen-stage.cjs', 'pricing-editor.test.cjs', 'release-ui.cjs',
        'task-http-acceptance.cjs', 'task-http-acceptance.sh', 'task-http-protocol.cjs',
        'task-http-protocol.test.cjs', 'task-pricing-matrix.cjs', 'task-pricing-preflight.cjs',
        'task-review.test.cjs', 'release-pat-scopes.json'),
    'checks/fixtures': ('billing-test-upstream.cjs', 'rolling-test-upstream.cjs', 'task-http-upstream.cjs'),
    'images': ('backup-client.Dockerfile', 'backup-client.repo', 'release-ui.Dockerfile'),
}
TEST_INPUTS = {
    'backup-chain.test.py', 'backup-integration.py', 'billing-check.py',
    'bluegreen-integration.py', 'maintenance-integration.py', 'menu.test.ps1',
    'pricing_equivalence.py', 'release-supervisor-integration.py', 'release.test.py',
    'rolling-deploy.test.py', 'rolling-gateway-integration.py', 'rolling-integration.py',
    'rolling-remote.test.sh', 'static-assets.test.py', 'bluegreen-probe.cjs', 'bluegreen-stage.cjs',
    'pricing-editor.test.cjs', 'release-ui.cjs', 'task-http-protocol.test.cjs',
    'task-pricing-preflight.cjs', 'task-review.test.cjs',
    'billing-test-upstream.cjs', 'rolling-test-upstream.cjs',
}


class ToolLayoutTests(unittest.TestCase):
    def test_every_moved_tool_keeps_its_input_domain(self):
        for directory, names in MOVED.items():
            for name in names:
                legacy, current = 'scripts/' + name, 'scripts/' + directory + '/' + name
                expected = 'tests' if name in TEST_INPUTS else 'deployment'
                with self.subTest(path=current):
                    self.assertTrue((REPOSITORY_ROOT / current).is_file())
                    self.assertFalse((REPOSITORY_ROOT / legacy).exists())
                    self.assertEqual(core.domain(legacy), expected)
                    self.assertEqual(core.domain(current), expected)

    def test_relocation_still_changes_fingerprints_and_rejects_old_evidence(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            old = root / 'scripts/rolling-deploy.py'
            new = root / 'scripts/release/rolling-deploy.py'
            old.parent.mkdir()
            old.write_text('unchanged tool bytes', encoding='utf-8')
            with patch.object(core, 'git', return_value='scripts/rolling-deploy.py'):
                before = core.fingerprints(root)
            new.parent.mkdir()
            old.rename(new)
            with patch.object(core, 'git', return_value='scripts/release/rolling-deploy.py'):
                after = core.fingerprints(root)
            self.assertEqual(before['application'], after['application'])
            self.assertNotEqual(before['deployment'], after['deployment'])
            task = release.Release({})
            task.state = {'config_digest': core.digest({}), 'plan': {'fingerprints': before}}
            with patch.object(release, 'fingerprints', return_value=after):
                with self.assertRaisesRegex(core.ReleaseError, 'Release inputs changed'):
                    task.assert_inputs()

    def plan(self, path):
        with patch.object(core, 'git', side_effect=['head', 'base', path, '']), \
                patch.object(core, 'application_contract', return_value='v8'), \
                patch.object(core, 'contract_at', return_value='v8'), \
                patch.object(core, 'fingerprints', return_value={'application': 'a', 'deployment': 'd', 'tests': 't', 'docs': 'x'}):
            return core.make_plan(REPOSITORY_ROOT, 'base')

    def test_old_and_new_paths_require_the_same_extra_rehearsals(self):
        for directory, name, required in (
            ('checks/release', 'rolling-gateway-integration.py', set(core.SELFTEST_CHECKS)),
            ('checks/release', 'maintenance-integration.py', set(core.SELFTEST_CHECKS)),
            ('checks/release', 'billing-check.py', set(core.BILLING_CHECKS)),
            ('release', 'rolling-deploy.py', set(core.SELFTEST_CHECKS)),
            ('checks/ui', 'release-ui.cjs', {'api_and_ui', *core.CLONE_CHECKS}),
            ('release', 'backup-restore.py', {'backup_chain_restore'}),
            ('images', 'backup-client.Dockerfile', {'backup_chain_restore'}),
        ):
            with self.subTest(name=name):
                old = self.plan('scripts/' + name)
                new = self.plan('scripts/' + directory + '/' + name)
                self.assertEqual(old['mode'], new['mode'])
                self.assertEqual(old['checks'], new['checks'])
                self.assertTrue(required <= set(new['checks']))

    def test_release_roots_and_uploaded_modules_remain_complete(self):
        self.assertEqual(release.ROOT, REPOSITORY_ROOT)
        for name in release.REMOTE_FILES:
            with self.subTest(name=name):
                self.assertTrue((RELEASE_SCRIPTS / name).is_file())
        for spec in release.standard_checks().values():
            self.assertTrue((REPOSITORY_ROOT / spec['argv'][1]).is_file())
        self.assertTrue(core.application_contract(REPOSITORY_ROOT))

    def test_release_help_works_from_outside_the_repository(self):
        with tempfile.TemporaryDirectory() as folder:
            result = subprocess.run([sys.executable, str(RELEASE_SCRIPTS / 'release.py'), '--help'],
                                    cwd=folder, capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('usage:', result.stdout)

    def test_checks_mount_the_volume_that_docker_check_syncs(self):
        script = (REPOSITORY_ROOT / 'scripts/docker-check.sh').read_text(encoding='utf-8')
        self.assertIn('SRC_VOL="newapi-src${CHECK_SUFFIX}"', script)
        self.assertIn('CHECK_SUFFIX="${NEWAPI_CHECK_ID:+-${NEWAPI_CHECK_ID}}"', script)
        with patch.dict('os.environ', {}, clear=False) as environment:
            environment.pop('NEWAPI_CHECK_ID', None)
            self.assertEqual(core.source_volume(), 'newapi-src')
            environment['NEWAPI_CHECK_ID'] = 'wt2'
            self.assertEqual(core.source_volume(), 'newapi-src-wt2')
        # No tool may mount the default volume directly; it must follow NEWAPI_CHECK_ID.
        # The two definitions checked above and test fixtures naming volumes are exempt.
        exempt = ('docker-check.sh', 'release_core.py', 'layout.test.py', 'release.test.py')
        for path in sorted((REPOSITORY_ROOT / 'scripts').rglob('*')):
            if path.suffix not in ('.py', '.sh', '.cjs', '.ps1') or path.name in exempt:
                continue
            with self.subTest(path=str(path.relative_to(REPOSITORY_ROOT))):
                text = path.read_text(encoding='utf-8')
                self.assertNotIn("'newapi-src:", text)
                self.assertNotIn("'newapi-src'", text)
                self.assertNotIn(' newapi-src:', text)

    def test_default_make_entry_is_inert_and_backend_uses_the_docker_entry(self):
        source = (REPOSITORY_ROOT / 'makefile').read_text(encoding='utf-8')
        self.assertIn('.DEFAULT_GOAL := help', source)
        self.assertIn('-File scripts/dev.ps1 -BackendOnly -NoBuild', source)
        self.assertNotIn('go run main.go', source)
        self.assertNotIn('bun install', source)


if __name__ == '__main__':
    unittest.main()
