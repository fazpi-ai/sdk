import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { Fazpi, APIError, ProtocolError, TimeoutError, AbortError } from '../dist/index.js';
const apiKey = 'fz_sk_' + 'a'.repeat(64);
const id = '11111111-1111-4111-8111-111111111111';
async function server(t, handler) {
  const s = createServer(handler); await new Promise(r => s.listen(0, '127.0.0.1', r));
  t.after(() => { s.closeAllConnections(); s.close(); });
  return new Fazpi({ apiKey, baseURL: `http://127.0.0.1:${s.address().port}/v2/api/v1`, maxRetries: 0 });
}
test('preserves base prefix and message pagination without losing large cursors', async t => {
  const client = await server(t, (req,res) => {
    assert.equal(req.url, `/v2/api/v1/conversations/${id}/messages?after=9007199254740993&limit=2`);
    assert.equal(req.headers.authorization, `Bearer ${apiKey}`);
    res.end(JSON.stringify({ data: [], next_cursor: null }));
  });
  assert.deepEqual(await client.conversations.messages.list(id, { after: '9007199254740993', limit: 2 }), { data: [], next_cursor: null });
});
test('retries writes with exactly the same idempotency key and body', async t => {
  const calls=[];
  const client=await server(t, async(req,res)=> {
    let body=''; for await(const chunk of req) body+=chunk;
    calls.push({ key:req.headers['idempotency-key'], body });
    if(calls.length===1) { res.writeHead(503,{'Retry-After':'0'}); res.end('{"error":{"code":"busy","message":"retry"}}'); }
    else res.end(JSON.stringify({id}));
  });
  await client.conversations.messages.create(id,{text:'hello'},{maxRetries:1});
  assert.equal(calls.length,2); assert.deepEqual(calls[0],calls[1]); assert.ok(calls[0].key);
});
test('typed conflict includes request ID and is never retried',async t=>{
  let calls=0;
  const client=await server(t,(_,res)=>{calls++;res.writeHead(409,{'X-Request-ID':'req-safe'});res.end('{"error":{"code":"conflict","message":"Active run"}}');});
  await assert.rejects(client.conversations.messages.create(id,{text:'hello'},{maxRetries:3}),e=>e instanceof APIError&&e.status===409&&e.requestID==='req-safe');
  assert.equal(calls,1);
});
test('redirect is not followed with credentials',async t=>{
  let calls=0;
  const client=await server(t,(_,res)=>{calls++;res.writeHead(302,{Location:'/redirected'});res.end();});
  await assert.rejects(client.runs.retrieve(id),e=>e instanceof APIError&&e.status===302);
  assert.equal(calls,1);
});
test('distinguishes caller cancellation from request timeout',async t=>{
  const client=await server(t,()=>{});
  await assert.rejects(client.runs.retrieve(id,{timeoutMs:30}),TimeoutError);
  const controller=new AbortController(); const promise=client.runs.retrieve(id,{signal:controller.signal}); controller.abort();
  await assert.rejects(promise,AbortError);
});
test('invalid JSON and malformed UTF-8 are protocol errors without retry',async()=>{
  for(const bytes of [new TextEncoder().encode('invalid'),new Uint8Array([0xff])]) {
    let calls=0;
    const client=new Fazpi({apiKey,baseURL:'https://example.invalid/api/v1',fetch:async()=>{calls++;return new Response(bytes);}});
    await assert.rejects(client.runs.retrieve(id),ProtocolError); assert.equal(calls,1);
  }
});
test('bounded response and resource IDs prevent unbounded reads and path injection',async()=>{
  const client=new Fazpi({apiKey,baseURL:'https://example.invalid',maxResponseBytes:8,fetch:async()=>new Response('x'.repeat(9))});
  await assert.rejects(client.runs.retrieve(id),ProtocolError);
  assert.throws(()=>client.runs.retrieve('../admin'),TypeError);
  assert.throws(()=>new Fazpi({apiKey,baseURL:'http://example.com'}),TypeError);
  assert.throws(()=>new Fazpi({apiKey:'bad',baseURL:'https://example.com'}),TypeError);
});

test('sends PDF-only messages and retains bytes on retry', async t => {
 const calls=[];
 const content=Buffer.from('%PDF-1.7\nfixture').toString('base64');
 const client=await server(t,async(req,res)=>{
 let raw='';for await(const chunk of req)raw+=chunk;
 calls.push({key:req.headers['idempotency-key'],body:JSON.parse(raw)});
 if(calls.length===1){res.writeHead(503,{'Retry-After':'0'});res.end('{}');}else res.end(JSON.stringify({id}));
 });
 await client.conversations.messages.create(id,{text:'',files:[{name:'documento.pdf',content_base64:content}]},{maxRetries:1,idempotencyKey:'pdf-key'});
 assert.equal(calls.length,2);assert.deepEqual(calls[0],calls[1]);
 assert.equal(Buffer.from(calls[0].body.files[0].content_base64,'base64').toString(),'%PDF-1.7\nfixture');
});

test('downloads binary PDF bytes with authenticated prefix and typed errors',async t=>{
 const pdf=Buffer.from([37,80,68,70,45,49,46,55,255,0,128]);let calls=0;
 const client=await server(t,(req,res)=>{
 calls++;assert.equal(req.url,`/v2/api/v1/conversations/${id}/files/${id}`);assert.equal(req.headers.authorization,`Bearer ${apiKey}`);assert.equal(req.headers.accept,'application/octet-stream');
 if(calls===1){res.setHeader('Content-Type','application/pdf');res.end(pdf);}else{res.writeHead(404);res.end('{"error":{"code":"not_found","message":"missing"}}');}
 });
 assert.deepEqual(Buffer.from(await client.conversations.files.download(id,id)),pdf);
 await assert.rejects(client.conversations.files.download(id,id),e=>e instanceof APIError&&e.status===404);
 assert.throws(()=>client.conversations.files.download(id,'../file'),TypeError);
});
test('bounds binary downloads to 20 MiB',async()=>{
 const client=new Fazpi({apiKey,baseURL:'https://example.invalid/api/v1',fetch:async()=>new Response(new Uint8Array(20*1024*1024+1))});
 await assert.rejects(client.conversations.files.download(id,id),ProtocolError);
});
