import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Fazpi, ProtocolError, TransportError } from '../dist/index.js';
import { parseEvents } from '../dist/stream.js';
const run='11111111-1111-4111-8111-111111111111';
const key='fz_sk_'+'a'.repeat(64);
const event=(id,type='text.delta')=>({id,type,run_id:run,conversation_id:run,delta:'¡Buenos días!'});
const frame=e=>`id: ${e.id}\r\nevent: ${e.type}\r\ndata: ${JSON.stringify(e)}\r\n\r\n`;
const body=bytes=>new ReadableStream({start(c){for(const byte of bytes)c.enqueue(new Uint8Array([byte]));c.close();}});
test('parses fragmented UTF-8, CRLF and comments without cursor precision loss',async()=>{
 const e=event('9007199254740993'); const got=[];
 for await(const value of parseEvents(body(new TextEncoder().encode(': connected\r\n\r\n'+frame(e)))))got.push(value);
 assert.deepEqual(got,[e]);
});
test('does not deliver incomplete frames',async()=>{
 const got=[];for await(const e of parseEvents(body(new TextEncoder().encode(frame(event('1')).trimEnd()))))got.push(e);
 assert.deepEqual(got,[]);
});
test('reconnects with last complete cursor and does not replay a delivered event',async()=>{
 let calls=0;const urls=[];const e=event('9007199254740993');const final={...event('9007199254740994','run.status'),run:{status:'completed'}};
 const client=new Fazpi({apiKey:key,baseURL:'https://example.invalid/v2/api/v1',fetch:async(url)=>{
  urls.push(new URL(url));calls++;
  return new Response(calls===1?frame(e)+'id: 9007199254740994\ndata: {':frame(e)+frame(final),{headers:{'Content-Type':'text/event-stream'}});
 }});
 const got=[];for await(const value of client.runs.stream(run))got.push(value);
 assert.deepEqual(got,[e,final]);assert.equal(calls,2);
 assert.equal(urls[1].searchParams.get('after'),e.id);assert.equal(urls[1].pathname,`/v2/api/v1/runs/${run}/events`);
});
test('bounds reconnect attempts and rejects malformed envelopes',async()=>{
 let calls=0;const client=new Fazpi({apiKey:key,baseURL:'https://example.invalid',fetch:async()=>{calls++;return new Response('',{headers:{'Content-Type':'text/event-stream'}});}});
 await assert.rejects(async()=>{for await(const e of client.runs.stream(run,{maxReconnects:1})){}},TransportError);assert.equal(calls,2);
 const wrong=frame({...event('1'),run_id:'another'});
 const bad=new Fazpi({apiKey:key,baseURL:'https://example.invalid',fetch:async()=>new Response(wrong,{headers:{'Content-Type':'text/event-stream'}})});
 await assert.rejects(async()=>{for await(const e of bad.runs.stream(run)){}},ProtocolError);
});
test('oversized frames fail without retaining an unbounded line',async()=>{
 await assert.rejects(async()=>{for await(const e of parseEvents(new Response('x'.repeat(1024*1024+1)).body)){}},ProtocolError);
});
test('failed run.error is terminal and never reconnects as a transport failure',async()=>{
 let calls=0;const failed={...event('1','run.error'),run:{status:'failed',error:{code:'execution_failed',message:'Failed',request_id:'safe'}}};
 const client=new Fazpi({apiKey:key,baseURL:'https://example.invalid',fetch:async()=>{calls++;return new Response(frame(failed),{headers:{'Content-Type':'text/event-stream'}});}});
 const got=[];for await(const value of client.runs.stream(run))got.push(value);
 assert.deepEqual(got,[failed]);assert.equal(calls,1);
});
