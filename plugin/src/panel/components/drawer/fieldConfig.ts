import { DataFrame, FieldConfigSource, MappingType, ValueMapping } from '@grafana/data';

import { STATE_COLORS } from '../../data';

// The field config of the Resource Health events table

export const NONE: FieldConfigSource = { defaults: {}, overrides: [] };

/**
 * The overrides set on the fields themselves: PanelRenderer applies standard overrides (mappings, links) but not
 * the table's custom ones (width, cell type, hidden).
 */
export function withConfig(frames: DataFrame[], config?: FieldConfigSource): DataFrame[] {
  if (!config) {
    return frames;
  }
  return frames.map((f) => ({
    ...f,
    fields: f.fields.map((field) => {
      const cfg: Record<string, any> = { ...field.config, custom: { ...field.config.custom } };
      for (const o of config.overrides) {
        if (o.matcher.id === 'byName' && o.matcher.options === field.name) {
          for (const p of o.properties) {
            const [head, key] = p.id.split('.');
            key ? (cfg[head][key] = p.value) : (cfg[head] = p.value);
          }
        }
      }
      return { ...field, config: cfg };
    }),
  }));
}

const colorText = { id: 'custom.cellOptions', value: { type: 'color-text' } };
const byName = (name: string, ...properties: Array<{ id: string; value: unknown }>) => ({
  matcher: { id: 'byName', options: name },
  properties,
});

/** Markdown to the plain text of a native tooltip. */
export const plainInfo = (md: string) =>
  md
    .replace(/```[a-z]*\n?/g, '')
    .replace(/`|\*\*/g, '')
    .replace(/^#+ /gm, '')
    .replace(/\n{3,}/g, '\n\n')
    .trim();

const availability: ValueMapping[] = [
  {
    type: MappingType.ValueToText,
    options: Object.fromEntries(
      [
        ['Available', STATE_COLORS.Healthy],
        ['Degraded', STATE_COLORS.Degraded],
        ['Unavailable', STATE_COLORS.Unhealthy],
        ['Unknown', STATE_COLORS.Unknown],
      ].map(([value, color], index) => [value, { color, index }])
    ),
  },
];
const dash = { id: 'noValue', value: '–' };
export const RESOURCE_HEALTH: FieldConfigSource = {
  defaults: {},
  overrides: [
    byName('Time', { id: 'unit', value: 'dateTimeAsLocal' }, { id: 'custom.width', value: 190 }),
    byName('State', dash, { id: 'mappings', value: availability }, colorText, { id: 'custom.width', value: 130 }),
    byName('Title', { id: 'custom.width', value: 260 }),
    byName('Reason', dash, { id: 'custom.width', value: 170 }),
    byName('Cause', dash, { id: 'custom.width', value: 160 }),
  ],
};
