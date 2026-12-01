import { FieldType, toDataFrame } from '@grafana/data';

import { achievedText, commitmentRows, missed } from './ModelCommitments';

const frame = toDataFrame({
  fields: [
    { name: 'Commitment', type: FieldType.string, values: ['Checkout', 'Search', 'Reports'] },
    { name: 'name', type: FieldType.string, values: ['checkout', 'search', 'reports'] },
    { name: 'State', type: FieldType.string, values: ['Unhealthy', 'Healthy', ''] },
    { name: 'Health objective', type: FieldType.number, values: [99.5, 99, null] },
    { name: 'Achieved', type: FieldType.number, values: [99.2, 99.987, null] },
    { name: 'Left out', type: FieldType.number, values: [9000, 0, 30] },
  ],
});

describe('the commitments of a model', () => {
  it('reads the commitments frame', () => {
    const rows = commitmentRows([frame]);
    expect(rows.map((r) => [r.title, r.name, r.state])).toEqual([
      ['Checkout', 'checkout', 'Unhealthy'],
      ['Search', 'search', 'Healthy'],
      ['Reports', 'reports', 'Unknown'],
    ]);
    expect(rows[2].achieved).toBeUndefined();
  });

  it('writes the share healthy over the objective, red when under it', () => {
    const [checkout, search, reports] = commitmentRows([frame]);
    expect(achievedText(checkout)).toBe('99.2 / 99.5');
    expect(missed(checkout)).toBe(true);
    expect(achievedText(search)).toBe('99.99 / 99');
    expect(missed(search)).toBe(false);
    expect(achievedText(reports)).toBe('—');
    expect(missed(reports)).toBe(false);
  });
});

describe('the maintenance left out of the objective', () => {
  it('reads the seconds left out of each commitment', () => {
    expect(commitmentRows([frame]).map((r) => r.leftOut)).toEqual([9000, undefined, 30]);
  });
});
