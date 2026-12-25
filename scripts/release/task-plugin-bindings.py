"""Read or move production task plugin bindings (eflow). Executed over SSH stdin.

    python3 - <root> <mysql-container> read
    python3 - <root> <mysql-container> apply '<json spec>'

`read` is read-only: every binding with whether its source is stored, plus
the sources stored for each changed key. `apply` moves bindings from an exact
expected hash to a stored target hash in ONE transaction, compare-and-swap:
any binding that is not at its expected hash, or a target that is not stored
with the right key/version/content, aborts everything (the mysql client stops
at the first failing statement and the open transaction rolls back). The
control revision is bumped so every node refreshes within its poll interval;
one audit_logs row per moved binding records release, plugin and hashes.
No credentials or source text are printed.
"""
import json
from pathlib import Path
import re
import subprocess
import sys
import time
import uuid

HASH = re.compile(r'[a-f0-9]{64}')
KEY = re.compile(r'[a-z0-9-]{1,128}')
VERSION = re.compile(r'[A-Za-z0-9._+-]{1,64}')
RELEASE = re.compile(r'release-[A-Za-z0-9_.-]{1,96}')
ACTIONS = ('task_plugin.binding_upgrade', 'task_plugin.binding_revert')
# Fails the batch (and so the open transaction) when the condition is false.
GUARD = "SELECT IF({cond}, 1, (SELECT 1 UNION ALL SELECT 2)) AS guard_{name}"


def dsn_parts(dsn):
    match = re.fullmatch(r'([^:]+):(.*)@tcp\([^)]+\)/([^?]+)(?:\?.*)?', dsn or '')
    if not match:
        raise RuntimeError('Unsupported DSN')
    return match.groups()


def connection(root):
    config = json.loads((Path(root) / '.rolling/compose.json').read_text())
    env = config['services']['worker']['environment']
    main = dsn_parts(env['SQL_DSN'])
    logs = dsn_parts(env['LOG_SQL_DSN']) if env.get('LOG_SQL_DSN') else main
    return main, logs


def failed_guard(message, statements):
    """Name of the guard statement that stopped the batch, never SQL text."""
    line = re.search(r'at line (\d+)', message)
    if line and 0 < int(line.group(1)) <= len(statements):
        guard = re.search(r'AS guard_(\w+)$', statements[int(line.group(1)) - 1])
        if guard:
            return guard.group(1)
    return None


def mysql(container, parts, statements):
    user, password, database = parts
    if any('\n' in s for s in statements):
        raise RuntimeError('Statements must be single lines')
    args = ['docker', 'exec', '-i', '-e', 'MYSQL_PWD=' + password, container, 'mysql', '-u' + user,
            '--default-character-set=utf8mb4', '--batch', '--raw', '--skip-column-names', database]
    result = subprocess.run(args, input=(';\n'.join(statements) + ';\n').encode(), capture_output=True, timeout=60)
    if result.returncode:
        guard = failed_guard(result.stderr.decode('utf-8', 'replace'), statements)
        raise RuntimeError('Binding change refused by guard ' + guard if guard else 'MySQL statement failed')
    return result.stdout.decode('utf-8')


def quote(value):
    return "'" + str(value).replace('\\', '\\\\').replace("'", "''") + "'"


def read_state(container, parts):
    rows = mysql(container, parts, [
        'SET SESSION MAX_EXECUTION_TIME=5000', 'START TRANSACTION READ ONLY',
        "SELECT 'binding', JSON_OBJECT('channel_id', b.channel_id, 'key', b.`key`, 'version', CAST(b.version AS CHAR),"
        " 'source_hash', b.source_hash, 'enabled', b.enabled = 1, 'stored', s.source_hash IS NOT NULL)"
        " FROM task_plugin_production_bindings b LEFT JOIN task_plugin_source_snapshots s"
        " ON s.source_hash = b.source_hash AND s.`key` = b.`key` AND SHA2(s.source, 256) = b.source_hash ORDER BY b.channel_id",
        "SELECT 'revision', revision FROM task_plugin_controls WHERE id = 1",
        "SELECT 'uploaded', JSON_OBJECT('key', `key`, 'version', CAST(version AS CHAR), 'source_hash', source_hash) FROM task_plugins",
        # Bound channels' public model routing only (no names, keys or endpoints).
        "SELECT 'channel', JSON_OBJECT('id', c.id, 'type', c.type, 'status', c.status, 'models', c.models, 'model_mapping', c.model_mapping)"
        " FROM channels c JOIN task_plugin_production_bindings b ON b.channel_id = c.id ORDER BY c.id",
        'COMMIT'])
    state = {'bindings': [], 'revision': None, 'uploaded': [], 'channels': []}
    for line in rows.splitlines():
        kind, value = line.split('\t', 1)
        if kind == 'binding':
            state['bindings'].append(json.loads(value))
        elif kind == 'revision':
            state['revision'] = int(value)
        elif kind == 'uploaded':
            state['uploaded'].append(json.loads(value))
        elif kind == 'channel':
            state['channels'].append(json.loads(value))
    for row in state['bindings']:
        row['enabled'], row['stored'] = bool(row['enabled']), bool(row['stored'])
    return state


