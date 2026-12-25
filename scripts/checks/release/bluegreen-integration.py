"""Blue-green rehearsal of the deployment controller; host orchestration, Docker assertions.

A self-test of rolling-deploy.py: it runs when the controller or this rehearsal
changes, not once per application release. On an isolated copy of the frozen
production baseline it switches old -> candidate with a long-lived SSE request
and an old browser tab open, hands the worker over, drains the old slot,
rolls back, and checks that retained static assets stay complete and served.

The probe (scripts/checks/ui/bluegreen-probe.cjs) runs inside the isolated
network and is driven stage by stage: each `stage()` call returns when the
probe reaches its next checkpoint or fails, so no stage depends on a guessed
duration.
"""
from check_paths import RELEASE_SCRIPTS, REPOSITORY_ROOT, UI_CHECKS, FIXTURES
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import time
import bcrypt

REPO = REPOSITORY_ROOT
from release import Release, read, save
from release_baseline import require_current, verify_files, rehearsal_user_tier, value_sql
from release_core import digest, file_hash

STAGE_HANG_GUARD = 1200  # seconds; only catches a hung probe, never paces one
release_directory = Path(sys.argv[1]).resolve(strict=True)
# Worktrees may share the private directory via a Windows junction. Compare
# canonical paths on both sides and still require a direct child of that root.
if release_directory.parent != (REPO / '.releases').resolve(strict=True):
    raise RuntimeError('Expected a private release directory')
release = Release(read(REPO / '.releases/config.json'), release_directory.name)
release.assert_inputs()
require_current(release)
state = release.state
generation = REPO / '.releases/baselines' / state['baseline_generation']
baseline = read(generation / 'manifest.json')
verify_files(generation, baseline)
password = secrets.token_hex(20)
os.environ['DRILL_PASSWORD'] = password
os.environ['DRILL_PASSWORD_HASH'] = bcrypt.hashpw(password.encode(), bcrypt.gensalt()).decode()
sys.argv = ['maintenance-integration', '--fixtures', str(release.directory / 'fixtures'),
            '--old-web', state['old_web_image'], '--old-worker', state['baseline_state']['worker_image'],
            '--old-contract', state['baseline_state']['contract'], '--candidate', state['candidate_image_id'],
            '--evidence-dir', str(release_directory)]
# The maintenance rehearsal module provides the isolated stack definition only;
# none of its scenarios run here.
spec = importlib.util.spec_from_file_location('drill', REPO / 'scripts/checks/release/maintenance-integration.py')
m = importlib.util.module_from_spec(spec)
os.environ['DRILL_PORT_BASE'] = '31894'  # maintenance drill uses 31890-31891, billing 31892
os.environ.pop('DRILL_ROOT_RECORD', None)
spec.loader.exec_module(m)
root, deploy = m.ROOT, m.deployment
print('EVIDENCE ' + str(root), flush=True)
save(release_directory / 'bluegreen-rehearsal.json', {'directory': str(root)})
runner = m.PREFIX + '-probe'
volume = m.PREFIX + '-probe-files'
old_worker_image = m.image_id(state['baseline_state']['worker_image'])
candidate = state['candidate_image_id']
# Exercise the worker handoff whenever there is a different image to hand to.
handoff = candidate != old_worker_image
report = {'result': 'running', 'candidate_image_id': candidate,
          'old_web_image': state['old_web_image'], 'old_worker_image': old_worker_image,
          'baseline_generation': baseline['id'], 'baseline_manifest_sha256': file_hash(generation / 'manifest.json'),
          'production_writes': False, 'deployment_script_sha256': file_hash(REPO / 'scripts/release/rolling-deploy.py'),
          'harness_sha256': file_hash(Path(__file__)), 'probe_sha256': file_hash(UI_CHECKS / 'bluegreen-probe.cjs'),
          'worker_handoff': handoff, 'stages': []}
save(root / 'bluegreen-report.json', report)
process = None


def worker_identity():
    info = deploy.inspect(deploy.name('worker'))
    return {'id': info['Id'], 'image': info['Image'], 'started': info['State']['StartedAt'], 'running': info['State']['Running']}


def stage(signal, expected):
    """Send one signal; return when the probe reaches `expected` (or raise its error)."""
    result = subprocess.run(['docker', 'exec', runner, 'node', '/work/stage.cjs', signal],
                            capture_output=True, timeout=STAGE_HANG_GUARD)
    try:
        answer = json.loads(result.stdout.decode('utf-8') or '{}')
    except ValueError:
        answer = {'error': result.stdout.decode('utf-8', 'replace')[-2000:]}
    report['stages'].append({'signal': signal, 'answer': answer.get('reached') or 'error'})
    if result.returncode or answer.get('reached') != expected:
        raise RuntimeError('Probe failed after "%s": %s' % (signal, (answer.get('error') or json.dumps(answer))[:2000]))


def static_location_pattern():
    config = m.rolling.nginx_config('probe')
    found = re.findall(r'location ~ "(\^/\(static\|assets\)/[^"]+)"', config)
    if len(found) != 1:
        raise RuntimeError('Cannot locate the retained static asset route in nginx_config')
    return re.compile(found[0])


