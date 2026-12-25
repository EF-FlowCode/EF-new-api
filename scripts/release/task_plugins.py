"""Task plugin changes in a release (eflow): plan, billing replay, binding moves.

Production bindings run the stored source they pin (task_plugin_source_snapshots);
a release that changes plugins/tasks/<key>/plugin.js never changes what they run
by itself. This module decides, per changed plugin, whether bound channels may
follow the candidate source after the traffic switch:

- equivalent: recorded upstream samples replayed through the bound and the
  candidate source give identical usage, task results, provider ratios and
  priced amount/quota under current pricing -> upgraded automatically;
- different: upgraded only when the release names it (-AcceptPluginChange);
- blocked: never upgraded (removed, does not compile, invalidates pricing).

Pure planning and evaluation; Docker/SSH access is passed in by the caller.
"""
import hashlib
import json
import re
import subprocess

PLUGIN_SOURCE = re.compile(r'plugins/tasks/([a-z0-9-]+)/plugin\.js')
HASH = re.compile(r'[a-f0-9]{64}')
VERDICTS = ('equivalent', 'different', 'blocked')


class PluginReleaseError(RuntimeError):
    pass


def changed_plugins(paths):
    keys = set()
    for path in paths:
        match = PLUGIN_SOURCE.fullmatch(path)
        if match:
            keys.add(match.group(1))
    return sorted(keys)


def parse_accepted(value):
    """`-AcceptPluginChange doubao,kling` -> ['doubao', 'kling']."""
    if not value:
        return []
    keys = sorted({part.strip() for part in str(value).split(',') if part.strip()})
    for key in keys:
        if not re.fullmatch(r'[a-z0-9-]{1,128}', key):
            raise PluginReleaseError('Invalid plugin key in -AcceptPluginChange: ' + key)
    return keys


def plan_section(changed, accepted, bindings=None):
    """The task_plugins block of a release plan; bindings come from production."""
    unknown = sorted(set(accepted) - set(changed))
    if unknown:
        raise PluginReleaseError('-AcceptPluginChange names plugins this release does not change: ' + ', '.join(unknown))
    section = {'changed': list(changed), 'accepted': list(accepted)}
    if bindings is not None:
        affected = [{k: b[k] for k in ('channel_id', 'key', 'version', 'source_hash', 'enabled', 'stored') if k in b}
                    for b in bindings if b['key'] in changed]
        section['affected_bindings'] = sorted(affected, key=lambda b: b['channel_id'])
    return section


def git_blob(root, revision, key):
    result = subprocess.run(['git', 'show', revision + ':plugins/tasks/' + key + '/plugin.js'], cwd=root, capture_output=True)
    return result.stdout if result.returncode == 0 else None


def source_by_hash(root, key, checksum, revisions=()):
    """Reviewed Git blob of plugins/tasks/<key>/plugin.js with this SHA-256.

    Tries the given revisions first, then the file's whole history: a binding
    may pin an older reviewed version (not upgraded, or rolled back).
    """
    if not re.fullmatch(r'[a-z0-9-]+', key) or not HASH.fullmatch(checksum):
        raise PluginReleaseError('Invalid plugin source identity')
    candidates = list(revisions)
    history = subprocess.run(['git', 'log', '--format=%H', '--all', '--', 'plugins/tasks/' + key + '/plugin.js'],
                             cwd=root, capture_output=True)
    if history.returncode == 0:
        candidates += history.stdout.decode().split()
    seen = set()
    for revision in candidates:
        if revision in seen:
            continue
        seen.add(revision)
        blob = git_blob(root, revision, key)
        if blob is not None and hashlib.sha256(blob).hexdigest() == checksum:
            return blob.decode('utf-8')
    return None


def replay_input(root, changed, baseline_revision, bindings, channels, pricing, bound_sources=None):
    """Input of cmd/plugin-equivalence for every changed plugin.

    Each distinct bound hash of a changed plugin is compared with the
    candidate; an unbound plugin is compared with the baseline revision for
    information only. bound_sources maps hash -> source when already resolved.
    """
    bound_sources = bound_sources or {}
    plugins, missing = [], []
    for key in changed:
        candidate = (root / 'plugins/tasks' / key / 'plugin.js')
        new = candidate.read_text(encoding='utf-8') if candidate.exists() else ''
        hashes = sorted({b['source_hash'] for b in bindings if b['key'] == key})
        if not hashes:
            old = git_blob(root, baseline_revision, key)
            plugins.append({'key': key, 'old': old.decode('utf-8') if old else '', 'new': new})
            continue
        for checksum in hashes:
            source = bound_sources.get(checksum) or source_by_hash(root, key, checksum, [baseline_revision])
            if source is None:
                missing.append(key + '@' + checksum[:12])
                continue
            plugins.append({'key': key, 'old': source, 'new': new})
    if missing:
        raise PluginReleaseError('Bound plugin source is not a reviewed Git blob: ' + ', '.join(missing) +
                                 '; cannot replay it, no source is substituted')
    return {'plugins': plugins, 'pricing': pricing,
            'channels': [{k: c.get(k) for k in ('id', 'type', 'status', 'models', 'model_mapping')} for c in channels],
            'bindings': [{k: b.get(k) for k in ('channel_id', 'key', 'version', 'source_hash', 'enabled')} for b in bindings]}


