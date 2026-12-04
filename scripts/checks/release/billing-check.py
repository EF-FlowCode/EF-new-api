"""Old vs candidate settlements on the frozen production baseline.

One isolated stack (MySQL, Redis, a local upstream mock and the application
itself, no gateway and no deployment controller): restore the baseline,
settle a fixed set of requests on the old release, replace web and worker with
the candidate (running its migration first for a maintenance plan, exactly
like a release would), settle the same requests again and require identical
charges, plus an unchanged canonical form of every model price. The upstream
is simulated; no supplier is contacted and production is never touched.
"""
from check_paths import REPOSITORY_ROOT, UI_CHECKS
import argparse
import hashlib
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
import uuid

from pricing_equivalence import compare
from release_baseline import rehearsal_user_tier, validation_networks, value_sql
from release_core import source_volume

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--fixtures', type=Path, required=True, help='Directory with database.sql and pricing.json')
parser.add_argument('--old-web', required=True)
parser.add_argument('--old-worker', required=True)
parser.add_argument('--candidate', required=True)
parser.add_argument('--mode', required=True)
parser.add_argument('--evidence-dir', type=Path, required=True)
parser.add_argument('--port', type=int, default=int(os.environ.get('BILLING_PORT') or 31892))
args = parser.parse_args()

PREFIX = 'billing-check-' + uuid.uuid4().hex[:8]
ROOT = Path(tempfile.mkdtemp(prefix=PREFIX + '-', dir=args.evidence_dir))
if os.environ.get('DRILL_ROOT_RECORD'):
    Path(os.environ['DRILL_ROOT_RECORD']).write_text(str(ROOT), encoding='utf-8')
PASSWORD = 'IsolatedBilling' + uuid.uuid4().hex[:12]
MYSQL = PREFIX + '-mysql'
ORIGIN = 'http://127.0.0.1:' + str(args.port)
COMPOSE = ROOT / 'compose.json'
GROUP = '0_Tools_Media'
CASES = [
    ('legacy_multimodal_audio', 'qwen3.5-omni-flash', '/v1/chat/completions'),
    ('default_output_ratio_and_cache', 'gpt-5-codex', '/v1/chat/completions'),
    ('flat_expression_and_cache', 'qwen3.8-omni-flash', '/v1/chat/completions'),
    ('jev_expression_zero_output', 'jev-1.13', '/v1/chat/completions'),
    ('knowledge_embedding', 'qwen3.7-text-embedding', '/v1/embeddings'),
]
PRICE_KEYS = ('ModelPricing', 'ModelRatio', 'CompletionRatio', 'CacheRatio', 'CreateCacheRatio', 'ImageRatio',
              'AudioRatio', 'AudioCompletionRatio', 'BatchInputRatio', 'ModelPrice', 'billing_setting.billing_mode',
              'billing_setting.billing_expr', 'GroupRatio', 'GroupGroupRatio', 'QuotaPerUnit', 'UserUsableGroups',
              'group_ratio_setting.group_special_usable_group', 'AutoGroups', 'DefaultUseAutoGroup')
report = {'scope': 'actual local relay settlements on the production baseline, simulated upstream',
          'prefix': PREFIX, 'mode': args.mode, 'samples': [], 'production_writes': False, 'supplier_requests': 0}
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def save():
    temporary = ROOT / 'billing-matrix.json.tmp'
    temporary.write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding='utf-8')
    os.replace(temporary, ROOT / 'billing-matrix.json')


def log(message):
    print(time.strftime('[%H:%M:%S] ') + message, flush=True)


def run(*argv, timeout=180, input_data=None):
    result = subprocess.run(argv, input=input_data, capture_output=True, timeout=timeout)
    if result.returncode:
        # Every credential here is synthetic; keep the full output privately.
        (ROOT / 'last-command-error.txt').write_bytes(result.stdout + result.stderr)
        raise RuntimeError('isolated command failed: %s exit %d; private error retained' % (argv[0], result.returncode))
    return result.stdout


def compose(*argv, timeout=180):
    return run('docker', 'compose', '-p', PREFIX, '-f', str(COMPOSE), *argv, timeout=timeout)


