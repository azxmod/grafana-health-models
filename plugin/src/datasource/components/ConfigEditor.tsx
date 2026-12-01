import React, { useMemo } from 'react';
import {
  AzureCredentials,
  AzureDataSourceSettings,
  getAzureClouds,
  getDatasourceCredentials,
  getDefaultAzureCloud,
  updateDatasourceCredentials,
} from '@grafana/azure-sdk';
import { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import { config, getDataSourceSrv } from '@grafana/runtime';
import { Alert, Combobox, ComboboxOption, Field, Input, RadioButtonGroup, SecretInput, Stack } from '@grafana/ui';
import {
  AZURE_MONITOR_ID,
  CHECK_INTERVALS,
  DEFAULT_CHECK_INTERVAL,
  HealthModelsOptions,
  HealthModelsSecureJsonData,
  intervalLabel,
} from '../types';
import { grafanaUrlError } from '../settingsChecks';

interface Props extends DataSourcePluginOptionsEditorProps<HealthModelsOptions, HealthModelsSecureJsonData> {}

export function ConfigEditor({ options, onOptionsChange }: Props) {
  const azure = options as unknown as AzureDataSourceSettings;
  const azureMonitorUid = options.jsonData.azureMonitorDatasource ?? '';
  const azureMonitors = useMemo(() => {
    const list = getDataSourceSrv()
      .getList({ pluginId: AZURE_MONITOR_ID })
      .map((d) => ({ value: d.uid, label: d.name }));
    if (azureMonitorUid && !list.some((o) => o.value === azureMonitorUid)) {
      list.push({ value: azureMonitorUid, label: `${azureMonitorUid} (not found)` });
    }
    return list;
  }, [azureMonitorUid]);
  const credentials = getDatasourceCredentials(azure);
  const authType = credentials?.authType ?? '';

  const authTypes: Array<ComboboxOption<string>> = [
    ...(config.azure.managedIdentityEnabled ? [{ label: 'Managed identity', value: 'msi' }] : []),
    ...(config.azure.workloadIdentityEnabled ? [{ label: 'Workload identity', value: 'workloadidentity' }] : []),
    { label: 'App registration (client secret)', value: 'clientsecret' },
  ];

  const setCredentials = (creds: AzureCredentials) =>
    onOptionsChange(updateDatasourceCredentials(azure, creds) as unknown as typeof options);

  const onAuthTypeChange = (value: string) => {
    switch (value) {
      case 'msi':
        return setCredentials({ authType: 'msi' });
      case 'workloadidentity':
        return setCredentials({ authType: 'workloadidentity' });
      case 'clientsecret':
        return setCredentials({ authType: 'clientsecret', azureCloud: getDefaultAzureCloud() });
    }
  };

  const secret = credentials?.authType === 'clientsecret' ? credentials : undefined;
  const updateSecret = (patch: Partial<typeof secret>) => secret && setCredentials({ ...secret, ...patch });

  return (
    <Stack direction="column" gap={1}>
      <Field label="Authentication" description="How Grafana signs in to Azure Resource Manager">
        <Combobox
          options={authTypes}
          value={authType || null}
          onChange={(v) => onAuthTypeChange(v.value)}
          width={50}
          placeholder="Choose authentication"
        />
      </Field>

      {secret && (
        <>
          <Field label="Azure cloud">
            <Combobox
              options={getAzureClouds().map((c) => ({ label: c.displayName, value: c.name }))}
              value={secret.azureCloud ?? getDefaultAzureCloud()}
              onChange={(v) => updateSecret({ azureCloud: v.value })}
              width={50}
            />
          </Field>
          <Field label="Directory (tenant) ID" required>
            <Input
              value={secret.tenantId ?? ''}
              onChange={(e) => updateSecret({ tenantId: e.currentTarget.value })}
              placeholder="00000000-0000-0000-0000-000000000000"
              width={50}
            />
          </Field>
          <Field label="Application (client) ID" required>
            <Input
              value={secret.clientId ?? ''}
              onChange={(e) => updateSecret({ clientId: e.currentTarget.value })}
              placeholder="00000000-0000-0000-0000-000000000000"
              width={50}
            />
          </Field>
          <Field label="Client secret" required>
            <SecretInput
              isConfigured={typeof secret.clientSecret === 'symbol'}
              value={typeof secret.clientSecret === 'string' ? secret.clientSecret : ''}
              onChange={(e) => updateSecret({ clientSecret: e.currentTarget.value })}
              onReset={() => updateSecret({ clientSecret: '' })}
              width={50}
            />
          </Field>
        </>
      )}

      {(authType === 'msi' || authType === 'workloadidentity') && (
        <Alert severity="info" title="Uses Grafana's Azure identity">
          The identity is configured in Grafana&apos;s [azure] settings and must have Reader access to the health
          models.
        </Alert>
      )}

      <Field
        label="Check Azure every"
        description="How often the alert rules read the models' fired Azure alerts, and the Teams bot what its open cards' commitments depend on. Azure's alerts show up about a minute after they fire, so this mostly speeds up acknowledgements and resolves."
      >
        <RadioButtonGroup
          options={CHECK_INTERVALS.map((i) => ({ value: i, label: intervalLabel(i) }))}
          value={options.jsonData.checkInterval ?? DEFAULT_CHECK_INTERVAL}
          onChange={(v) => onOptionsChange({ ...options, jsonData: { ...options.jsonData, checkInterval: v } })}
        />
      </Field>
      <Field
        label="Azure Monitor datasource"
        description={
          azureMonitors.length
            ? 'Links each Log Analytics and metric signal to its query in Explore. None: no links.'
            : "There's no Azure Monitor datasource in Grafana. Add one to link signals to Explore."
        }
      >
        <Combobox
          width={50}
          options={azureMonitors}
          value={azureMonitorUid || null}
          placeholder="None"
          isClearable
          disabled={!azureMonitors.length}
          aria-label="Azure Monitor datasource"
          onChange={(o) =>
            onOptionsChange({
              ...options,
              jsonData: { ...options.jsonData, azureMonitorDatasource: o?.value || undefined },
            })
          }
        />
      </Field>
      <Field
        label="Grafana's internal address"
        invalid={!!grafanaUrlError(options.jsonData.grafanaUrl)}
        error={grafanaUrlError(options.jsonData.grafanaUrl)}
        description="Optional. The address AzX Health Models calls Grafana at when Grafana's public address doesn't answer from Grafana's own host. Set it to the app's value. Empty: Grafana's own address."
      >
        <Input
          width={50}
          aria-label="Grafana's internal address"
          placeholder="http://localhost:3000/"
          value={options.jsonData.grafanaUrl ?? ''}
          onChange={(e) =>
            onOptionsChange({
              ...options,
              jsonData: { ...options.jsonData, grafanaUrl: e.currentTarget.value || undefined },
            })
          }
        />
      </Field>
    </Stack>
  );
}