def validate_spec(spec):
    if not RELEASE.fullmatch(spec.get('release', '')) or spec.get('action') not in ACTIONS:
        raise RuntimeError('Invalid binding change request')
    moves = spec.get('moves')
    if not isinstance(moves, list) or not moves or len(moves) > 64:
        raise RuntimeError('Invalid binding change request')
    seen = set()
    for move in moves:
        if (type(move.get('channel_id')) is not int or move['channel_id'] <= 0 or move['channel_id'] in seen
                or not KEY.fullmatch(move.get('key', '')) or not HASH.fullmatch(move.get('from', ''))
                or not HASH.fullmatch(move.get('to', '')) or not VERSION.fullmatch(move.get('to_version', ''))
                or move['from'] == move['to']):
            raise RuntimeError('Invalid binding move')
        seen.add(move['channel_id'])
    return moves


def apply(container, main, logs, spec):
    moves = validate_spec(spec)
    state = read_state(container, main)
    uploaded = {(u['key'], u['version'], u['source_hash']) for u in state['uploaded']}
    now = int(time.time())
    statements = ['SET SESSION MAX_EXECUTION_TIME=10000', 'START TRANSACTION',
                  'SELECT revision FROM task_plugin_controls WHERE id = 1 FOR UPDATE']
    audits = []
    for move in moves:
        channel, key, source, target, version = move['channel_id'], move['key'], move['from'], move['to'], move['to_version']
        statements.append(GUARD.format(name='binding_' + str(channel), cond=(
            '(SELECT COUNT(*) FROM task_plugin_production_bindings WHERE channel_id = %d AND `key` = %s AND source_hash = %s) = 1'
            % (channel, quote(key), quote(source)))))
        statements.append(GUARD.format(name='source_' + str(channel), cond=(
            '(SELECT COUNT(*) FROM task_plugin_source_snapshots WHERE source_hash = %s AND `key` = %s'
            ' AND CAST(version AS CHAR) = %s AND SHA2(source, 256) = %s) = 1' % (quote(target), quote(key), quote(version), quote(target)))))
        # Older binaries resolve factory=1 from their embedded plugin and
        # factory=0 from an uploaded row of the same key/version/hash.
        factory = 0 if (key, version, target) in uploaded else 1
        statements.append('UPDATE task_plugin_production_bindings SET version = %s, source_hash = %s, factory = %d'
                          ' WHERE channel_id = %d AND source_hash = %s' % (quote(version), quote(target), factory, channel, quote(source)))
        event = 'release-' + uuid.uuid4().hex
        params = {'release': spec['release'], 'channel_id': channel, 'key': key, 'from_hash': source,
                  'to_hash': target, 'to_version': version, 'reason': spec.get('reason', '')[:200]}
        content = '%s channel %d %s %s -> %s@%s (%s)' % (
            'Release upgraded' if spec['action'] == ACTIONS[0] else 'Release reverted', channel, key, source[:12], version, target[:12], spec['release'])
        other = json.dumps({'op': {'action': spec['action'], 'params': params}}, ensure_ascii=False, separators=(',', ':'))
        audits.append('INSERT INTO audit_logs (event_id, user_id, username, actor_role, created_at, category, action, token_ref,'
                      ' auth_method, ip, user_agent, method, route, status, success, request_id, content, other) VALUES'
                      ' (%s, 0, %s, 0, %d, %s, %s, %s, %s, %s, %s, %s, %s, 200, 1, %s, %s, %s)' % (
                          quote(event), quote('release'), now, quote('operation'), quote(spec['action']), quote(''),
                          quote('release'), quote(''), quote('release.ps1'), quote('RELEASE'), quote('/release/task-plugin-bindings'),
                          quote(event), quote(content), quote(other)))
    statements.append('UPDATE task_plugin_controls SET revision = revision + 1 WHERE id = 1')
    same_database = logs == main
    if same_database:
        statements += audits
    statements.append('COMMIT')
    mysql(container, main, statements)
    if not same_database:
        # Audit rows live in the log database: written right after commit.
        mysql(container, logs, audits)
    after = read_state(container, main)
    moved = {m['channel_id']: m for m in moves}
    for row in after['bindings']:
        if row['channel_id'] in moved and (row['source_hash'] != moved[row['channel_id']]['to'] or not row['stored']):
            raise RuntimeError('Binding change committed but not observed; inspect channel %d' % row['channel_id'])
    return {'result': 'applied', 'revision_before': state['revision'], 'revision_after': after['revision'],
            'moves': moves, 'audit_logs': len(audits)}


def main(root, container, action, raw=None):
    main_db, log_db = connection(root)
    if action == 'read':
        print(json.dumps(read_state(container, main_db), ensure_ascii=False))
    elif action == 'apply':
        print(json.dumps(apply(container, main_db, log_db, json.loads(raw)), ensure_ascii=False))
    else:
        raise RuntimeError('Unknown action')


if __name__ == '__main__':
    try:
        main(*sys.argv[1:5])
    except Exception as error:
        message = str(error) if isinstance(error, RuntimeError) else type(error).__name__
        sys.exit('Task plugin binding operation failed: ' + message)