def sql(statement):
    return run('docker', 'exec', '-i', '-e', 'MYSQL_PWD=' + PASSWORD, MYSQL, 'mysql', '--default-character-set=utf8mb4',
               '-uroot', '--raw', '--batch', '--skip-column-names', 'drill',
               input_data=statement.encode('utf-8')).decode('utf-8').strip()


def image_id(ref):
    return run('docker', 'image', 'inspect', '--format', '{{.Id}}', ref).decode().strip()


def api(path, body=None, method=None, admin=None):
    headers = {'Content-Type': 'application/json', 'New-Api-User': '2'}
    if admin:
        headers['Authorization'] = 'Bearer ' + admin
    request = urllib.request.Request(ORIGIN + path, data=json.dumps(body).encode() if body is not None else None,
                                     headers=headers, method=method)
    with opener.open(request, timeout=10) as response:
        data = json.load(response)
    if not data.get('success'):
        raise RuntimeError('API %s failed: %s' % (path, data.get('message')))
    return data


def wait_api(seconds=90):
    deadline = time.monotonic() + seconds
    while True:
        try:
            api('/api/status')
            api('/api/pricing')
            return
        except (OSError, ValueError, RuntimeError):
            if time.monotonic() > deadline:
                raise
            time.sleep(0.5)


def price_snapshot():
    rows = sql("SELECT `key`,HEX(`value`) FROM options WHERE `key` IN (" + ','.join("'" + k + "'" for k in PRICE_KEYS)
               + ") ORDER BY `key`").splitlines()
    return {key: json.loads(bytes.fromhex(value).decode()) for key, value in (row.split('\t') for row in rows)}


def settle_all(token):
    result = []
    for name, model, endpoint in CASES:
        before = int(sql('SELECT used_quota FROM users WHERE id=2'))
        token_before = int(sql('SELECT used_quota FROM tokens WHERE user_id=2 ORDER BY id DESC LIMIT 1'))
        last = int(sql('SELECT COALESCE(MAX(id),0) FROM logs WHERE user_id=2 AND type=2'))
        body = {'model': model, 'input': 'local-only'} if endpoint.endswith('embeddings') else {
            'model': model, 'messages': [{'role': 'user', 'content': 'local-only'}], 'stream': False}
        request = urllib.request.Request(ORIGIN + endpoint, data=json.dumps(body).encode(),
                                         headers={'Content-Type': 'application/json', 'Authorization': 'Bearer sk-' + token})
        with opener.open(request, timeout=20) as response:
            assert response.status == 200, (name, response.status)
            payload = json.load(response)
            assert ('data' in payload) if endpoint.endswith('embeddings') else ('choices' in payload), name
        rows = []
        for _ in range(40):
            rows = sql("SELECT JSON_OBJECT('id',id,'model',model_name,'input',prompt_tokens,'output',completion_tokens,"
                       "'quota',quota) FROM logs WHERE user_id=2 AND type=2 AND id>" + str(last)).splitlines()
            if rows:
                break
            time.sleep(0.25)
        assert len(rows) == 1, name + ': expected one settled consumption log'
        row = json.loads(rows[0])
        row['case'] = name
        assert row['model'] == model and row['quota'] > 0, row
        after = int(sql('SELECT used_quota FROM users WHERE id=2'))
        token_after = int(sql('SELECT used_quota FROM tokens WHERE user_id=2 ORDER BY id DESC LIMIT 1'))
        assert after - before == token_after - token_before == row['quota'], name + ': wallet/token/log mismatch'
        row['wallet_and_token_match'] = True
        result.append(row)
    return result


def use_release(web, worker, migrate):
    config = json.loads(COMPOSE.read_text(encoding='utf-8'))
    config['services']['web']['image'] = web
    config['services']['worker']['image'] = worker
    config['services']['migrate']['image'] = web
    COMPOSE.write_text(json.dumps(config, indent=2), encoding='utf-8')
    if migrate:
        compose('run', '--rm', '--no-deps', 'migrate', timeout=600)
    compose('up', '-d', '--no-deps', '--force-recreate', 'worker', 'web')
    wait_api()


