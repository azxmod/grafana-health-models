import { leftOutText } from './maintenance';

describe('the maintenance left out of an objective', () => {
  it('says it in hours and minutes', () => {
    expect(leftOutText(9000)).toBe('2 h 30 min maintenance left out of the objective');
    expect(leftOutText(1800)).toBe('30 min maintenance left out of the objective');
    expect(leftOutText(3600)).toBe('1 h maintenance left out of the objective');
    expect(leftOutText(30)).toBe('Less than a minute of maintenance left out of the objective');
    expect(leftOutText(undefined)).toBe('');
  });
});