def evaluate(report, changed, accepted, bindings):
    """(passed, upgrades, problems) for a replay report.

    upgrades: per key, the bound hashes that may move and the target. Unbound
    plugins never block. A different plugin passes only when accepted; a
    blocked one never passes.
    """
    bound = {b['key'] for b in bindings}
    upgrades, problems = {}, []
    seen = {}
    for entry in report.get('plugins', []):
        key, verdict = entry.get('key'), entry.get('verdict')
        if key not in changed or verdict not in VERDICTS:
            raise PluginReleaseError('Malformed plugin replay report')
        seen.setdefault(key, []).append(verdict)
        if key not in bound:
            continue
        reasons = '; '.join(entry.get('reasons') or [])
        if verdict == 'blocked':
            problems.append('%s@%s 不能升级：%s' % (key, (entry.get('old_hash') or '')[:12], reasons))
            continue
        if verdict == 'different' and key not in accepted:
            problems.append('%s@%s 计费回放不一致，需显式 -AcceptPluginChange %s：%s' % (
                key, (entry.get('old_hash') or '')[:12], key, reasons))
            continue
        if not entry.get('old_hash') or not entry.get('new_hash') or not entry.get('new_version'):
            raise PluginReleaseError('Malformed plugin replay report')
        if entry['old_hash'] == entry['new_hash']:
            continue
        item = upgrades.setdefault(key, {'key': key, 'from': [], 'to': entry['new_hash'], 'to_version': entry['new_version'],
                                         'verdict': verdict})
        if item['to'] != entry['new_hash']:
            raise PluginReleaseError('Inconsistent candidate source for ' + key)
        item['from'].append(entry['old_hash'])
        if verdict == 'different':
            item['verdict'] = 'different'
    for key in changed:
        if key in bound and key not in seen:
            problems.append(key + ' 没有回放结果')
    for item in upgrades.values():
        item['from'] = sorted(set(item['from']))
    return not problems, sorted(upgrades.values(), key=lambda u: u['key']), problems


def binding_moves(upgrades, live_bindings):
    """Moves for live bindings still at a compared hash; others are reported."""
    moves, skipped = [], []
    by_key = {u['key']: u for u in upgrades}
    for b in live_bindings:
        upgrade = by_key.get(b['key'])
        if not upgrade:
            continue
        if b['source_hash'] == upgrade['to']:
            continue
        if b['source_hash'] not in upgrade['from']:
            skipped.append(b['channel_id'])
            continue
        moves.append({'channel_id': b['channel_id'], 'key': b['key'], 'from': b['source_hash'], 'from_version': b['version'],
                      'to': upgrade['to'], 'to_version': upgrade['to_version']})
    return sorted(moves, key=lambda m: m['channel_id']), sorted(skipped)


def revert_moves(moves):
    return [{'channel_id': m['channel_id'], 'key': m['key'], 'from': m['to'], 'from_version': m['to_version'],
             'to': m['from'], 'to_version': m['from_version']} for m in moves]


def summary_lines(report, accepted, bound_keys, color=False):
    red, reset = ('\033[31m', '\033[0m') if color else ('', '')
    lines = []
    for entry in report.get('plugins', []):
        key, verdict = entry['key'], entry['verdict']
        label = {'equivalent': '一致', 'different': '不一致', 'blocked': '不可升级'}[verdict]
        bound = key in bound_keys
        text = '插件 %s %s@%s -> %s@%s：%s%s' % (key, entry.get('old_version') or '-', (entry.get('old_hash') or '-')[:12],
                                              entry.get('new_version') or '-', (entry.get('new_hash') or '-')[:12], label,
                                              '' if bound else '（无生产绑定，仅供参考）')
        if bound and (verdict == 'blocked' or verdict == 'different' and key not in accepted):
            text = red + text + ('；需 -AcceptPluginChange ' + key if verdict == 'different' else '') + reset
        lines.append(text)
        for reason in entry.get('reasons') or []:
            lines.append('    ' + reason)
        for note in entry.get('notes') or []:
            lines.append('    说明（不影响判定）：' + note)
        for meta in entry.get('meta') or []:
            lines.append('    meta.%s 变化' % meta['field'])
    return lines
