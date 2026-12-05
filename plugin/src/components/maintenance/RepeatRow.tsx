import React, { useState } from 'react';
import { css } from '@emotion/css';
import { dateTime, dateTimeFormat, GrafanaTheme2 } from '@grafana/data';
import {
  Button,
  DateTimePicker,
  Input,
  RadioButtonGroup,
  Select,
  Stack,
  Text,
  TimeOfDayPicker,
  useStyles2,
} from '@grafana/ui';

import { LabelText } from '../FieldLabel';
import { DurationField } from './DurationField';
import { MonthDays } from './MonthDays';
import { MAX_DAYS, resolveTime, When } from './maintenanceResource';
import { defaultRepeat, MAX_INTERVAL, MAX_REPEAT_MINUTES, Repeat, repeatLine, RepeatUnit, WEEKDAYS } from './repeat';

interface Props {
  /** The repeat rule; none: the window happens once (then `when` is its time). */
  repeat?: Repeat;
  onRepeat: (r: Repeat | undefined) => void;
  when: When;
  onWhen: (w: When) => void;
  /** The time zone the times are in (the Schedule box's title row has the control that changes it). */
  zone: string;
  now: number;
  /** A running window keeps its kind and, once, its start: only "for" changes. */
  running: boolean;
}

/**
 * The Repeats row of the form: Once | Every, in the shape of Azure Update Manager's maintenance schedule, compact
 * and wrapping with the drawer's width. Once: Starts (a date and time, default now) and "for". Every: N
 * days, weeks or months, "at" and "for"; for weeks the weekdays, for months Day (several) or The first … last
 * weekday (several ordinals, one weekday, an offset in days); then Starts on, Ends (Never or a date) and, small at the
 * right, the line in words with the next occurrence. The time zone is the Schedule box's action (ZoneControl).
 */