def verify_retained_assets(manifests):
    """Every asset of both images is on the gateway's disk with its exact hash,
    and the gateway routes its URL to the retained copy, not the application."""
    pattern = static_location_pattern()
    directory = deploy.directory / 'nginx/retained-assets'
    assets = {}
    for manifest in manifests:
        assets.update(manifest['assets'])
    unrouted = [name for name in assets if not pattern.search('/' + name)]
    if unrouted:
        raise RuntimeError('Assets the gateway would not serve from its retained copy: ' + ', '.join(unrouted[:5]))
    bad = []
    for name, expected in assets.items():
        path = directory / name
        if not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest() != expected:
            bad.append(name)
    if bad:
        raise RuntimeError('Retained assets missing or changed: ' + ', '.join(bad[:5]))
    return {'files': len(assets), 'all_present_and_hash_equal': True, 'all_routed_to_retained_copy': True}


try:
    m.run('docker', 'volume', 'create', volume)
    m.infra['services']['upstream']['volumes'] = [{'type': 'volume', 'source': 'probe-files', 'target': '/work', 'read_only': True}]
    m.infra['services']['upstream']['command'] = ['node', '/work/upstream.cjs']
    m.infra['services']['upstream']['init'] = True
    m.infra['volumes']['probe-files'] = {'external': True, 'name': volume}
    # Copy files before starting the fixture upstream.
    m.run('docker', 'create', '--name', runner, '-v', volume + ':/work', '--network', 'none',
          'new-api-release-ui:pw1.66.0', 'tail', '-f', '/dev/null')
    m.run('docker', 'cp', str(FIXTURES / 'rolling-test-upstream.cjs'), runner + ':/work/upstream.cjs')
    m.run('docker', 'cp', str(UI_CHECKS / 'bluegreen-probe.cjs'), runner + ':/work/probe.cjs')
    m.run('docker', 'cp', str(UI_CHECKS / 'bluegreen-stage.cjs'), runner + ':/work/stage.cjs')
    m.rolling.atomic_json(m.infra_path, m.infra)
    m.rolling.atomic_json(deploy.compose_path, m.baseline_config)
    deploy.state = dict(m.baseline_state)
    deploy.save()
    deploy.write_route('blue')
    m.run('docker', 'compose', '-f', str(m.infra_path), 'up', '-d', timeout=180)
    for _ in range(90):
        try:
            m.sql('SELECT 1')
            break
        except RuntimeError:
            time.sleep(1)
    else:
        raise RuntimeError('Rehearsal MySQL did not start')
    m.run('docker', 'exec', '-i', '-e', 'MYSQL_PWD=' + m.PASSWORD, m.MYSQL, 'mysql', '-uroot', 'drill',
          input_data=(generation / 'database.sql').read_bytes(), timeout=600)
    restored = {}
    for table in m.sql('SHOW TABLES').splitlines():
        rows = m.sql('SELECT * FROM `' + table + '`').splitlines()
        restored[table] = {'rows': len(rows), 'sha256': digest(sorted(rows))}
    if restored != baseline['fingerprint']:
        raise RuntimeError('Restored data differs from frozen baseline')
    report['baseline_data_verified'] = True
    deploy.compose('create', 'blue', 'worker')
    m.run('docker', 'run', '--rm', '-i', '--network', 'none', '--volumes-from', deploy.name('blue'),
          '--entrypoint', 'tar', state['old_web_image'], '-xzf', '-', '-C', '/data',
          input_data=(generation / 'data.tar.gz').read_bytes())
    tier = rehearsal_user_tier(read(release.directory / 'fixtures/pricing.json'), '0_Tools_Media')
    m.sql("INSERT INTO users(id,username,password,display_name,role,status,quota,`group`,aff_code,setting) VALUES (2,'local_drill'," +
          value_sql(os.environ['DRILL_PASSWORD_HASH']) + ",'Local Drill',100,1,10000000," + value_sql(tier) + ",'bluegreen-drill','{}')")
    deploy.compose('up', '-d', '--no-deps', 'worker', 'blue')
    deploy.ready('worker')
    deploy.ready('blue')
    deploy.compose('up', '-d', '--no-deps', 'gateway')
    m.wait_api()
    report['worker_before'] = worker_identity()
    config = {'origin': 'http://' + deploy.name('gateway') + ':3000', 'blue': deploy.name('blue'), 'green': deploy.name('green'),
              'mysql': {'host': m.MYSQL, 'user': 'root', 'password': m.PASSWORD, 'database': 'drill'}, 'password': password,
              'upstream': 'http://upstream:8080', 'candidate_image_id': candidate}
    save(root / 'probe-input.json', config)
    m.run('docker', 'cp', str(root / 'probe-input.json'), runner + ':/work/input.json')
    # Recreate only our unstarted copy helper on the isolated runtime network.
    m.run('docker', 'rm', runner)
    m.run('docker', 'create', '--init', '--name', runner, '-v', volume + ':/work', '--network', m.network,
          'new-api-release-ui:pw1.66.0', 'tail', '-f', '/dev/null')
    m.run('docker', 'start', runner)
    with (root / 'probe.log').open('wb') as output:
        process = subprocess.Popen(['docker', 'exec', '-e', 'NODE_PATH=/opt/release-ui/node_modules', runner,
                                    'node', '/work/probe.cjs'], stdout=output, stderr=subprocess.STDOUT)
        stage('start', 'ready')
        print('OLD READY; switching via production Deployment.deploy', flush=True)
        deploy.wait = 2
        deploy.save(previous_release={'revision': 'baseline', 'worker_image': old_worker_image})
        deploy.deploy(None, candidate)
        if not deploy.running('blue') or deploy.state['pending_cleanup'] != 'blue':
            raise RuntimeError('Old in-flight request was not retained')
        if worker_identity() != report['worker_before']:
            raise RuntimeError('Worker identity changed during the web switch')
        report['coexistence_worker_unchanged'] = True
        if handoff:
            # The old web still serves the open SSE request; the worker handoff
            # must neither interrupt it nor run two workers at once.
            deploy.wait = 120
            deploy.handoff_worker(candidate)
            deploy.wait = 2
            after = worker_identity()
            if after['image'] != candidate or not after['running'] or after['id'] == report['worker_before']['id']:
                raise RuntimeError('Worker handoff did not start the candidate worker')
            if deploy.state['worker_image'] != candidate or deploy.state['phase'] != 'stable':
                raise RuntimeError('Worker handoff state was not committed')
            report['worker_handoff_candidate'] = after
        manifests = [read(p) for p in (deploy.directory / 'nginx/asset-manifests').glob('*.json')]
        if {p['image'] for p in manifests} != {state['old_web_image'], candidate}:
            raise RuntimeError('Both image asset inventories are required')
        save(root / 'asset-manifests.json', manifests)
        m.run('docker', 'cp', str(root / 'asset-manifests.json'), runner + ':/work/asset-manifests.json')
        report['asset_manifests_sha256'] = file_hash(root / 'asset-manifests.json')
        stage('switched', 'validated')
        deploy.wait = 25
        deploy.cleanup()
        report['old_web_drained'] = not deploy.running('blue')
        if not report['old_web_drained']:
            raise RuntimeError('Old web failed to drain')
        report['retained_after_old_web_stopped'] = verify_retained_assets(manifests)
        stage('drained', 'ready-rollback')
        deploy.wait = 120
        deploy.rollback()
        deploy.wait = 25
        report['candidate_web_drained_on_rollback'] = not deploy.running('green')
        if not report['candidate_web_drained_on_rollback']:
            raise RuntimeError('Candidate web did not drain after rollback')
        if handoff:
            restored = worker_identity()
            if restored['image'] != old_worker_image or not restored['running']:
                raise RuntimeError('Rollback did not return the worker to the previous release')
            report['worker_rolled_back'] = restored
        report['retained_after_candidate_stopped'] = verify_retained_assets(manifests)
        stage('rolled-back', 'done')
        if process.wait(timeout=120) != 0:
            raise RuntimeError('Probe exited with an error after reporting success; inspect probe.log')
    m.run('docker', 'cp', runner + ':/work/output', str(root / 'browser'))
    probe = read(root / 'browser/report.json')
    if probe['result'] != 'passed':
        raise RuntimeError('Blue-green browser/API assertions did not pass')
    report.update(probe=probe, worker_after=worker_identity(), result=probe['result'])
    if handoff:
        if report['worker_after']['image'] != old_worker_image or not report['worker_after']['running']:
            raise RuntimeError('Worker is not back on the previous release after rollback')
    elif report['worker_after'] != report['worker_before']:
        raise RuntimeError('Worker changed during cleanup/rollback')
    require_current(release)
    release.assert_inputs()
    report['production_source_rechecked'] = True
    save(root / 'bluegreen-report.json', report)
    save(release_directory / 'bluegreen-compatibility-report.json', report)
    print('RESULT ' + report['result'], flush=True)
except BaseException as error:
    report.update(result='failed', error_type=type(error).__name__, error=str(error)[:4000])
    save(root / 'bluegreen-report.json', report)
    subprocess.run(['docker', 'cp', runner + ':/work/output', str(root / 'browser')], capture_output=True)
    raise
finally:
    # Stop the probe first, so a failure is never followed by the probe
    # reporting errors caused by the stack shutting down underneath it.
    # Keep this independent clone, its volumes and logs for review, stopped.
    for stop in (lambda: m.run('docker', 'stop', '-t', '5', runner, timeout=60),
                 lambda: deploy.compose('stop', timeout=160),
                 lambda: m.run('docker', 'compose', '-f', str(m.infra_path), 'stop', timeout=120)):
        try:
            stop()
        except Exception as error:
            print('Could not stop retained resource: ' + type(error).__name__, flush=True)
    if process and process.poll() is None:
        process.wait(timeout=30)
    print('Retained isolated resources (stopped): ' + m.PREFIX, flush=True)
