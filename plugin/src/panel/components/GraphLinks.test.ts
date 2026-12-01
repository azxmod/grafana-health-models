import { anchorDashAtEnd, crossesModel } from './GraphLinks';

const pathOf = (length: number) => {
  const attrs: Record<string, string> = {};
  const el = { getTotalLength: () => length, setAttribute: (k: string, v: string) => (attrs[k] = v) };
  return { el: el as unknown as SVGPathElement, attrs };
};

describe('anchorDashAtEnd', () => {
  it('puts the pattern so that two links of another length end in step', () => {
    // the pattern's phase at the end of a path is (length + offset) mod 10: the same for every link
    for (const length of [237, 412.5, 100, 99.9]) {
      const { el, attrs } = pathOf(length);
      anchorDashAtEnd(el);
      expect((length + Number(attrs['stroke-dashoffset'])) % 10).toBeCloseTo(0, 6);
    }
  });

  it('does nothing without an element or a path that can say its length', () => {
    expect(() => anchorDashAtEnd(null)).not.toThrow();
    expect(() => anchorDashAtEnd({} as SVGPathElement)).not.toThrow();
  });
});

describe('crossesModel', () => {
  const modelOf = new Map<string, string | undefined>([
    ['chat', undefined],
    ['gateway', 'hm-chat'],
    ['other', undefined],
  ]);
  it('marks a link where the model changes', () => {
    expect(crossesModel(modelOf, new Set(), 'chat', 'gateway')).toBe(true);
    expect(crossesModel(modelOf, new Set(), 'chat', 'other')).toBe(false);
  });
  it('keeps the links of a folded card, which holds the nested model root, solid', () => {
    expect(crossesModel(modelOf, new Set(['chat']), 'chat', 'gateway')).toBe(false);
  });
});
