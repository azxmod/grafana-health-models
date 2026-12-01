import { readFileSync } from 'fs';
import { join } from 'path';

import { cardIcon, HEALTH_MODEL_ICON, ICON_NAMES, ICON_PATHS, iconShape, isInlineIcon } from './icons';

// The schema is generated from the Go Icons list, the icons a catalog may name (check.sh keeps it current)
const SCHEMA = join(__dirname, '../../schemas/resourcetypes-v1.json');
const GO_LIST = join(__dirname, '../../pkg/engine/healthmodels/resourcetypes/icons.gen.go');

describe('the icons a resource type catalog may name', () => {
  const icons: string[] = JSON.parse(readFileSync(SCHEMA, 'utf8')).properties.types.items.properties.icon.enum;

  it('are all drawn inline by the panel', () => {
    expect(icons.length).toBeGreaterThanOrEqual(170);
    for (const name of icons) {
      expect(isInlineIcon(name)).toBe(true);
      const shape = iconShape(name as (typeof ICON_NAMES)[number]);
      expect(shape.viewBox).toMatch(/^-?[\d.]+( -?[\d.]+){3}$/);
      expect(shape.path ?? shape.markup).toMatch(/^[<M]/);
    }
  });

  it('are the same set as the generated Go list and the inline icons', () => {
    const go = [...readFileSync(GO_LIST, 'utf8').matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    expect([...go].sort()).toEqual([...icons].sort());
    expect([...ICON_NAMES]).toEqual([...icons].sort());
  });

  it('keep the paths of the plain icons exactly', () => {
    expect(ICON_PATHS.cloud).toMatch(/^M18\.42,9\.21/);
  });
});

describe('cardIcon', () => {
  it("prefers the resource type's icon over the kind's", () => {
    expect(cardIcon('bolt', 'Resource', false)).toBe('bolt');
  });
  it('falls back to the kind, and for an icon the panel does not draw', () => {
    expect(cardIcon(undefined, 'Database', false)).toBe('database');
    expect(cardIcon('nope', 'UserFlow', false)).toBe('user');
    expect(cardIcon('', undefined, false)).toBe('cube');
  });
  it('draws any icon of the set', () => {
    expect(cardIcon('cloud-upload', 'Resource', false)).toBe('cloud-upload');
  });
  it('keeps the heart on a root only', () => {
    expect(cardIcon('bolt', 'Resource', true)).toBe(HEALTH_MODEL_ICON);
  });
});