export function RepeatRow({ repeat, onRepeat, when, onWhen, zone, now, running }: Props) {
  const styles = useStyles2(getStyles);
  const from = resolveTime(when.from, now);
  const to = resolveTime(when.to, now);
  const start = running ? (from ?? now) : Math.max(from ?? now, now);
  const onceMinutes = to === undefined ? 60 : Math.max(1, Math.round((to - start) / 60_000));
  const endText = dateTimeFormat(start + onceMinutes * 60_000, { timeZone: zone, format: 'D MMM HH:mm' });
  const [endsOn, setEndsOn] = useState(() => !!repeat?.until);
  const set = (patch: Partial<Repeat>) => repeat && onRepeat({ ...repeat, ...patch });
  const setOnceLength = (minutes: number) =>
    onWhen({ from: when.from, to: typeof when.from === 'string' ? `now+${minutes}m` : start + minutes * 60_000 });
  const setUnit = (unit: RepeatUnit) => {
    if (!repeat || unit === repeat.unit) {
      return;
    }
    set(
      unit === 'month'
        ? { unit, daysOfMonth: [15], ordinals: undefined, offsetDays: undefined, weekdays: [] }
        : {
            unit,
            daysOfMonth: undefined,
            ordinals: undefined,
            offsetDays: undefined,
            weekdays: repeat.weekdays.length ? repeat.weekdays : [0],
          }
    );
  };
  const plural = (unit: string) => (repeat && repeat.interval > 1 ? `${unit}s` : unit);
  const atValue = repeat ? dateTime(`2000-01-01 ${repeat.at}`) : undefined;
  return (
    <div className={styles.rows} data-testid="repeat-row">
      <Stack gap={2} wrap="wrap" alignItems="flex-start">
        <Labeled label="Repeats">
          <RadioButtonGroup
            aria-label="Repeats"
            value={repeat ? 'repeating' : 'once'}
            // A running window keeps its kind: a once window can't become a repeating one while it runs, nor the reverse
            disabled={running}
            options={[
              { label: 'Once', value: 'once' },
              { label: 'Every', value: 'repeating' },
            ]}
            onChange={(v) => onRepeat(v === 'once' ? undefined : defaultRepeat(now))}
          />
        </Labeled>
        {!repeat && (
          <>
            <Labeled label={running ? 'Started' : 'Starts'}>
              {running ? (
                <Input
                  aria-label="Starts"
                  width={22}
                  value={dateTimeFormat(start, { timeZone: zone, format: 'D MMM HH:mm' })}
                  readOnly
                />
              ) : (
                <Stack gap={1} alignItems="center" wrap="nowrap">
                  <DateTimePicker
                    date={dateTime(start)}
                    minDate={new Date()}
                    timeZone={zone}
                    onChange={(d) => d && onWhen({ from: d.valueOf(), to: d.valueOf() + onceMinutes * 60_000 })}
                  />
                  {typeof when.from !== 'string' && (
                    <Button
                      size="sm"
                      variant="secondary"
                      fill="text"
                      onClick={() => onWhen({ from: 'now', to: `now+${onceMinutes}m` })}
                    >
                      Now
                    </Button>
                  )}
                </Stack>
              )}
            </Labeled>
            <Labeled label="for">
              <DurationField minutes={onceMinutes} max={MAX_DAYS * 24 * 60} onChange={setOnceLength} />
            </Labeled>
            {/* an empty label above keeps the text on the controls' row, centered with the inputs */}
            <Labeled label={' '}>
              <div className={styles.centered}>
                <Text variant="bodySmall" color="secondary" data-testid="maintenance-fact">
                  {`ends ${endText}`}
                </Text>
              </div>
            </Labeled>
          </>
        )}
        {repeat && (
          <>
            <Labeled label="Every">
              <Stack gap={1} alignItems="center" wrap="nowrap">
                <Input
                  type="number"
                  aria-label="Repeat interval"
                  width={8}
                  min={1}
                  max={MAX_INTERVAL}
                  value={repeat.interval}
                  onChange={(e) => set({ interval: Math.floor(Number(e.currentTarget.value)) || 1 })}
                />
                <Select
                  aria-label="Unit"
                  width={13}
                  value={repeat.unit}
                  options={(['day', 'week', 'month'] as const).map((u) => ({ value: u, label: plural(u) }))}
                  onChange={(o) => o.value && setUnit(o.value)}
                />
              </Stack>
            </Labeled>
            <Labeled label="at">
              <TimeOfDayPicker value={atValue} minuteStep={5} onChange={(d) => d && set({ at: d.format('HH:mm') })} />
            </Labeled>
            <Labeled label="for">
              <DurationField
                minutes={repeat.minutes}
                max={MAX_REPEAT_MINUTES}
                onChange={(minutes) => set({ minutes })}
              />
            </Labeled>
          </>
        )}
      </Stack>
      {repeat?.unit === 'week' && (
        <Labeled label="On">
          <Stack gap={0.5} wrap="wrap">
            {WEEKDAYS.map(([day, name]) => {
              const on = repeat.weekdays.includes(day);
              return (
                <Button
                  key={day}
                  size="sm"
                  variant={on ? 'primary' : 'secondary'}
                  aria-pressed={on}
                  onClick={() =>
                    set({ weekdays: on ? repeat.weekdays.filter((d) => d !== day) : [...repeat.weekdays, day] })
                  }
                >
                  {name}
                </Button>
              );
            })}
          </Stack>
        </Labeled>
      )}
      {repeat?.unit === 'month' && <MonthDays repeat={repeat} onChange={set} />}
      {repeat && (
        <Stack gap={2} alignItems="center" wrap="wrap">
          <Stack gap={1} alignItems="center" wrap="nowrap">
            <LabelText>Starts on</LabelText>
            <Input
              type="date"
              aria-label="Starts on"
              width={20}
              value={repeat.startsOn}
              onChange={(e) => set({ startsOn: e.currentTarget.value })}
            />
          </Stack>
          <Stack gap={1} alignItems="center" wrap="nowrap">
            <LabelText>Ends</LabelText>
            <Select
              aria-label="Ends"
              width={16}
              value={endsOn ? 'on' : 'never'}
              options={[
                { value: 'never', label: 'Never' },
                { value: 'on', label: 'On date…' },
              ]}
              onChange={(o) => {
                setEndsOn(o.value === 'on');
                if (o.value !== 'on') {
                  set({ until: undefined });
                }
              }}
            />
            {endsOn && (
              <Input
                type="date"
                aria-label="Until"
                width={20}
                value={repeat.until ?? ''}
                onChange={(e) => set({ until: e.currentTarget.value })}
              />
            )}
          </Stack>
        </Stack>
      )}
      {repeat && (
        <Text variant="bodySmall" color="secondary" data-testid="repeat-line">
          {`${repeatLine(repeat, now, repeat.location)} (${repeat.location})`}
        </Text>
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  rows: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  labeled: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  centered: css({ display: 'flex', alignItems: 'center', height: theme.spacing(3.5) }),
});

/** A label over its control, one layout for every pair of the rows: the same label line, the same gap, so the controls share a top. */
function Labeled({ label, children }: { label: React.ReactNode; children: React.ReactNode }) {
  const s = useStyles2(getStyles);
  return (
    <div className={s.labeled}>
      <LabelText>{label}</LabelText>
      {children}
    </div>
  );
}
