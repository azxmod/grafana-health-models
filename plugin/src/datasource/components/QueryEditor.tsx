import React from 'react';
import { Combobox, ComboboxOption, InlineField, InlineSwitch, RadioButtonGroup, Stack } from '@grafana/ui';
import { QueryEditorProps, SelectableValue } from '@grafana/data';
import { DataSource } from '../datasource';
import { Picker } from '../options';
import { usePickerOptions } from './usePickerOptions';
import { Aggregation, Format, HealthModelQuery, HealthModelsOptions, QUERY_TYPES, QueryType } from '../types';

type Props = QueryEditorProps<DataSource, HealthModelQuery, HealthModelsOptions>;

const queryTypes: Array<ComboboxOption<QueryType>> = (Object.keys(QUERY_TYPES) as QueryType[]).map((value) => ({
  value,
  label: QUERY_TYPES[value].label,
  description: QUERY_TYPES[value].description,
}));
const aggregations: Array<ComboboxOption<Aggregation>> = [
  { label: 'Average', value: 'avg' },
  { label: 'Min', value: 'min' },
  { label: 'Max', value: 'max' },
  { label: 'Last', value: 'last' },
];
const formats: Array<SelectableValue<Format>> = [
  { label: 'Value', value: 'value' },
  { label: 'Health state', value: 'state' },
  { label: 'Both', value: 'both' },
];

export function QueryEditor({ datasource, query, onChange, onRunQuery }: Props) {
  const queryType = query.queryType ?? 'signalHistory';
  const spec = QUERY_TYPES[queryType];
  const set = (patch: Partial<HealthModelQuery>, run = false) => {
    onChange({ ...query, ...patch });
    if (run) {
      onRunQuery();
    }
  };
  const picker = (key: Picker, width: number, placeholder: string) => (
    <PickerField
      datasource={datasource}
      query={query}
      picker={key}
      width={width}
      placeholder={placeholder}
      onChange={(value) => set({ [key]: value }, true)}
    />
  );

  return (
    <Stack direction="column" gap={1}>
      <InlineField label="Query" labelWidth={16} tooltip={spec.description}>
        <Combobox
          options={queryTypes}
          value={queryType}
          onChange={(v) => set({ queryType: v.value }, true)}
          width={30}
        />
      </InlineField>
      {spec.model && (
        <InlineField
          label="Health model"
          labelWidth={16}
          tooltip="The health model (stored as its ID); a variable such as $model, or any ID typed in"
        >
          {picker('modelId', 80, 'Choose a health model')}
        </InlineField>
      )}
      {(spec.entity !== 'none' || spec.signal) && (
        <Stack gap={0}>
          {spec.entity !== 'none' && (
            <InlineField
              label="Entity"
              labelWidth={16}
              tooltip={`The entity (stored as its name, not its display name); a variable or any name typed in${spec.entity === 'optional' ? '. Empty = all entities' : ''}`}
            >
              {picker('entity', 30, spec.entity === 'optional' ? 'All entities' : 'Choose an entity')}
            </InlineField>
          )}
          {spec.signal && (
            <InlineField
              label="Signal"
              labelWidth={10}
              tooltip="The signal (stored as its name); a variable or any name typed in"
            >
              {picker('signal', 30, 'Choose a signal')}
            </InlineField>
          )}
        </Stack>
      )}
      {queryType === 'alerts' && (
        <InlineField
          label="Active only"
          labelWidth={16}
          tooltip="Only the alerts firing now, including those that fired before the time range"
        >
          <InlineSwitch
            value={query.activeOnly ?? false}
            onChange={(e) => set({ activeOnly: e.currentTarget.checked }, true)}
          />
        </InlineField>
      )}
      {queryType === 'signalHistory' && (
        <Stack gap={0}>
          <InlineField
            label="Downsampling"
            labelWidth={16}
            tooltip="How values are combined when there are more points than the panel can show"
          >
            <Combobox
              options={aggregations}
              value={query.aggregation ?? 'avg'}
              onChange={(v) => set({ aggregation: v.value }, true)}
              width={16}
            />
          </InlineField>
          <InlineField label="Return" labelWidth={10}>
            <RadioButtonGroup
              options={formats}
              value={query.format ?? 'value'}
              onChange={(v) => set({ format: v }, true)}
            />
          </InlineField>
        </Stack>
      )}
    </Stack>
  );
}

interface PickerProps {
  datasource: DataSource;
  query: HealthModelQuery;
  picker: Picker;
  width: number;
  placeholder: string;
  onChange: (value: string | undefined) => void;
}

/**
 * A health model, entity or signal picker (usePickerOptions): the list for what's chosen above it, the
 * dashboard's variables, and any value typed in. Clearable; nothing is cleared for the user.
 */
function PickerField({ datasource, query, picker, width, placeholder, onChange }: PickerProps) {
  const { options, error, loading } = usePickerOptions(datasource, picker, query);
  return (
    <Combobox<string>
      width={width}
      placeholder={placeholder}
      options={options}
      value={query[picker] || null}
      loading={loading}
      invalid={!!error}
      createCustomValue
      customValueDescription="Use this value"
      noOptionsMessage={error ?? 'No options found'}
      isClearable
      onChange={(o) => onChange(o?.value)}
    />
  );
}
