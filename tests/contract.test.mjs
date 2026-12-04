import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import assert from 'node:assert/strict';
const contract = JSON.parse(readFileSync(new URL('../openapi.json', import.meta.url)));

test('every operation declares a unique ID, authentication and structured errors', () => {
  const ids = new Set();
  for (const methods of Object.values(contract.paths)) {
    for (const op of Object.values(methods)) {
      assert.ok(op.operationId && !ids.has(op.operationId)); ids.add(op.operationId);
      assert.ok(op.security.length > 0);
      for (const rule of op.security) for (const name of Object.keys(rule)) assert.ok(contract.components.securitySchemes[name]);
      for (const status of ['400', '401', '404', '409', '429', '503']) assert.equal(op.responses[status].content['application/json'].schema.$ref, '#/components/schemas/ErrorResponse');
    }
  }
});
test('all schema references resolve within the public contract', () => {
  function visit(value) {
    if (!value || typeof value !== 'object') return;
    if (value.$ref) {
      assert.ok(value.$ref.startsWith('#/'));
      let target = contract;
      for (const segment of value.$ref.slice(2).split('/')) target = target?.[segment];
      assert.ok(target, `Unresolved ${value.$ref}`);
    }
    for (const child of Object.values(value)) visit(child);
  }
  visit(contract);
});
test('resume uses the same conversation resource and send is idempotent', () => {
  assert.ok(contract.paths['/conversations/{conversation_id}'].get);
  const send = contract.paths['/conversations/{conversation_id}/messages'].post;
  assert.ok(send.parameters.some(p => p.in === 'header' && p.name === 'Idempotency-Key' && p.required));
  assert.equal(contract.components.schemas.CreateMessage.additionalProperties, false);
  assert.deepEqual(Object.keys(contract.components.schemas.CreateMessage.properties), ['text', 'files']);
  assert.equal(contract.components.schemas.PublicEvent.properties.id.type, 'string');
});
test('backend-only API exposes progress states and resumable streams without internals', () => {
  assert.ok(!contract.paths['/client-sessions']);
  assert.deepEqual(Object.keys(contract.components.securitySchemes), ['serverKey']);
  assert.ok(contract.components.schemas.PublicEvent.properties.type.enum.includes('activity'));
  for (const name of ['arguments','result','code','context_summary','reasoning']) assert.ok(!Object.hasOwn(contract.components.schemas.Activity.properties, name));
  const events = contract.paths['/runs/{run_id}/events'].get;
  assert.ok(events.responses['200'].content['text/event-stream']);
  assert.ok(events.parameters.some(p => p.name === 'Last-Event-ID'));
  assert.ok(events.parameters.some(p => p.name === 'after'));
  for (const name of ['Conversation', 'Message', 'Run', 'PublicEvent']) {
    for (const field of ['instructions','reasoning','tool_calls','owner_id','provider_token']) assert.ok(!Object.hasOwn(contract.components.schemas[name].properties, field));
  }
});
