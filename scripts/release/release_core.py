"""Release planning and evidence contracts. No Docker, network or mutations here."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import time

SCHEMA = 2
SCENARIOS = {'drain_timeout', 'forced_cut', 'backup_failure', 'migration_failure',
             'new_web_start_failure', 'migration_client_disconnect', 'successful_upgrade'}

# eflow 2026-12-04: gates follow what a release cannot undo.
#
# A blue-green release keeps the previous slot and rolls back in seconds, and
# a failed smoke check rolls it back automatically; its gates only guard what
# a rollback cannot repair: a candidate that rewrites the database (proved on a
# production-baseline clone) and wrong charges (billing matrix on the same
# baseline). A maintenance release migrates data and cannot simply roll back,
# so it keeps the full set. The deployment controller is tested by its own
# rehearsals, which run only when the controller or a rehearsal changes,
# never once per application release.
CLONE_CHECKS = ['backup', 'existing_database_upgrade', 'restart_idempotence']
BILLING_CHECKS = ['all_model_pricing', 'billing_equivalence']
MAINTENANCE_CHECKS = ['api_and_ui', 'backup_chain_restore', 'task_pricing_readiness']
SELFTEST_CHECKS = ['gateway_recovery', 'maintenance_recovery', 'blue_green_compatibility']
# Uploaded to the server with every release and run there.
CONTROLLER_FILES = ('rolling-deploy.py', 'release_remote.py', 'release_core.py', 'rolling-remote.sh',
                    'maintenance.html', 'maintenance-page.js', 'static_assets.py')
CONTROLLER_PATHS = {'scripts/release/' + name for name in CONTROLLER_FILES}
# The controller plus the rehearsals that exercise it.
SELFTEST_INPUTS = CONTROLLER_PATHS | {
    'scripts/checks/release/maintenance-integration.py', 'scripts/checks/release/bluegreen-integration.py',
    'scripts/checks/release/rolling-gateway-integration.py', 'scripts/checks/release/release-supervisor-integration.py',
    'scripts/checks/ui/bluegreen-probe.cjs', 'scripts/checks/ui/bluegreen-stage.cjs',
    'scripts/checks/fixtures/rolling-test-upstream.cjs'}
BILLING_INPUTS = {'scripts/checks/release/billing-check.py', 'scripts/checks/fixtures/billing-test-upstream.cjs',
                  'scripts/checks/release/pricing_equivalence.py'}


class ReleaseError(RuntimeError):
    pass


# A snapshot backup is trusted only through a real restore drill of the same
# disk, drill tool, host guard and controller; any edit to these falls back.
SNAPSHOT_DRILL_EVIDENCE = '.releases/backup-snapshot-drill.json'
SNAPSHOT_DRILL_MAX_AGE = 30 * 86400
SNAPSHOT_BOUND_FILES = ('scripts/release/backup-snapshot-drill.py', 'scripts/release/backup-zfs-guard.sh', 'scripts/release/rolling-deploy.py')
SNAPSHOT_TARGET_KEYS = ('dataset', 'fs_uuid', 'mount')


def backup_strategy(root, config, now=None):
    """Return (strategy, reason). Configuration alone never grants zfs_snapshot."""
    wanted = (config or {}).get('backup_strategy', 'stopped_full')
    if wanted == 'stopped_full':
        return 'stopped_full', None
    if wanted != 'zfs_snapshot':
        raise ReleaseError('Unsupported backup_strategy: ' + str(wanted))
    target = (config or {}).get('snapshot_backup') or {}
    path = Path(root) / SNAPSHOT_DRILL_EVIDENCE
    if not path.exists():
        return 'stopped_full', '快照备份缺少恢复演练证据，本次仍用 stopped_full'
    record = json.loads(path.read_text(encoding='utf-8'))
    problems = []
    if record.get('result') != 'passed':
        problems.append('演练未通过')
    if (now if now is not None else time.time()) - float(record.get('finished', 0)) > SNAPSHOT_DRILL_MAX_AGE:
        problems.append('演练已超过 30 天')
    if any(not target.get(key) or (record.get('target') or {}).get(key) != target.get(key) for key in SNAPSHOT_TARGET_KEYS):
        problems.append('演练对象与配置的磁盘不一致')
    for name in SNAPSHOT_BOUND_FILES:
        if (record.get('files') or {}).get(name) != file_hash(Path(root) / name):
            problems.append(name + ' 已在演练后修改')
    if problems:
        return 'stopped_full', '快照恢复演练证据失效（' + '；'.join(problems) + '），本次仍用 stopped_full'
    return 'zfs_snapshot', None


def digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False,
                                     separators=(',', ':')).encode()).hexdigest()


def file_hash(path):
    with Path(path).open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def git(root, *args):
    result = subprocess.run(['git', '-C', str(root), *args], capture_output=True)
    if result.returncode:
        raise ReleaseError('Git inspection failed')
    return result.stdout.decode('utf-8').strip()


def source_volume():
    """Linux source volume synced by scripts/docker-check.sh for this workspace.

    Mirrors its SRC_VOL: worktrees checked in parallel set NEWAPI_CHECK_ID and
    sync into newapi-src-<id>, so containers must mount the same volume.
    """
    check_id = os.environ.get('NEWAPI_CHECK_ID', '')
    return 'newapi-src-' + check_id if check_id else 'newapi-src'


def script_rule_path(path):
    """Keep historical changes subject to the same rules after tool relocation.

    Only rule matching uses this name. Inventories and fingerprints always use
    the actual repository path, so moving a tool invalidates its old evidence.
    """
    for prefix in ('scripts/dev/', 'scripts/release/', 'scripts/checks/release/',
                   'scripts/checks/ui/', 'scripts/checks/fixtures/', 'scripts/images/'):
        if path.startswith(prefix) and '/' not in path[len(prefix):]:
            return 'scripts/' + path[len(prefix):]
    return path


def rule_set(paths):
    return {script_rule_path(p) for p in paths}


def domain(path):
    """Unknown files are application inputs, never silently ignored.

    Embedded plugin assets stay application inputs even when named tests.
    This inventory is also the sole input of the production build context.
    """
    path = script_rule_path(path)
    if path.startswith(('docs/', '.agents/', '.github/ISSUE_TEMPLATE/')) or (
            path.endswith('.md') and path != 'THIRD-PARTY-LICENSES.md'):
        return 'docs'
    if not path.startswith('plugins/') and (re.search(r'(_test\.go|\.(test|spec)\.[^/]+)$', path)
            or '/__tests__/' in path or path.startswith(('test/', 'tests/'))
            or (path.startswith('scripts/') and (path.endswith('-integration.py') or path in (
                'scripts/release-ui.cjs', 'scripts/task-pricing-preflight.cjs', 'scripts/pricing_equivalence.py',
                'scripts/rolling-test-upstream.cjs', 'scripts/billing-test-upstream.cjs',
                'scripts/bluegreen-probe.cjs', 'scripts/bluegreen-stage.cjs', 'scripts/billing-check.py',
                'scripts/check_paths.py')))):
        return 'tests'
    if path.startswith(('scripts/', '.github/workflows/')) or path in (
            'examples/release.config.json',
            'menu.ps1', 'Dockerfile.dev', 'Dockerfile.systemone-proxy') or path.startswith('docker-compose'):
        return 'deployment'
    if path in ('.gitignore', '.gitattributes', '.editorconfig', 'LICENSE', 'LICENSE_CN'):
        return 'docs'
    return 'application'


def inventory(root):
    paths = git(root, 'ls-files', '-z', '--cached', '--others', '--exclude-standard').split('\0')
    groups = {key: {} for key in ('application', 'deployment', 'tests', 'docs')}
    for name in sorted(set(filter(None, paths))):
        path = Path(root) / name
        if path.is_symlink():
            raise ReleaseError('Release inputs must not be symlinks: ' + name)
        if path.is_file():
            groups[domain(name)][name] = file_hash(path)
    return groups


def fingerprints(root):
    return {key: digest(files) for key, files in inventory(root).items()}


def classify(paths, contract_changed=False, force_maintenance=False):
    """Return (mode, reasons).

    docs: nothing to do. validation: tests or local tooling only, checked
    locally, nothing is published. components: the uploaded controller changed
    without the application. blue_green / maintenance: application releases.
    """
    changed = set(paths)
    categories = {domain(p) for p in changed}
    if not categories or categories <= {'docs'}:
        return 'docs', ['仅文档，不构建应用']
    if 'application' not in categories:
        controller = sorted(p for p in changed if script_rule_path(p) in rule_set(CONTROLLER_PATHS))
        if controller:
            return 'components', ['服务器端发布控制器变化（' + '、'.join(controller) + '），只更新控制器与网关配置']
        return 'validation', ['测试或本机工具变化，只在本机验证，不发布']
    if force_maintenance:
        return 'maintenance', ['手动指定维护发布（-Maintenance）']
    if contract_changed:
        return 'maintenance', ['部署契约变化，新旧实例不能混跑；维护发布']
    backend = [p for p in changed if domain(p) == 'application' and not p.startswith('web/')]
    if not backend:
        return 'blue_green', ['仅页面资源：蓝绿切换，worker 原地交接，冒烟失败自动回滚']
    return 'blue_green', ['后台变化、契约不变：蓝绿切换，worker 原地交接；生产基线克隆证明无需迁移、计费不变']


def contract_at(root, revision):
    try:
        text = git(root, 'show', revision + ':internal/deployment/lifecycle.go')
    except ReleaseError:
        return None
    found = re.findall(r'^const Contract = "([A-Za-z0-9._-]+)"', text, re.MULTILINE)
    return found[0] if len(found) == 1 else None


def make_plan(root, baseline, config=None, now=None, live_contract=None, force_maintenance=False):
    revision = git(root, 'rev-parse', 'HEAD')
    baseline = git(root, 'rev-parse', baseline + '^{commit}')
    paths = set(filter(None, git(root, 'diff', '--name-only', '-z', baseline).split('\0')))
    paths.update(filter(None, git(root, 'ls-files', '--others', '--exclude-standard', '-z').split('\0')))
    target_contract = application_contract(root)
    # Unknown baseline contract counts as changed: only a proven-equal contract may mix versions.
    contract_changed = (contract_at(root, baseline) != target_contract
                        or (live_contract is not None and live_contract != target_contract))
    mode, reasons = classify(paths, contract_changed, force_maintenance)
    backend_changed = any(domain(p) == 'application' and not p.startswith('web/') for p in paths)
    checks = [] if mode == 'docs' else ['targeted_tests']
    if mode == 'blue_green' and backend_changed:
        checks += CLONE_CHECKS + BILLING_CHECKS
    if mode == 'maintenance':
        checks += CLONE_CHECKS + BILLING_CHECKS + MAINTENANCE_CHECKS
    rule_paths = {script_rule_path(p) for p in paths}
    if mode != 'docs':
        if rule_paths & rule_set(SELFTEST_INPUTS):
            checks += SELFTEST_CHECKS
        if rule_paths & rule_set(BILLING_INPUTS):
            checks += BILLING_CHECKS
        if any(p.startswith('scripts/backup') for p in rule_paths):
            checks += ['backup_chain_restore']
        if 'scripts/release-ui.Dockerfile' in rule_paths or 'scripts/release_ui.py' in rule_paths:
            checks += CLONE_CHECKS + ['api_and_ui', 'task_pricing_readiness']
        if 'scripts/release-ui.cjs' in rule_paths:
            checks += CLONE_CHECKS + ['api_and_ui']
    strategy = 'stopped_full'
    if mode == 'maintenance':
        strategy, note = backup_strategy(root, config, now)
        if note:
            reasons = reasons + [note]
    plan = {'schema': SCHEMA, 'revision': revision, 'baseline': baseline, 'mode': mode,
            'validation_contract': 'baseline-clone-v1',
            'target_contract': target_contract,
            'changes': sorted(paths), 'reasons': reasons, 'fingerprints': fingerprints(root),
            'checks': sorted(set(checks)), 'build': mode in ('blue_green', 'maintenance'),
            # Maintenance: grace before the gateway cut, then settlement budget.
            'drain_grace_seconds': 10, 'drain_seconds': 120, 'backup_strategy': strategy,
            'worker_handoff_verified': False}
    if mode == 'blue_green':
        # The worker always follows the web release in place.
        plan['worker'] = 'handoff'
        plan['backend_changed'] = backend_changed
    # Documentation content does not invalidate the execution plan or evidence.
    plan['id'] = digest({k: v for k, v in plan.items() if k not in ('changes', 'fingerprints')} |
                        {'fingerprints': {k: v for k, v in plan['fingerprints'].items() if k != 'docs'}})
    return plan


def needs_clone(plan):
    return bool(set(plan['checks']) & set(CLONE_CHECKS))


def needs_baseline(plan):
    """Every check except the Docker tests runs against the frozen production baseline."""
    return bool(set(plan['checks']) - {'targeted_tests'})


def application_contract(root):
    """Bind the planned contract to both the application and deployment source."""
    root = Path(root)
    app = re.findall(r'^const Contract = "([A-Za-z0-9._-]+)"',
                     (root / 'internal/deployment/lifecycle.go').read_text(encoding='utf-8'), re.MULTILINE)
    controller = re.findall(r'^CONTRACT = "([A-Za-z0-9._-]+)"',
                     (root / 'scripts/release/rolling-deploy.py').read_text(encoding='utf-8'), re.MULTILINE)
    if len(app) != 1 or app != controller:
        raise ReleaseError('Application and deployment contract must match exactly')
    return app[0]


def check_binding(name, plan):
    # Database upgrade proofs are independent of unrelated test edits. The
    # controller remains bound because it creates and validates those proofs.
    keys = ('application', 'deployment') if name in CLONE_CHECKS + ['api_and_ui'] else ('application', 'deployment', 'tests')
    if name == 'gateway_recovery':
        keys = ('deployment', 'tests')
    return digest({key: plan['fingerprints'][key] for key in keys})


def contained(root, relative):
    root = Path(root).resolve()
    path = (root / relative).resolve()
    if not path.is_relative_to(root) or path == root:
        raise ReleaseError('Evidence path escapes release directory')
    return path


def validate_evidence(plan, record, directory, candidate, live_image):
    if record.get('schema') != SCHEMA or record.get('result') != 'passed':
        raise ReleaseError('Only schema 2 passed evidence is accepted; old records must be revalidated')
    if record.get('plan_id') != plan['id']:
        raise ReleaseError('Evidence does not belong to the current release plan')
    if record.get('candidate_image_id') != candidate or live_image != candidate:
        raise ReleaseError('The existing local instance must run the same validated image')
    if needs_clone(plan) and (record.get('validation_contract') != 'baseline-clone-v1'
            or not re.fullmatch(r'newapi-upgrade-[a-f0-9]{12}-web', record.get('container', ''))):
        raise ReleaseError('Only a fresh production-baseline clone can satisfy the upgrade gate')
    baseline = None
    if needs_baseline(plan):
        baseline_path = contained(directory, 'baseline.json')
        if file_hash(baseline_path) != record.get('baseline_manifest_sha256'):
            raise ReleaseError('Baseline manifest changed')
        baseline = json.loads(baseline_path.read_text(encoding='utf-8'))
        if (baseline.get('result') != 'passed' or baseline.get('id') != record.get('baseline_generation')
                or baseline.get('scope') != 'production_schema_pricing_sanitized_samples'
                or baseline.get('production', {}).get('revision') != plan.get('baseline')):
            raise ReleaseError('Baseline provenance does not match the release plan')
    entries = record.get('checks', [])
    for name in plan['checks']:
        matches = [x for x in entries if x.get('name') == name]
        if len(matches) != 1:
            raise ReleaseError('Missing or duplicate evidence: ' + name)
        item = matches[0]
        path = contained(directory, item['file'])
        if item.get('sha256') != file_hash(path):
            raise ReleaseError('Evidence has changed: ' + name)
        proof = json.loads(path.read_text(encoding='utf-8-sig'))
        if proof.get('result') != 'passed' or proof.get('candidate_image_id') != candidate:
            raise ReleaseError('Unverified candidate/check: ' + name)
        if proof.get('input_fingerprint') != check_binding(name, plan):
            raise ReleaseError('Evidence inputs changed: ' + name)
        if baseline and (proof.get('baseline_generation') != record['baseline_generation']
                or proof.get('baseline_manifest_sha256') != record['baseline_manifest_sha256']):
            raise ReleaseError('Check belongs to a different baseline generation: ' + name)
        if name == 'backup':
            archive = proof.get('container_logs') or {}
            files = proof.get('files', {})
            if (not archive.get('container_id') or archive.get('image_id') != proof.get('previous_image_id')
                    or len(archive.get('files', {})) != 4
                    or not {'database.sql', 'data.tar.gz'} <= set(files)
                    or any(files.get(n) != h for n, h in archive.get('files', {}).items())):
                raise ReleaseError('Missing database/data/container audit log backup evidence')
            if any(file_hash(contained(directory, n)) != h for n, h in files.items()):
                raise ReleaseError('Local backup files have changed')
        if name == 'existing_database_upgrade' and (proof.get('container') != record['container']
                or proof.get('clone_owner') != record.get('release_id')
                or proof.get('cloned_from_baseline') is not True
                or proof.get('clone_seed_sha256') != baseline.get('files', {}).get('database.sql')
                or proof.get('previous_image_id') != baseline['production']['web_image']
                or not all(proof.get(k) for k in ('previous_image_id', 'previous_version', 'candidate_version'))):
            raise ReleaseError('Missing real baseline clone upgrade identity')
        if name == 'maintenance_recovery':
            passed = {s['name'] for s in proof.get('scenarios', []) if s.get('result') == 'passed'}
            if not SCENARIOS <= passed or not proof.get('isolated_resources_cleaned'):
                raise ReleaseError('All seven real maintenance recovery scenarios are required')
        if name == 'task_pricing_readiness' and not task_pricing_proof_ok(proof):
            raise ReleaseError('A preview alone cannot prove completed task pricing migration')
    return True


def task_pricing_proof_ok(proof):
    common = (proof.get('task_priority_version') == 1
        and proof.get('preview', {}).get('already_applied') is True
        and proof.get('preview', {}).get('blocked') is False
        and proof.get('preview_options_unchanged') is True
        and proof.get('restart_idempotent') is True
        and proof.get('actor_restored') is True
        and bool(proof.get('after_http', {}).get('cases')))
    if proof.get('migrated_baseline') is True:
        # Baseline already migrated: independent HTTP billing against unchanged
        # migration-target prices, plus a no-op repeat apply.
        return (common and proof.get('provenance_matches_current') is True
            and proof.get('repeat_apply_noop') is True)
    return (common and proof.get('migration_verified') is True
        and proof.get('http_equivalent') is True
        and proof.get('before_http', {}).get('cases') == proof.get('after_http', {}).get('cases'))
