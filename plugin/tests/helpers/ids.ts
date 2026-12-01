// Names and IDs that are unique to one run of one worker, so specs running in parallel (or a run that left something
// behind) never meet on a name: Grafana teams, users, service accounts, channels, entities, maintenance windows.

/** The time in base 36: unique across runs. */
export const stamp = () => Date.now().toString(36);

/** The run's tag for one worker (`<time>-w<worker>`): `kind` tells two files of one worker apart (`n`, `u`). */
export const runId = (kind = 'w') => `${stamp()}-${kind}${process.env.TEST_WORKER_INDEX}`;

/** A Slack channel ID (11 letters and digits, `prefix` first) made from the run's tag. */
export const slackID = (prefix: string, run: string) =>
  `${prefix}${run.replace(/[^a-z0-9]/gi, '').toUpperCase()}`.padEnd(11, '0').slice(0, 11);
