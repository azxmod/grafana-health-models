import { rowOfIncident } from './useIncidentParam';

const found = { number: 9, modelId: 'm', entity: 'checkout', fired: 1_795_232_097_000, ended: true };
const row = { modelId: 'm', entityName: 'Checkout', fired: 1_795_232_097_400 };

describe('rowOfIncident', () => {
  test('is the list row of the incident, whatever the case of the entity and the rounding of the time', () => {
    expect(rowOfIncident(found, [{ modelId: 'm', entityName: 'search', fired: found.fired }, row])).toBe(row);
  });

  test('is none for another model, another entity or a time far away', () => {
    expect(rowOfIncident(found, [{ ...row, modelId: 'x' }])).toBeUndefined();
    expect(rowOfIncident(found, [{ ...row, entityName: 'search' }])).toBeUndefined();
    expect(rowOfIncident(found, [{ ...row, fired: found.fired + 60_000 }])).toBeUndefined();
    expect(rowOfIncident(undefined, [row])).toBeUndefined();
  });
});
