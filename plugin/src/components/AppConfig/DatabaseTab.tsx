import React from 'react';
import { Alert, Select } from '@grafana/ui';

import { StateStatus, stateTitle } from '../../settings';
import { Section } from '../Section';
import { databaseError, historyRetentionError, recordsRetentionError, timelineRetentionError } from './connections';
import { SecretSetting, TextSetting } from './fields';
import { Check, Setting, WIDTH } from './Setting';
import { CheckState, TabProps } from './tabProps';

const DB_ENGINES = [
  { value: 'sqlite', label: 'SQLite' },
  { value: 'postgres', label: 'PostgreSQL' },
  { value: 'mysql', label: 'MySQL' },
];

/** Whether the database answers; a database that isn't set up is the alert's, not a check's. */
function databaseCheck({ status }: TabProps): CheckState {
  const d = status?.database;
  if (!d) {
    return undefined;
  }
  if (d.opening) {
    return { ok: true, text: 'Connecting…' };
  }
  if (d.ok) {
    return { ok: true, text: `Connected, schema ${d.schemaVersion}` };
  }
  return d.where ? { ok: false, text: `Not reachable: ${d.message ?? 'no answer'}` } : undefined;
}

/**
 * The Database tab: where the plugin keeps its data (the engine and its connection, answered in the title row) and how
 * long it keeps each kind. A state without a database says so here, with the reason.
 */
export function DatabaseTab(p: TabProps & { state?: StateStatus }) {
  const { conn, onConn, managed, secretFields, state } = p;
  const engine = conn.database.engine.trim().toLowerCase() || 'sqlite';
  const db = (key: keyof typeof conn.database, label: string, env: string, description: string, extra = {}) => (
    <TextSetting
      label={label}
      aria={`Database ${key === 'sqlitePath' ? 'file' : key === 'sslMode' ? 'TLS' : key}`}
      env={env}
      managed={managed}
      description={description}
      value={String(conn.database[key])}
      onChange={(v) => onConn({ database: { ...conn.database, [key]: v } })}
      {...extra}
    />
  );
  const retention = (
    key: 'historyRetention' | 'recordsRetention' | 'timelineRetention',
    label: string,
    env: string,
    description: string,
    def: string,
    error: string
  ) => (
    <TextSetting
      label={label}
      aria={label}
      env={env}
      managed={managed}
      description={description}
      width={WIDTH.number}
      placeholder={def}
      fallback={def}
      value={conn[key]}
      onChange={(v) => onConn({ [key]: v })}
      error={error}
    />
  );
  return (
    <>
      {state?.noDatabase && (
        <Alert severity="error" title="No database">
          {state.noDatabase}. Nothing is posted or saved until AzX Health Models has its database.
        </Alert>
      )}
      {state?.problem && !state.noDatabase && (
        <Alert severity="warning" title={stateTitle(state)}>
          {state.problem}
        </Alert>
      )}
      <Section
        title="Database"
        description="Where AzX Health Models keeps its data. SQLite is a file; PostgreSQL or MySQL is a server, which suits a data folder on a network share or more than one Grafana."
        actions={<Check state={databaseCheck(p)} />}
      >
        <Setting
          label="Engine"
          env="GRAFANA_DB_ENGINE"
          managed={managed}
          value={conn.database.engine}
          fallback="SQLite"
          description="Default: SQLite."
          error={databaseError(conn.database)}
        >
          <Select
            width={WIDTH.short}
            aria-label="Database engine"
            options={DB_ENGINES}
            value={engine}
            onChange={(o) => onConn({ database: { ...conn.database, engine: o.value ?? '' } })}
          />
        </Setting>
        {engine === 'sqlite' ? (
          db('sqlitePath', 'File', 'GRAFANA_DB_PATH', 'The SQLite file.', {
            placeholder: '/path/to/healthmodels.db',
          })
        ) : (
          <>
            {db('host', 'Host', 'GRAFANA_DB_HOST', 'The database server.', { placeholder: 'db.example.com' })}
            {db('port', 'Port', 'GRAFANA_DB_PORT', "Default: the engine's (5432 or 3306).", {
              width: WIDTH.port,
              placeholder: engine === 'mysql' ? '3306' : '5432',
              fallback: engine === 'mysql' ? '3306' : '5432',
            })}
            {db('name', 'Database', 'GRAFANA_DB_NAME', 'The database name.')}
            {db('user', 'User', 'GRAFANA_DB_USER', 'The database user.')}
            <SecretSetting
              label="Password"
              aria="Database password"
              env="GRAFANA_DB_PASSWORD"
              managed={managed}
              description="It is never shown again once saved."
              secretKey="databasePassword"
              draft={conn}
              fields={secretFields}
              onChange={onConn}
            />
            {db(
              'sslMode',
              'TLS',
              'GRAFANA_DB_SSL_MODE',
              engine === 'mysql'
                ? 'MySQL’s tls: true, false or skip-verify.'
                : 'PostgreSQL’s sslmode: disable, require or verify-full.',
              { width: WIDTH.short }
            )}
          </>
        )}
      </Section>
      <Section
        title="Retention"
        description="How long each kind of record is kept: a duration such as 400d, 2w, 12M or 8760h, or 0 for forever."
      >
        {retention(
          'historyRetention',
          'History kept',
          'GRAFANA_HISTORY_RETENTION',
          'The health history of every model. Default: 400d.',
          '400d',
          historyRetentionError(conn.historyRetention)
        )}
        {retention(
          'recordsRetention',
          'Records kept',
          'GRAFANA_RECORDS_RETENTION',
          'Closed cards, ended mutes and old deliveries. Default: 90d.',
          '90d',
          recordsRetentionError(conn.recordsRetention)
        )}
        {retention(
          'timelineRetention',
          'Timeline kept',
          'GRAFANA_TIMELINE_RETENTION',
          'The alert timeline and its images, at least as long as the records. Default: 400d.',
          '400d',
          timelineRetentionError(conn.timelineRetention)
        )}
      </Section>
    </>
  );
}
