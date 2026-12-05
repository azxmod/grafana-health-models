import React from 'react';
import { Input } from '@grafana/ui';

import { customIntervalError, CUSTOM_INTERVAL_DEFAULT } from '../../settings';
import { Section } from '../Section';
import { CustomStatus } from './customStatus';
import { Setting, WIDTH } from './Setting';

interface Props {
  status: CustomStatus;
  /** The Evaluate signals every setting as typed. */
  interval: string;
  onInterval: (value: string) => void;
  /** Provisioning owns the settings: shown, not edited. */
  managed?: boolean;
}

/**
 * The Custom models tab: the models folder (read only, a deployment setting) and how often the signals without a
 * refreshInterval of their own run.
 */
export function CustomTab({ status, interval, onInterval, managed }: Props) {
  return (
    <Section title="Custom models">
      <div role="group" aria-label="Models folder">
        <Setting
          label="Models folder"
          env="custom_models_dir"
          managed
          value={status.dir}
          description="Set in Grafana's configuration, so it is shown here only."
        >
          <span />
        </Setting>
      </div>
      {!!status.models?.length && (
        <div role="group" aria-label="Models">
          <Setting
            label="Models"
            managed
            value={status.models
              .map((m) => `${m.name} (${m.source === 'api' ? 'API' : `folder: ${m.file}`})`)
              .join('; ')}
            description="Each model is read from the folder or was made through the custom models API."
          >
            <span />
          </Setting>
        </div>
      )}
      <Setting
        label="Evaluate signals every"
        managed={managed}
        value={interval === CUSTOM_INTERVAL_DEFAULT ? '' : interval}
        fallback={CUSTOM_INTERVAL_DEFAULT}
        description="How often signals without a refreshInterval run, 10s to 1h. Default: 1m."
        error={customIntervalError(interval)}
      >
        <Input
          width={WIDTH.number}
          aria-label="Evaluate signals every"
          value={interval}
          placeholder="1m"
          onChange={(e) => onInterval(e.currentTarget.value)}
        />
      </Setting>
    </Section>
  );
}
