import { FieldType, toDataFrame } from '@grafana/data';

import { ageText, alertsNoteOf, readAtOf, readNote } from './readAt';

const frame = (custom?: Record<string, unknown>) =>
  toDataFrame({ fields: [{ name: 'id', type: FieldType.string, values: ['a'] }], meta: { custom } });

describe('readAt', () => {
  it('reads when the poll last read the model from the graph frame', () => {
    expect(readAtOf([frame({ modelId: 'm', readAt: 1000 })])).toBe(1000);
    expect(readAtOf([frame({ modelId: 'm' })])).toBeUndefined();
    expect(readAtOf([frame({ readAt: 0 })])).toBeUndefined();
    expect(readAtOf([])).toBeUndefined();
  });

  it('says when the alerts shown are an older read', () => {
    expect(alertsNoteOf([frame({ alertsAgeSeconds: 125 })])).toBe('Alerts as of 2 min ago');
    expect(alertsNoteOf([frame({ modelId: 'm' })])).toBeUndefined();
    expect(alertsNoteOf([])).toBeUndefined();
  });

  it('says ages in short words', () => {
    expect(ageText(12_400)).toBe('12 s');
    expect(ageText(185_000)).toBe('3 min');
    expect(ageText(7_300_000)).toBe('2 h');
    expect(ageText(-5)).toBe('0 s');
  });

  it('says the states are as old as the read, and Unknown once it is too old', () => {
    const now = 10_000_000;
    expect(readNote(undefined, now)).toBeUndefined();
    expect(readNote(now - 20_000, now)).toEqual({ text: 'States as of 20 s ago', stale: false });
    expect(readNote(now - 11 * 60_000, now)).toEqual({
      text: 'Not read for 11 min: the states are Unknown',
      stale: true,
    });
  });
});
