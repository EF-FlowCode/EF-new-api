const assert = require('node:assert/strict');

// Production channel IDs are scrubbed from the migration audit. Match by
// model/plugin, and only collapse duplicates when no distinct contract is lost.
module.exports = function attachBindings(recorded, bound) {
  const entries = [], reconciled = [];
  const groups = new Map();
  for (const entry of recorded) {
    const key = JSON.stringify([entry.model, entry.plugin]);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(entry);
  }
  for (const group of groups.values()) {
    const {model, plugin, status, rule} = group[0];
    const bindings = bound.filter(b => b.key === plugin);
    const channels = bindings.filter(b => b.id != null && b.models.split(',').includes(model));
    const mismatch = 'Clone bindings do not explain migration entries for ' + model;
    assert(channels.length > 0, mismatch);
    assert.equal(new Set(bindings.map(b => b.channel_id)).size, bindings.length, mismatch);
    if (channels.length !== group.length) {
      const orphaned = bindings.filter(b => b.id == null);
      assert.equal(channels.length + orphaned.length, group.length, mismatch);
      assert.equal(status, 'follows_model_price', mismatch);
      assert.equal(rule.upstream_model, model, mismatch);
      assert.match(channels[0].source_hash, /^[a-f0-9]{64}$/);
      for (const entry of group) {
        assert.equal(entry.status, status, mismatch);
        assert.deepEqual(entry.rule, rule, mismatch);
      }
      for (const binding of [...channels, ...orphaned]) {
        assert.equal(binding.source_hash, channels[0].source_hash, mismatch);
        // MySQL returns VARBINARY versions as distinct buffers.
        assert.deepEqual(binding.version, channels[0].version, mismatch);
        const mapping = JSON.parse(binding.model_mapping || '{}');
        assert(!Object.hasOwn(mapping, model) || mapping[model] === model, mismatch);
      }
      reconciled.push({model, plugin, recorded: group.length, tested: channels.length,
        orphaned: orphaned.map(b => b.channel_id)});
    }
    channels.forEach((ch, i) => entries.push({...group[i], channel_id: ch.channel_id}));
  }
  return {entries, reconciled};
};