def archive_logs():
    """Keep the complete application logs of this rehearsal before removal."""
    from release_local import archive_container_logs
    folder = ROOT / 'audit'
    folder.mkdir(exist_ok=True)
    for role in ('web', 'worker'):
        name = PREFIX + '-' + role
        if run('docker', 'ps', '-aq', '--filter', 'name=^/' + name + '$').strip():
            archive_container_logs(folder, name)
    (folder / 'database.sql').write_bytes(run('docker', 'exec', '-e', 'MYSQL_PWD=' + PASSWORD, MYSQL, 'mysqldump',
        '-uroot', '--single-transaction', '--hex-blob', '--set-gtid-purged=OFF', 'drill', timeout=300))


def main():
    with socket.socket() as probe:
        probe.bind(('127.0.0.1', args.port))
    env = {'SQL_DSN': 'root:' + PASSWORD + '@tcp(mysql:3306)/drill?charset=utf8mb4&parseTime=True&loc=Local',
           'REDIS_CONN_STRING': 'redis://redis:6379', 'SESSION_SECRET': 'isolated-billing-session',
           'BATCH_UPDATE_ENABLED': 'false', 'CHANNEL_UPSTREAM_MODEL_UPDATE_TASK_ENABLED': 'false',
           'SQL_MAX_OPEN_CONNS': '10', 'SQL_MAX_IDLE_CONNS': '3', 'SYNC_FREQUENCY': '1', 'TZ': 'Asia/Shanghai'}
    def app(role, image, **extra):
        return dict({'image': image, 'container_name': PREFIX + '-' + role, 'restart': 'no',
                     'environment': dict(env, DEPLOYMENT_ROLE=role, NODE_TYPE='slave' if role == 'web' else 'master',
                                         NODE_NAME=PREFIX + '-' + role),
                     'networks': ['runtime'], 'volumes': ['app-data:/data']}, **extra)
    config = {'services': {
        'mysql': {'image': 'mysql:8.4.8', 'container_name': MYSQL, 'networks': {'runtime': {'aliases': ['mysql']}},
                  'environment': {'MYSQL_ROOT_PASSWORD': PASSWORD, 'MYSQL_DATABASE': 'drill'},
                  'volumes': ['mysql-data:/var/lib/mysql']},
        'redis': {'image': 'redis:7-alpine', 'container_name': PREFIX + '-redis', 'networks': {'runtime': {'aliases': ['redis']}}},
        'upstream': {'image': 'node:20-bookworm', 'container_name': PREFIX + '-upstream', 'init': True,
                     'command': ['node', '/src/scripts/checks/fixtures/billing-test-upstream.cjs'],
                     'networks': {'runtime': {'aliases': ['upstream']}}, 'volumes': ['check-source:/src:ro']},
        'web': app('web', args.old_web, networks=['runtime', 'front'], ports=['127.0.0.1:%d:3000' % args.port]),
        'worker': app('worker', args.old_worker),
        'migrate': app('migrate', args.old_web)},
        'networks': validation_networks({'runtime': {'name': PREFIX + '-runtime', 'internal': True},
                                         'front': {'name': PREFIX + '-front'}}),
        'volumes': {'mysql-data': {}, 'app-data': {},
                    'check-source': {'external': True, 'name': source_volume()}}}
    COMPOSE.write_text(json.dumps(config, indent=2), encoding='utf-8')
    log('BILLING_CHECK_ROOT ' + str(ROOT))
    compose('up', '-d', 'mysql', 'redis', 'upstream')
    deadline = time.monotonic() + 120
    while True:
        try:
            sql('SELECT 1')
            break
        except RuntimeError:
            if time.monotonic() > deadline:
                raise
            time.sleep(1)
    run('docker', 'exec', '-i', '-e', 'MYSQL_PWD=' + PASSWORD, MYSQL, 'mysql', '-uroot', 'drill',
        input_data=(args.fixtures / 'database.sql').read_bytes(), timeout=600)
    fixture = json.loads((args.fixtures / 'pricing.json').read_text(encoding='utf-8-sig'))
    for key, value in fixture.items():
        sql("INSERT INTO options (`key`,`value`) VALUES ('" + key + "',CONVERT(0x" + value.encode().hex()
            + " USING utf8mb4)) ON DUPLICATE KEY UPDATE `value`=VALUES(`value`)")
    tier = rehearsal_user_tier(fixture, GROUP)
    sql("INSERT INTO users(id,username,password,display_name,role,status,quota,`group`,aff_code,setting) VALUES "
        "(2,'billing_check','!disabled','Billing Check',100,1,100000000," + value_sql(tier) + ",'billing-check','{}')")
    # Baselines with scoped access tokens get a temporary nap_ token; older
    # baselines fall back to the legacy per-user access token.
    if sql("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() "
           "AND table_name='user_access_tokens'") != '0':
        admin = 'nap_' + os.urandom(22).hex()[:43]
        scopes = json.dumps(json.loads((UI_CHECKS / 'release-pat-scopes.json').read_text(encoding='utf-8')))
        now = int(time.time())
        sql("INSERT INTO user_access_tokens (user_id,name,token_hash,token_hint,scopes,expires_at,last_used_at,"
            "last_used_ip,created_at) VALUES (2,'__billing_check','" + hashlib.sha256(admin.encode()).hexdigest()
            + "','" + admin[-4:] + "','" + scopes.replace("'", "''") + "'," + str(now + 7200) + ",0,''," + str(now) + ")")
    else:
        admin = os.urandom(16).hex()
        sql("UPDATE users SET access_token='" + admin + "' WHERE id=2")
    report['images'] = {'old_web': image_id(args.old_web), 'old_worker': image_id(args.old_worker),
                        'candidate': image_id(args.candidate)}
    log('OLD release starting')
    use_release(args.old_web, args.old_worker, migrate=True)
    api('/api/channel/', {'mode': 'single', 'channel': {
        'type': 1, 'name': 'billing-check-mock', 'key': 'no-external-key', 'base_url': 'http://upstream:8080',
        'models': ','.join(case[1] for case in CASES), 'group': GROUP, 'status': 1, 'priority': 999999}}, admin=admin)
    api('/api/token/', {'name': 'billing-check', 'remain_quota': 50000000, 'expired_time': -1, 'group': GROUP}, admin=admin)
    # Web refreshes the shared channel cache once per SYNC_FREQUENCY second.
    time.sleep(2.5)
    token = sql('SELECT `key` FROM tokens WHERE user_id=2 ORDER BY id DESC LIMIT 1')
    prices = price_snapshot()
    report['old'] = settle_all(token)
    save()
    log('OLD settled: ' + json.dumps([[r['case'], r['quota']] for r in report['old']]))
    compose('stop', '--timeout', '60', 'web', 'worker', timeout=180)
    maintenance = args.mode == 'maintenance'
    log('CANDIDATE starting' + (' after its migration' if maintenance else ''))
    use_release(args.candidate, args.candidate, migrate=maintenance)
    time.sleep(2.5)
    report['new'] = settle_all(token)
    for old, new in zip(report['old'], report['new']):
        report['samples'].append({'case': old['case'], 'model': old['model'], 'input': old['input'],
                                  'output': old['output'], 'old_quota': old['quota'], 'new_quota': new['quota'],
                                  'delta': new['quota'] - old['quota'], 'wallet_token_logs_match': True,
                                  'equal': all(old[k] == new[k] for k in ('case', 'model', 'input', 'output', 'quota'))})
    save()
    assert all(row['equal'] for row in report['samples']), 'Old/new settlement differs; see billing-matrix.json'
    migrated = price_snapshot()
    assert migrated['GroupRatio'] == prices['GroupRatio'] and migrated['GroupGroupRatio'] == prices['GroupGroupRatio']
    report['all_model_pricing'] = compare(prices, migrated)
    report.update(result='passed', candidate_image_id=report['images']['candidate'],
                  old_image_id=report['images']['old_web'],
                  protected_pricing_models=len(migrated['ModelPricing']['models']))
    save()
    log('BILLING_CHECK_PASSED ' + json.dumps([[s['case'], s['old_quota'], s['new_quota']] for s in report['samples']]))


try:
    main()
except BaseException as error:
    report.update(result='failed', error_type=type(error).__name__, error=str(error)[:2000])
    save()
    raise
finally:
    cleaned = True
    # Stop the application first; MySQL keeps running for the audit dump.
    for step in (lambda: compose('stop', '--timeout', '60', 'web', 'worker', timeout=180), archive_logs,
                 lambda: compose('down', '--volumes', '--remove-orphans', timeout=180)):
        try:
            step()
        except Exception as error:
            cleaned = False
            print('Cleanup step failed: ' + type(error).__name__ + ': ' + str(error)[:300], flush=True)
    report['isolated_resources_cleaned'] = cleaned
    save()
