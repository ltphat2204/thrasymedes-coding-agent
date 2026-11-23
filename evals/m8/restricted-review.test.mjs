import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { isDeepStrictEqual, promisify } from 'node:util';

const cli = fileURLToPath(new URL('./custody-review.mjs', import.meta.url));
const exec = promisify(execFile);
const pi = process.env.M8_REVIEW_PI;
const canary = 'synthetic-restricted-review-canary';
const rawCanary = 'synthetic-raw-provider-canary';
const sha256 = (data) => createHash('sha256').update(data).digest('hex');

test('the restricted Pi launch exports only validated metadata and retains successful and failed review output', { skip: !pi }, async (t) => {
  for (const outcome of ['cleared', 'blocked', 'provider-error', 'invalid-report', 'duplicate-key', 'redirect']) {
    await t.test(outcome, async (t) => {
      const root = mkdtempSync(join(tmpdir(), 'restricted-review-'));
      t.after(() => rmSync(root, { recursive: true, force: true }));
      const packet = JSON.stringify(Array.from({ length: 11 }, (_, i) => ({
        ref: `${canary}-${i}`, exposure: outcome === 'blocked' && i === 0,
      })));
      const batchSha256 = sha256(packet);
      writeFileSync(join(root, 'review-packet.md'), packet, { mode: 0o600 });
      const decision = { status: outcome === 'blocked' ? 'blocked' : 'cleared', batchSha256, reviewed: 11, calibrated: 11 };
      const requests = [];
      let forwarded = 0;
      const listen = async (server) => {
        t.after(() => { server.closeAllConnections(); return new Promise((resolve) => server.close(resolve)); });
        await new Promise((resolve, reject) => server.listen(0, '127.0.0.1', resolve).once('error', reject));
        return server.address().port;
      };
      const target = outcome === 'redirect' && await listen(createServer((req, res) => {
        forwarded++;
        res.writeHead(400).end();
      }));
      const port = await listen(createServer(async (req, res) => {
        let body = '';
        for await (const chunk of req) body += chunk;
        requests.push({ url: req.url, body: JSON.parse(body) });
        if (target) {
          res.writeHead(307, { Location: `http://127.0.0.1:${target}/${rawCanary}` }).end();
          return;
        }
        if (outcome === 'provider-error') {
          res.writeHead(400, { 'Content-Type': 'application/json' });
          res.end(JSON.stringify({ error: { message: rawCanary } }));
          return;
        }
        const report = JSON.stringify(outcome === 'invalid-report' ? { ...decision, detail: rawCanary } : decision, null, 2);
        const content = outcome === 'duplicate-key' ? `{"status":"blocked",${report.slice(1)}` : report;
        const event = (delta, finish_reason = null) => `data: ${JSON.stringify({ choices: [{ index: 0, delta, finish_reason }] })}\n\n`;
        res.writeHead(200, { 'Content-Type': 'text/event-stream' });
        res.end(event({ reasoning_content: rawCanary }) + event({ content }, 'stop') + 'data: [DONE]\n\n');
      }));
      const { stdout, stderr, code = 0 } = await exec(process.execPath,
        [cli, 'review-ticket-20', root, batchSha256, pi, String(port)],
        { env: { ...process.env, PI_CODING_AGENT_DIR: join(root, canary), HTTP_PROXY: 'http://127.0.0.1:1' } },
      ).catch((error) => error);
      assert.equal(code, outcome === 'cleared' ? 0 : 1);
      assert(stderr === '', 'reviewer stderr escaped custody');
      assert(!stdout.includes(canary));
      assert(!stdout.includes(rawCanary));
      assert(!stdout.includes(root));
      assert.equal(forwarded, 0);
      if (target) assert(requests.length > 0);
      else assert.equal(requests.length, 1);
      const [{ url, body }] = requests;
      assert.equal(url, '/v1/chat/completions');
      assert.equal(body.model, 'custody-reviewer');
      assert(!body.tools?.length);
      assert.equal(body.response_format?.type, 'json_schema');
      const schema = body.response_format.json_schema.schema;
      assert.equal(schema.additionalProperties, false);
      assert.deepEqual(schema.properties.status.enum, ['cleared', 'blocked']);
      assert.deepEqual(schema.properties.batchSha256.enum, [batchSha256]);
      const user = body.messages.filter((message) => message.role === 'user');
      assert.equal(user.length, 1);
      const content = typeof user[0].content === 'string' ? user[0].content : user[0].content.map((part) => part.text).join('');
      assert(content.includes(packet));
      const [attempt] = readdirSync(root).filter((name) => name.startsWith('review-') && name !== 'review-packet.md');
      const dir = join(root, attempt);
      assert.equal(statSync(dir).mode & 0o777, 0o700);
      const log = join(dir, 'stdout.log');
      assert.equal(statSync(log).mode & 0o777, 0o600);
      const diagnostics = join(dir, 'stderr.log');
      assert.equal(statSync(diagnostics).mode & 0o777, 0o600);
      const raw = readFileSync(log, 'utf8');
      assert(raw.includes(canary));
      if (!target) assert((raw + readFileSync(diagnostics, 'utf8')).includes(rawCanary));
      if (outcome === 'cleared' || outcome === 'blocked') {
        let receiptData;
        try { receiptData = JSON.parse(stdout); } catch { assert.fail('review output was not a receipt'); }
        assert(receiptData && typeof receiptData === 'object', 'review output was not a receipt');
        const { reviewId, ...metadata } = receiptData;
        assert(attempt === `review-${reviewId}`, 'receipt review ID did not match the attempt');
        assert(isDeepStrictEqual(metadata, decision), 'receipt contained unexpected metadata');
        const receipt = join(dir, 'receipt.json');
        assert(readFileSync(receipt, 'utf8') === stdout, 'exported receipt differed from the retained receipt');
        const verified = await exec(process.execPath, [cli, 'verify-clearance', receipt, batchSha256, '11', reviewId, sha256(stdout)])
          .catch((error) => error);
        assert.equal(verified.code ?? 0, outcome === 'cleared' ? 0 : 1);
      } else {
        assert(stdout === '{"status":"error"}\n', 'failed review exported more than the fixed error');
        assert(!readdirSync(dir).includes('receipt.json'));
      }
    });
  }
});
