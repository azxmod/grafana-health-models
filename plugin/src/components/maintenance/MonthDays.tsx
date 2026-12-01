import React, { useState } from 'react';
import { MultiSelect, Select, Stack, Input } from '@grafana/ui';

import { ORDINALS, Repeat, WEEKDAY_NAMES } from './repeat';

interface Props {
  repeat: Repeat;
  /** Changes the rule's fields. */
  onChange: (patch: Partial<Repeat>) => void;
}

/**
 * The month's days of a monthly rule, Outlook's two lines: "Day" (one or more days of the month) and "The" (one or more
 * of first to last, a weekday and an offset of 0 to 6 days). The line that isn't chosen stays visible, greyed, with what it
 * had; a click or focus in its controls chooses it.
 */
export function MonthDays({ repeat, onChange: set }: Props) {
  // What the greyed line of a monthly rule shows
  const [memo, setMemo] = useState({
    days: repeat.daysOfMonth?.length ? repeat.daysOfMonth : [15],
    ordinals: repeat.ordinals?.length ? repeat.ordinals : [1],
    weekday: repeat.weekdays[0] ?? 0,
    offset: repeat.offsetDays ?? 0,
  });
  return (
    <Stack direction="column" gap={1} data-testid="month-days">
      {(['day', 'weekday'] as const).map((mode) => {
        const active = (repeat.daysOfMonth?.length ? 'day' : 'weekday') === mode;
        // The other line stays visible, greyed; a click or focus in its controls selects it
        const choose = () => {
          if (!active) {
            set(
              mode === 'day'
                ? { daysOfMonth: memo.days, ordinals: undefined, offsetDays: undefined, weekdays: [] }
                : {
                    daysOfMonth: undefined,
                    ordinals: memo.ordinals,
                    offsetDays: memo.offset,
                    weekdays: [memo.weekday],
                  }
            );
          }
        };
        return (
          <div
            key={mode}
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              alignItems: 'center',
              gap: 8,
              opacity: active ? 1 : 0.55,
            }}
            onMouseDownCapture={choose}
            onFocusCapture={choose}
          >
            <label style={{ display: 'flex', alignItems: 'center', gap: 6, width: 64 }}>
              <input type="radio" name="monthly-on" checked={active} onChange={choose} />
              {mode === 'day' ? 'Day' : 'The'}
            </label>
            {mode === 'day' ? (
              <MultiSelect
                aria-label="Days of the month"
                width={24}
                closeMenuOnSelect={false}
                value={repeat.daysOfMonth?.length ? repeat.daysOfMonth : memo.days}
                options={Array.from({ length: 31 }, (_, i) => ({ value: i + 1, label: String(i + 1) }))}
                onChange={(o) => {
                  const days = o
                    .map((x) => x.value ?? 0)
                    .filter(Boolean)
                    .sort((x, y) => x - y);
                  if (days.length > 0) {
                    setMemo({ ...memo, days });
                    set({ daysOfMonth: days, ordinals: undefined, offsetDays: undefined, weekdays: [] });
                  }
                }}
              />
            ) : (
              <>
                <MultiSelect
                  aria-label="Ordinals"
                  width={24}
                  closeMenuOnSelect={false}
                  value={repeat.ordinals?.length ? repeat.ordinals : memo.ordinals}
                  options={ORDINALS.map(([value, label]) => ({ value, label }))}
                  onChange={(o) => {
                    const ordinals = ORDINALS.map(([v]) => v).filter((v) => o.some((x) => x.value === v));
                    if (ordinals.length > 0) {
                      setMemo({ ...memo, ordinals });
                      set({
                        daysOfMonth: undefined,
                        ordinals,
                        offsetDays: repeat.offsetDays ?? memo.offset,
                        weekdays: [repeat.weekdays[0] ?? memo.weekday],
                      });
                    }
                  }}
                />
                <Select
                  aria-label="Weekday"
                  width={15}
                  value={repeat.weekdays[0] ?? memo.weekday}
                  options={WEEKDAY_NAMES.map((label, value) => ({ value, label }))}
                  onChange={(o) => {
                    if (o.value !== undefined) {
                      setMemo({ ...memo, weekday: o.value });
                      set({
                        daysOfMonth: undefined,
                        ordinals: repeat.ordinals ?? memo.ordinals,
                        offsetDays: repeat.offsetDays ?? memo.offset,
                        weekdays: [o.value],
                      });
                    }
                  }}
                />
                <Input
                  type="number"
                  aria-label="Offset days"
                  width={13}
                  min={0}
                  max={6}
                  prefix="+"
                  suffix="days"
                  value={repeat.offsetDays ?? memo.offset}
                  onChange={(e) => {
                    const offset = Math.min(Math.max(Math.floor(Number(e.currentTarget.value)) || 0, 0), 6);
                    setMemo({ ...memo, offset });
                    set({
                      daysOfMonth: undefined,
                      ordinals: repeat.ordinals ?? memo.ordinals,
                      offsetDays: offset,
                      weekdays: [repeat.weekdays[0] ?? memo.weekday],
                    });
                  }}
                />
              </>
            )}
          </div>
        );
      })}
    </Stack>
  );
}
