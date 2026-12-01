import React, { useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2, SelectableValue } from '@grafana/data';
import { Button, Icon, Input, Select, Stack, Text, useStyles2 } from '@grafana/ui';

import { copyText } from '../../../clipboard';
import { IconSvg } from '../../../panel/components/InlineIcon';
import { ICON_NAMES, isInlineIcon } from '../../../panel/icons';

/** An icon of the inline set, drawn as the graph's cards draw it (nothing is fetched). */
export function InlineIcon({ name, size = 16 }: { name: string; size?: number }) {
  return isInlineIcon(name) ? (
    <IconSvg name={name} px={size} style={{ verticalAlign: undefined }} />
  ) : (
    <span style={{ display: 'inline-block', width: size, height: size }} />
  );
}

const NONE = '';

// One options array for every row's Select: the options are built once, not per row and render.
let shared: { source: string[]; options: Array<SelectableValue<string>> } | undefined;
function iconOptions(icons: string[]): Array<SelectableValue<string>> {
  if (shared?.source !== icons) {
    shared = {
      source: icons,
      options: [{ value: NONE, label: 'none' }, ...icons.filter(isInlineIcon).map((i) => ({ value: i, label: i }))],
    };
  }
  return shared.options;
}

/** The icon column's Select: every icon drawn with its name, searchable; "none" keeps the portal kind's icon. */
export function IconSelect({
  value,
  icons,
  label,
  disabled,
  onChange,
}: {
  value: string;
  icons: string[];
  label: string;
  disabled?: boolean;
  onChange: (icon: string) => void;
}) {
  const s = useStyles2(getStyles);
  const options = iconOptions(icons);
  return (
    <Select
      width={28}
      aria-label={label}
      isSearchable
      value={options.find((o) => o.value === value) ?? { value, label: value }}
      options={options}
      disabled={disabled}
      formatOptionLabel={(o) => (
        <span className={s.option}>
          <InlineIcon name={o.value ?? NONE} /> {o.label}
        </span>
      )}
      onChange={(o) => onChange(o.value ?? NONE)}
    />
  );
}

/** The icons whose name contains the text (ignoring case), in name order. */
export const filterIcons = (names: string[], text: string): string[] => {
  const q = text.trim().toLowerCase();
  return q ? names.filter((n) => n.includes(q)) : names;
};

/** The Icons tab: the icons in a grid with their names and a search box; a click copies a name, the value of a YAML file's `icon` field. */
export function IconsTab({
  icons = ICON_NAMES,
  query: given,
  onQuery,
}: {
  icons?: string[];
  /** The search, when the page keeps it (in its URL); else the tab does. */
  query?: string;
  onQuery?: (text: string) => void;
}) {
  const s = useStyles2(getStyles);
  const [own, setOwn] = useState('');
  const query = given ?? own;
  const setQuery = (text: string) => (onQuery ? onQuery(text) : setOwn(text));
  const [copy, setCopy] = useState<{ name: string; ok: boolean }>();
  const shown = filterIcons(icons, query);
  const copyName = async (name: string) => setCopy({ name, ok: await copyText(name) });
  return (
    <div>
      <p className={s.hint}>
        Grafana&apos;s Unicons-style icons ({icons.length}). Click an icon to copy its name, the value of a YAML
        file&apos;s <code>icon</code> field.
      </p>
      <Stack gap={1} alignItems="center">
        <Input
          width={40}
          prefix={<Icon name="search" />}
          placeholder="Search icons…"
          aria-label="Search icons"
          value={query}
          onChange={(e) => {
            setQuery(e.currentTarget.value);
            setCopy(undefined);
          }}
        />
        {/* At the end of the search row, as on the lists: disabled while the search is empty */}
        <Button
          variant="secondary"
          fill="text"
          icon="times"
          disabled={!query}
          aria-label="Clear filters"
          tooltip="Clear filters"
          onClick={() => {
            setQuery('');
            setCopy(undefined);
          }}
        >
          Clear
        </Button>
      </Stack>
      <div className={s.status} role="status">
        {copy ? (
          <Text color={copy.ok ? 'success' : 'error'}>
            {copy.ok ? `Copied ${copy.name}` : `Couldn't copy ${copy.name}: select its name and copy it manually`}
          </Text>
        ) : (
          <Text color="secondary">{shown.length} shown</Text>
        )}
      </div>
      <ul className={s.grid}>
        {shown.map((i) => (
          <li key={i}>
            <button type="button" className={s.cell} title={`Copy ${i}`} onClick={() => copyName(i)}>
              <InlineIcon name={i} size={24} />
              <span className={s.name}>{i}</span>
            </button>
          </li>
        ))}
      </ul>
      {shown.length === 0 && <Text color="secondary">No icon matches.</Text>}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  option: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(1) }),
  hint: css({ color: theme.colors.text.secondary, margin: theme.spacing(1, 0) }),
  status: css({ margin: theme.spacing(1, 0), minHeight: theme.spacing(3) }),
  grid: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fill, minmax(120px, 1fr))',
    gap: theme.spacing(1),
  }),
  cell: css({
    width: '100%',
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    padding: theme.spacing(1),
    background: 'transparent',
    color: theme.colors.text.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    cursor: 'pointer',
    '&:hover, &:focus-visible': { background: theme.colors.action.hover, borderColor: theme.colors.border.medium },
  }),
  name: css({ fontSize: theme.typography.bodySmall.fontSize, wordBreak: 'break-word', textAlign: 'center' }),
});
