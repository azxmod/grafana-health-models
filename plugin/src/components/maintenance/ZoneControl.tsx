import React, { useMemo, useState } from 'react';
import { Button, Combobox, Toggletip } from '@grafana/ui';

/** The zone's offset from UTC now, "UTC+01:00"; none for a zone the browser doesn't know. */
export function offsetText(zone: string, now = Date.now()): string {
  try {
    const part = new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'longOffset' })
      .formatToParts(new Date(now))
      .find((p) => p.type === 'timeZoneName')?.value;
    return part === 'GMT' ? 'UTC+00:00' : (part ?? '').replace('GMT', 'UTC');
  } catch {
    return '';
  }
}

/** The zones to choose from: the browser's IANA list and UTC, each with its offset from UTC now as the description. */
function zoneOptions(current: string) {
  let names: string[] = [];
  try {
    names = Intl.supportedValuesOf('timeZone');
  } catch {
    // an older browser: the current zone and UTC
  }
  const all = Array.from(new Set(['UTC', ...names, current]));
  return all.map((zone) => ({ value: zone, label: zone, description: offsetText(zone) }));
}

interface Props {
  value: string;
  onChange: (zone: string) => void;
}

/**
 * The time zone of a schedule: a small "Europe/Madrid · UTC+01:00" button with a globe, the action in the Schedule box's title row.
 * It opens a searchable list of the IANA zones in a popover, each with its offset from UTC; choosing one closes it. The
 * browser's zone is the default.
 */
export function ZoneControl({ value, onChange }: Props) {
  const [open, setOpen] = useState(false);
  const options = useMemo(() => zoneOptions(value), [value]);
  return (
    <Toggletip
      show={open}
      onClose={() => setOpen(false)}
      onOpen={() => setOpen(true)}
      closeButton={false}
      placement="bottom-end"
      content={
        <div style={{ width: 320 }} data-testid="zone-picker">
          <Combobox
            aria-label="Time zone"
            options={options}
            value={value}
            placeholder="Search the zones"
            onChange={(o) => {
              onChange(o.value);
              setOpen(false);
            }}
          />
        </div>
      }
    >
      <Button size="sm" variant="secondary" fill="text" icon="globe" aria-label={`Time zone: ${value}`}>
        {[value, offsetText(value)].filter(Boolean).join(' · ')}
      </Button>
    </Toggletip>
  );
}
