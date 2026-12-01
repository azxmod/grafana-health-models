import React from 'react';
import { render, screen } from '@testing-library/react';
import { FieldType, toDataFrame } from '@grafana/data';

import { endingText, incidentRows, IncidentsList } from './IncidentsList';
import { evaluatedText, signalRows, SignalsList } from './SignalsList';

jest.mock('@grafana/runtime', () => ({ config: { appSubUrl: '' }, locationService: { push: jest.fn() } }));

const strings = (name: string, values: string[]) => ({ name, type: FieldType.string, values });

const signals = toDataFrame({
  fields: [
    strings('Name', ['Latency', 'Errors']),
    strings('Type', ['Azure Monitor metric', 'Log Analytics query']),
    strings('Status', ['Healthy', 'Unknown']),
    strings('Thresholds (D/U)', ['> 500 ms / > 900 ms', '> 5 / > 10']),
    strings('Result', ['120 ms', '–']),
    { name: 'Last evaluated', type: FieldType.time, values: [Date.UTC(2026, 10, 1, 10, 0, 0), null] },
    strings('Info', ['How it is evaluated', '']),
    strings('Result info', ['', '']),
    strings('Error', ['', 'The query timed out after 30 seconds on workspace w']),
    strings('exploreUrl', ['/explore?left=1', '']),
  ],
});

describe('SignalsList', () => {
  it('reads a row per signal, a missing time as undefined', () => {
    const rows = signalRows([signals]);
    expect(rows.map((r) => r.name)).toEqual(['Latency', 'Errors']);
    expect(rows[0].evaluated).toBe(Date.UTC(2026, 10, 1, 10, 0, 0));
    expect(rows[1].evaluated).toBeUndefined();
  });

  it('shows every column, the error in full and a Query link only for a signal that has one', () => {
    render(<SignalsList frames={[signals]} timeZone="utc" />);
    expect(screen.getByText('Azure Monitor metric')).toBeTruthy();
    expect(screen.getByText('The query timed out after 30 seconds on workspace w')).toBeTruthy();
    const links = screen.getAllByRole('link');
    expect(links).toHaveLength(1);
    expect(links[0].getAttribute('href')).toBe('/explore?left=1');
  });

  it('leaves out Type and the query icon in the drawer', () => {
    render(<SignalsList frames={[signals]} timeZone="utc" compact />);
    expect(screen.queryByText('Azure Monitor metric')).toBeNull();
    expect(screen.queryAllByRole('link')).toHaveLength(0);
    expect(screen.getByText('Latency')).toBeTruthy();
  });

  it('names the entity of a signal that is not the picked one', () => {
    const folded = toDataFrame({
      fields: [strings('Name', ['Latency']), strings('Status', ['Healthy']), strings('Entity', ['Chat root'])],
    });
    expect(signalRows([folded])[0].entity).toBe('Chat root');
    render(<SignalsList frames={[folded]} timeZone="utc" />);
    expect(screen.getByText('Chat root ·')).toBeTruthy();
  });

  it('says so without signals', () => {
    render(<SignalsList frames={[]} timeZone="utc" />);
    expect(screen.getByText('No signals')).toBeTruthy();
  });

  it('gives the time of today and the day and time before', () => {
    const now = Date.UTC(2026, 10, 2, 12, 0, 0);
    expect(evaluatedText(Date.UTC(2026, 10, 2, 8, 5, 3), 'utc', now)).toBe('08:05:03');
    expect(evaluatedText(Date.UTC(2026, 10, 1, 8, 5, 3), 'utc', now)).toBe('1 Nov 08:05');
    expect(evaluatedText(undefined, 'utc', now)).toBe('–');
  });
});

describe('IncidentsList', () => {
  const alerts = toDataFrame({
    fields: [
      { name: 'Fired', type: FieldType.time, values: [Date.UTC(2026, 10, 1, 10, 0, 0)] },
      { name: 'firedMs', type: FieldType.number, values: [Date.UTC(2026, 10, 1, 10, 0, 0)] },
      strings('Severity', ['Sev1']),
      { name: 'Resolved', type: FieldType.time, values: [null] },
      strings('Ending', ['']),
      strings('Description', ['Latency is high']),
      { name: 'Incident', type: FieldType.number, values: [7] },
      strings('entityName', ['web']),
      strings('modelId', ['custom/shop']),
    ],
  });

  it('links a row to the incident in the app', () => {
    const [row] = incidentRows([alerts]);
    expect(row.incident).toBe(7);
    expect(row.resolved).toBeUndefined();
    expect(row.href).toBe(
      `/a/azxmod-healthmodels-app/alerts?alert=custom%2Fshop|web|${Date.UTC(2026, 10, 1, 10, 0, 0)}`
    );
  });

  it('draws the rows', () => {
    render(<IncidentsList frames={[alerts]} timeZone="utc" />);
    expect(screen.getByText('#7')).toBeTruthy();
    expect(screen.getByText('1 Nov 10:00')).toBeTruthy();
    expect(screen.getByText('Latency is high')).toBeTruthy();
  });

  it('names how an incident ended', () => {
    expect(endingText('')).toBe('');
    expect(endingText('resolved')).toBe('Resolved manually');
    expect(endingText('aged')).toBe('Closed');
  });
});
