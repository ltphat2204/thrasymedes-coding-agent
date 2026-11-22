import { mkdirSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { join } from 'node:path';

export const scriptedKey = 'offline-fixture-token';

export async function withScriptedProvider(home, model, calls, finalText, run, capture = false) {
  const observed = { requests: 0, rejected: false, bodies: [] };
  const server = createServer(async (req, res) => {
    if (capture) {
      try {
        let body = '';
        req.setEncoding('utf8');
        for await (const chunk of req) {
          body += chunk;
          if (body.length > 2 * 1024 * 1024) throw new Error('offline request too large');
        }
        observed.bodies.push(JSON.parse(body));
      } catch {
        observed.rejected = true;
        res.writeHead(400).end();
        return;
      }
    } else req.resume();
    const index = observed.requests++;
    if (req.method !== 'POST' || req.url !== '/v1/chat/completions' ||
        req.headers.authorization !== `Bearer ${scriptedKey}` || index > calls.length) {
      observed.rejected = true;
      res.writeHead(400).end();
      return;
    }
    const event = (delta, finish_reason = null) =>
      res.write('data: ' + JSON.stringify({ choices: [{ index: 0, delta, finish_reason }] }) + '\n\n');
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    const [name, args] = calls[index] ?? [null, finalText];
    if (name !== null) {
      event({ tool_calls: [{ index: 0, id: `call_${index}`, type: 'function',
        function: { name, arguments: JSON.stringify(args) } }] });
      event({}, 'tool_calls');
    } else {
      event({ content: args }, 'stop');
    }
    res.end('data: [DONE]\n\n');
  });
  await new Promise((resolve, reject) => server.listen(0, '127.0.0.1', resolve).once('error', reject));
  try {
    const config = join(home, '.config', 'thras');
    mkdirSync(config, { recursive: true, mode: 0o700 });
    writeFileSync(join(config, 'config.yaml'), `schema: thras.config/v1
providers:
  scripted: {kind: openai-chat-completions, base_url: http://127.0.0.1:${server.address().port}/v1}
accounts:
  scripted: {endpoint: scripted, credential: 'env:M8_SCRIPTED_KEY'}
routes:
  scripted: {account: scripted, model: ${model}}
`, { mode: 0o600 });
    return await run(observed);
  } finally {
    server.closeAllConnections();
    server.close();
  }
}
