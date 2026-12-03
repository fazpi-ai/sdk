// Backend-only example. Never expose FAZPI_API_KEY to a browser or end user.
import { Fazpi } from '../dist/index.js';
const client = new Fazpi({ apiKey: process.env.FAZPI_API_KEY, baseURL: process.env.FAZPI_BASE_URL });
const conversation = process.env.FAZPI_CONVERSATION_ID
  ? await client.conversations.retrieve(process.env.FAZPI_CONVERSATION_ID)
  : await client.conversations.create({
      // Derive this from your backend's authenticated user, not arbitrary browser input.
      subject_id: process.env.FAZPI_SUBJECT_ID ?? 'demo-backend-user',
      target: { type: process.env.FAZPI_TARGET_TYPE ?? 'agent', id: process.env.FAZPI_TARGET_ID },
    });
console.log('conversation_id:', conversation.id); // Persist to resume with either SDK.
const run = await client.conversations.messages.create(conversation.id, { text: process.env.FAZPI_TEXT ?? '¿Qué hora es?' });
console.log('run_id:', run.id);
for await (const event of client.runs.stream(run.id)) {
  // Public activity only. Tools and private reasoning stay in Fazpi.
  if (event.type === 'activity') console.log(event.agent?.name, event.activity);
  if (event.type === 'text.delta') process.stdout.write(event.delta ?? '');
  if (event.type === 'run.status') console.log('\nstatus:', event.run?.status);
  // Persist event.id after processing to resume the observer after a process restart.
}
console.log('\nhistory:', await client.conversations.messages.list(conversation.id));
