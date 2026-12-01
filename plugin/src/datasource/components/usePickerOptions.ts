import { useEffect, useId, useMemo, useState } from 'react';
import { ComboboxOption } from '@grafana/ui';
import { getTemplateSrv } from '@grafana/runtime';

import { listQuery, ListOptions, loadOptions, OptionsSource, Picker, variableOptions, withValue } from '../options';
import { HealthModelQuery } from '../types';

/**
 * A picker's options: its list for what's chosen above it (the model, and the entity for signals, as the
 * template service resolves them now; reloaded when that changes), then the dashboard's variables, with the
 * current value in them. Until the list for the current dependencies arrives, only the variables: a list or error
 * for other dependencies is never shown, and a late answer for them is dropped.
 */
export function usePickerOptions(
  datasource: OptionsSource,
  picker: Picker,
  query: HealthModelQuery
): { options: Array<ComboboxOption<string>>; error?: string; loading: boolean } {
  const templates = getTemplateSrv();
  const key = JSON.stringify(listQuery(picker, query, templates) ?? null);
  const requestKey = useId();
  const [loaded, setLoaded] = useState<ListOptions & { key?: string }>({ options: [] });
  useEffect(() => {
    let current = true;
    loadOptions(datasource, picker, query, getTemplateSrv(), requestKey).then(
      (r) => current && setLoaded({ ...r, key })
    );
    return () => {
      current = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key stands for the query fields the list depends on
  }, [datasource, picker, key, requestKey]);

  const loading = loaded.key !== key;
  const list = loading ? undefined : loaded;
  const value = query[picker] || undefined;
  // The same array until something changes, so the Combobox doesn't reset what is being typed on a re-render
  const variables = JSON.stringify(variableOptions(templates));
  const options = useMemo(
    () => withValue([...(list?.options ?? []), ...JSON.parse(variables)], value),
    [list, variables, value]
  );
  return { options, error: list?.error, loading };
}
