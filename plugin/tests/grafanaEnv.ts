import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

// Which Grafana the specs run against: GRAFANA_URL, else http://localhost:$GRAFANA_PORT, each from the environment or
// the checkout's .env (a worktree's own Grafana), else :3000. Imported first by playwright.config.ts, so a run in a
// worktree can't reach the main checkout's Grafana by mistake.
function fromDotEnv(name: string): string | undefined {
  const file = join(__dirname, '..', '..', '.env');
  if (!existsSync(file)) {
    return undefined;
  }
  const line = readFileSync(file, 'utf8')
    .split('\n')
    .find((l) => l.startsWith(`${name}=`));
  return line?.slice(name.length + 1).trim() || undefined;
}

if (!process.env.GRAFANA_URL) {
  const port = process.env.GRAFANA_PORT || fromDotEnv('GRAFANA_PORT');
  process.env.GRAFANA_URL = fromDotEnv('GRAFANA_URL') || (port ? `http://localhost:${port}` : 'http://localhost:3000');
}

// The fake chat channel the Grafana posts its cards to (docker-compose's fakechat service, ci-e2e.sh's own): set only
// when this Grafana is one that posts there (GRAFANA_TEAMS_FAKE), so a spec that needs it can't send a card to a real
// channel. FAKECHAT_URL, else http://localhost:$FAKECHAT_PORT (default 9199).
if (!process.env.FAKECHAT_URL && (process.env.GRAFANA_TEAMS_FAKE || fromDotEnv('GRAFANA_TEAMS_FAKE'))) {
  process.env.FAKECHAT_URL = `http://localhost:${process.env.FAKECHAT_PORT || fromDotEnv('FAKECHAT_PORT') || '9199'}`;
}
