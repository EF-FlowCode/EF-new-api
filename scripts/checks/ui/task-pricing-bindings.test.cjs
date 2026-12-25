const assert = require('node:assert/strict');
const attach = require('./task-pricing-bindings.cjs');

const entry = {model: 'm', plugin: 'p', status: 'follows_model_price',
  rule: {upstream_model: 'm', unit_price: 0.36}};
const live = {channel_id: 1, key: 'p', id: 1, models: 'x,m', version: Buffer.from('v'), source_hash: 'a'.repeat(64)};
const other = {...live, channel_id: 2, id: 2};
const orphan = {...other, id: null, models: null, version: Buffer.from('v')};
const recorded = [entry, entry];
assert.deepEqual(attach(recorded, [live, other]).entries.map(e => e.channel_id), [1, 2]);
const result = attach(recorded, [orphan, live]);
assert.deepEqual(result.entries, [{...entry, channel_id: 1}]);
assert.deepEqual(result.reconciled, [{model: 'm', plugin: 'p', recorded: 2, tested: 1, orphaned: [2]}]);
for (const bindings of [
  [orphan], [live], [live, live], [live, {...other, models: 'x'}],
  [live, {...orphan, key: 'q'}], [live, {...orphan, source_hash: 'b'.repeat(64)}],
  [live, {...orphan, version: Buffer.from('v2')}], [{...live, model_mapping: '{"m":"x"}'}, orphan],
]) assert.throws(() => attach(recorded, bindings), assert.AssertionError);
assert.throws(() => attach([entry], [live, other]), assert.AssertionError);
assert.throws(() => attach([entry, {...entry, status: 'converted_to_follow'}], [live, orphan]), assert.AssertionError);
assert.throws(() => attach([entry, {...entry, rule: {...entry.rule, unit_price: 1}}], [live, orphan]), assert.AssertionError);
