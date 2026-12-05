import React, { useState } from 'react';
import { Input, Select, Stack } from '@grafana/ui';

const PRESETS: Array<[number, string]> = [
  [30, '30 min'],
  [60, '1 h'],
  [120, '2 h'],
  [240, '4 h'],
  [480, '8 h'],
  [1440, '1 day'],
];
const CUSTOM = -1;

interface DurationProps {
  minutes: number;
  max: number;
  onChange: (minutes: number) => void;
}

/** "for": one dropdown, 30 min … 1 day, or Custom… with hours and minutes. */
export function DurationField({ minutes, max, onChange }: DurationProps) {
  const [custom, setCustom] = useState(() => !PRESETS.some(([m]) => m === minutes));
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  const set = (h: number, m: number) => onChange(Math.min(Math.max(0, h) * 60 + Math.max(0, m), max));
  return (
    <Stack gap={1} alignItems="center" wrap="nowrap">
      <Select
        aria-label="For"
        width={14}
        value={custom ? CUSTOM : minutes}
        options={[...PRESETS.map(([value, label]) => ({ value, label })), { value: CUSTOM, label: 'Custom…' }]}
        onChange={(o) => {
          if (o.value === CUSTOM) {
            setCustom(true);
          } else if (o.value !== undefined) {
            setCustom(false);
            onChange(o.value);
          }
        }}
      />
      {custom && (
        <>
          <Input
            type="number"
            aria-label="Duration hours"
            width={9}
            min={0}
            value={hours}
            suffix="h"
            onChange={(e) => set(Number(e.currentTarget.value), rest)}
          />
          <Input
            type="number"
            aria-label="Duration minutes"
            width={9}
            min={0}
            max={59}
            value={rest}
            suffix="min"
            onChange={(e) => set(hours, Number(e.currentTarget.value))}
          />
        </>
      )}
    </Stack>
  );
}
