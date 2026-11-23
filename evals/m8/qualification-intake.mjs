import { lstatSync, readFileSync } from 'node:fs';
import { isAbsolute, join, normalize } from 'node:path';

const arms = ['M7', 'M8'];
const artifacts = ['attempt.json', 'cli.jsonl', 'requests.json', 'journal.jsonl', 'candidate'];
const [command, ...args] = process.argv.slice(2);

function refuse(message) {
  console.error(message);
  process.exit(1);
}

if (command === 'output' && args.length === 3) {
  const [home, runId, arm] = args;
  if (!isAbsolute(home) || normalize(home) !== home || home.endsWith('/') ||
      !/^[A-Za-z0-9-]+$/.test(runId) || !arms.includes(arm)) refuse('Invalid runner output arguments.');
  console.log(join(home, `.thras-m8-19.${runId}-${arm}`));
} else if (command === 'verify' && args.length === 1) {
  for (const arm of arms) {
    for (const artifact of artifacts) {
      const path = join(args[0], arm, artifact);
      try {
        const stat = lstatSync(path);
        if (!stat.isFile() || !stat.size) throw new Error();
        if (artifact === 'attempt.json') {
          const value = JSON.parse(readFileSync(path, 'utf8'));
          if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error();
        }
      } catch {
        refuse(`Incomplete qualification intake: ${arm} ${artifact}.`);
      }
    }
  }
} else {
  refuse('Usage: qualification-intake.mjs output HOME RUN_ID M7|M8 | verify INTAKE_DIR');
}
