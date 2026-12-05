import React from 'react';

import { Section } from '../Section';
import { flappingChangesError, reopenWithinError } from './connections';
import { TextSetting } from './fields';
import { WIDTH } from './Setting';
import { TabProps } from './tabProps';

/** The Advanced tab: Grafana's internal address and the flapping rules. */
export function AdvancedTab({ conn, onConn, managed, status }: TabProps) {
  return (
    <>
      <Section title="Grafana">
        <TextSetting
          label="Internal address"
          aria="Grafana's internal address"
          env="GRAFANA_INTERNAL_URL"
          managed={managed}
          description="The address AzX Health Models calls Grafana at when Grafana's public address doesn't answer from its own host, for example behind an IP allow list. Default: Grafana's own address."
          placeholder="http://localhost:3000/"
          fallback="Grafana's own address"
          value={conn.grafanaUrl}
          onChange={(grafanaUrl) => onConn({ grafanaUrl })}
          error={status?.grafanaUrl?.message}
        />
      </Section>
      <Section title="Flapping">
        <TextSetting
          label="Changes per hour"
          aria="Flapping changes per hour"
          env="GRAFANA_FLAPPING_CHANGES"
          managed={managed}
          description="State changes in an hour that make an entity flapping on the Diagnostics page, 2 or more. Default: 6."
          width={WIDTH.number}
          placeholder="6"
          fallback="6"
          value={conn.flappingChanges}
          onChange={(flappingChanges) => onConn({ flappingChanges })}
          error={flappingChangesError(conn.flappingChanges)}
        />
        <TextSetting
          label="Reopen within"
          aria="Reopen within"
          env="GRAFANA_REOPEN_WITHIN"
          managed={managed}
          description="Minutes after its card recovered that an alert firing again is the same incident and card; 0 turns it off. Default: 10."
          width={WIDTH.number}
          placeholder="10"
          fallback="10"
          value={conn.reopenWithin}
          onChange={(reopenWithin) => onConn({ reopenWithin })}
          error={reopenWithinError(conn.reopenWithin)}
        />
      </Section>
    </>
  );
}
