import React from 'react';
import { Select } from '@grafana/ui';

import { Section } from '../Section';
import { directoryError, secretIsSet } from './connections';
import { SecretSetting, TextSetting } from './fields';
import { Check, Setting, WIDTH } from './Setting';
import { CheckState, TabProps } from './tabProps';

const AUTH = [
  { value: 'managedIdentity', label: 'Managed identity', description: 'The groups are in the tenant Grafana runs in' },
  {
    value: 'federated',
    label: 'Federated app',
    description: "Grafana runs in another tenant than the groups' (Azure)",
  },
  { value: 'secret', label: 'Client secret', description: 'Grafana runs outside Azure' },
  {
    value: 'certificate',
    label: 'Certificate',
    description: 'An app registration with a certificate (also an external tenant)',
  },
];

/** Whether Microsoft Graph answers for the saved settings, once they name a way to sign in. */
export function directoryCheck({ status, saved }: TabProps): CheckState {
  if (!status?.directory || !saved.directory.auth.trim()) {
    return undefined;
  }
  return status.directory.ok
    ? { ok: true, text: 'Signed in' }
    : { ok: false, text: `Can't read groups. ${status.directory.message ?? ''}`.trim() };
}

/**
 * The Directory tab: where the people and groups are (the Entra ID tenant) and how the plugin signs in to Microsoft Graph
 * there, to sync the members of Grafana teams from their groups (the team's `group` in the settings file). The sign-in and a
 * read of one page of groups are checked in the title row. The groups' tenant is one per Grafana.
 */
export function DirectoryTab(p: TabProps) {
  const { conn, onConn, managed, secretFields } = p;
  const d = conn.directory;
  const set = (patch: Partial<typeof d>) => onConn({ directory: { ...d, ...patch } });
  const secretSet = secretIsSet(conn, 'directoryClientSecret', secretFields);
  const certSet = secretIsSet(conn, 'directoryClientCertificate', secretFields);
  const error = directoryError(d, secretSet, certSet);
  const needsApp = d.auth === 'federated' || d.auth === 'secret' || d.auth === 'certificate';
  const label = AUTH.find((a) => a.value === d.auth)?.label ?? '';
  return (
    <Section
      title="Entra ID directory"
      description="Where the people and their groups are. A team that names a group in the settings file gets that group's users as members, and loses the others. Without it no team is synced."
      actions={<Check state={directoryCheck(p)} />}
    >
      <Setting
        label="Sign in with"
        env="GRAFANA_DIRECTORY_AUTH"
        managed={managed}
        value={label}
        fallback="Off"
        error={error}
        description="How the plugin gets its Microsoft Graph token. Default: off."
      >
        <Select
          aria-label="Directory sign-in"
          width={WIDTH.short}
          isClearable
          placeholder="Off"
          options={AUTH}
          value={d.auth || null}
          onChange={(o) => set({ auth: o?.value ?? '' })}
        />
      </Setting>
      <TextSetting
        label="Tenant ID"
        aria="Directory tenant ID"
        env="GRAFANA_DIRECTORY_TENANT_ID"
        managed={managed}
        description="The tenant of the people and groups."
        placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
        value={d.tenantId}
        onChange={(tenantId) => set({ tenantId })}
      />
      {needsApp && (
        <TextSetting
          label="App client ID"
          aria="Directory app client ID"
          env="GRAFANA_DIRECTORY_CLIENT_ID"
          managed={managed}
          description="The app registration that has GroupMember.Read.All."
          placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          value={d.clientId}
          onChange={(clientId) => set({ clientId })}
        />
      )}
      {(d.auth === 'managedIdentity' || d.auth === 'federated') && (
        <TextSetting
          label="Identity client ID"
          aria="Directory identity client ID"
          env="GRAFANA_DIRECTORY_IDENTITY_CLIENT_ID"
          managed={managed}
          description="The user-assigned managed identity's client ID. Default: the system-assigned identity."
          placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          value={d.identityClientId}
          onChange={(identityClientId) => set({ identityClientId })}
        />
      )}
      {d.auth === 'secret' && (
        <SecretSetting
          label="Client secret"
          aria="Directory client secret"
          env="GRAFANA_DIRECTORY_CLIENT_SECRET"
          managed={managed}
          description="The app registration's client secret. It is never shown again once saved."
          secretKey="directoryClientSecret"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
        />
      )}
      {d.auth === 'certificate' && (
        <SecretSetting
          label="Certificate"
          aria="Directory client certificate"
          env="GRAFANA_DIRECTORY_CLIENT_CERTIFICATE"
          managed={managed}
          description="The app registration's certificate and its private key, as PEM. It is never shown again once saved."
          secretKey="directoryClientCertificate"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
          multiline
        />
      )}
    </Section>
  );
}
