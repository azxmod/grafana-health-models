import React, { useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2, SelectableValue } from '@grafana/data';
import { Badge, Button, Text, useStyles2 } from '@grafana/ui';

import { ItemCard, ItemGrow } from '../ItemCard';
import { Section } from '../Section';
import { TreeRow } from '../entityTree/tree';
import { EntityRows, TargetsModal } from './TargetsModal';
import { TargetForm } from './maintenanceResource';

export type { EntityRows } from './TargetsModal';

interface Props {
  targets: TargetForm[];
  onChange: (targets: TargetForm[]) => void;
  /** The models to choose from; none: still reading. */
  models?: Array<SelectableValue<string>>;
  /** The name of a model chosen before the list arrived (an edit, a link): never its raw ID. */
  nameOf: (modelId: string) => string;
  /** The entities of the models read so far, by lower-case model ID. */
  entities: Record<string, EntityRows>;
  /** The models' trees (the graph's entities by level), by lower-case model ID. */
  trees?: Record<string, TreeRow[]>;
  /** Reads a model's entities (the modal opens a model). */
  onNeed?: (modelId: string) => void;
  /** Schedule was tried: no target says so. */
  tried: boolean;
}

/**
 * The targets of a window: "Select targets" in the title row opens one modal with every model and its entities as a
 * tree (TargetsModal); the box shows what was chosen as cards, the maintenance box's Targets look (ItemCard): the
 * model's name in bold, a badge (Model: all its entities; Entities: narrowed), Remove at the right (at once: nothing is saved
 * until Schedule or Save), and for a narrowed model the chosen entities in secondary text on a second row.
 */
export function TargetRows({ targets, onChange, models, nameOf, entities, trees = {}, onNeed, tried }: Props) {
  const s = useStyles2(getStyles);
  const [open, setOpen] = useState(false);
  const titleOf = (modelId: string, name: string) => {
    const rows = entities[modelId.toLowerCase()];
    return (Array.isArray(rows) && rows.find((r) => r.name === name)?.title) || name;
  };
  return (
    <Section
      title="Targets"
      actions={
        <Button size="sm" variant="secondary" fill="outline" icon="sitemap" onClick={() => setOpen(true)}>
          Select targets
        </Button>
      }
    >
      <div className={s.list} data-testid="maintenance-targets">
        {targets.length === 0 && (
          <Text color={tried ? 'error' : 'secondary'}>
            {tried
              ? 'Select at least one target: a model or entities of it.'
              : 'No target yet: select the models and entities the window covers.'}
          </Text>
        )}
        {targets.map((t, i) => {
          const name = t.modelId ? nameOf(t.modelId) : '';
          const summary = t.entities.map((e) => titleOf(t.modelId!, e)).join(', ');
          return (
            <ItemCard
              key={t.modelId ?? i}
              testId="maintenance-target"
              compact
              head={
                <>
                  <Text weight="medium">{name}</Text>
                  {t.entities.length === 0 ? (
                    <Badge text="Model" color="blue" tooltip="All the entities of the model" />
                  ) : (
                    <Badge text="Entities" color="purple" tooltip="The chosen entities and the entities below them" />
                  )}
                  <ItemGrow />
                  {/* nothing is saved until Schedule or Save, so Remove needs no question */}
                  <Button
                    size="sm"
                    variant="destructive"
                    fill="text"
                    aria-label={`Remove ${name}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      onChange(targets.filter((_, j) => j !== i));
                    }}
                  >
                    Remove
                  </Button>
                </>
              }
            >
              {/* a model-level target is one row; a narrowed one lists its entities on a second row (it may wrap) */}
              {t.entities.length > 0 && <Text color="secondary">{summary}</Text>}
            </ItemCard>
          );
        })}
      </div>
      <TargetsModal
        isOpen={open}
        models={models}
        targets={targets}
        nameOf={nameOf}
        entities={entities}
        trees={trees}
        onNeed={onNeed ?? (() => undefined)}
        onClose={() => setOpen(false)}
        onApply={(next) => {
          onChange(next);
          setOpen(false);
        }}
      />
    </Section>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
});
