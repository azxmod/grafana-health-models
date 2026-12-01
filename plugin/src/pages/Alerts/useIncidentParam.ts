import { useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import { errorMessage } from '../../backend';
import { withoutPage } from '../../components/paging';
import type { FiringAlert } from '../HealthModels/firing';
import { alertKey } from './handleResource';
import { findIncident, type FoundIncident } from './timelineResource';

/**
 * The Alerts page's incident number: `?incident=<number>` (the search box's `#123`, or a link that says "check incident
 * 123") is looked up (the timeline/incident resource) and the incident's drawer opens as `?alert=`, whichever list the
 * incident is in. `found` is the incident the number named; `alertOf` is it as the alert of the drawer, when the
 * address's `?alert=` is it; `find` is the search box's Enter. An unknown number, or one
 * that isn't a number, is `error`.
 */
export function useIncidentParam(rows: Array<{ status: { id: string; name: string }; dsUid: string }>) {
  const [params, setParams] = useSearchParams();
  const number = Number(params.get('incident')) || 0;
  const [found, setFound] = useState<FoundIncident>();
  const [error, setError] = useState<string>();

  useEffect(() => {
    if (!number) {
      return;
    }
    let live = true;
    findIncident(number).then(
      (f) => {
        if (!live) {
          return;
        }
        setFound(f);
        setError(undefined);
        setParams(
          (p) => {
            const next = new URLSearchParams(p);
            ['incident', 'handle', 'option', 'section', 'fired'].forEach((k) => next.delete(k));
            next.set('alert', alertKey({ modelId: f.modelId, entityName: f.entity, fired: f.fired }));
            return next;
          },
          { replace: true }
        );
      },
      (e) => {
        if (live) {
          setError(
            (e as { status?: number })?.status === 404 ? `No incident has the number ${number}.` : errorMessage(e)
          );
        }
      }
    );
    return () => {
      live = false;
    };
  }, [number, setParams]);

  // The search box's Enter: `#123` or `123` looks that incident up (and leaves the box empty); other text only narrows
  const find = (typed: string) => {
    const text = typed.trim();
    if (!/^#?\d+$/.test(text) && !text.startsWith('#')) {
      return;
    }
    const n = Number(text.replace(/^#/, ''));
    if (Number.isInteger(n) && n > 0) {
      setError(undefined);
      setParams(
        (p) => {
          const next = withoutPage(p);
          next.set('incident', String(n));
          next.delete('q');
          return next;
        },
        { replace: true }
      );
    } else {
      setError('An incident number is a whole number, like 123.');
    }
  };

  const alertParam = params.get('alert');
  const alertOf = useMemo((): FiringAlert | undefined => {
    if (!found || alertKey({ modelId: found.modelId, entityName: found.entity, fired: found.fired }) !== alertParam) {
      return undefined;
    }
    const row = rows.find((r) => r.status.id === found.modelId);
    return {
      dsUid: row?.dsUid ?? '',
      modelId: found.modelId,
      modelName: row?.status.name ?? '',
      entity: found.name ?? '',
      entityName: found.entity,
      severity: found.severity ?? '',
      fired: found.fired,
      incident: found.number,
    };
  }, [found, alertParam, rows]);

  return { found, alertOf, error, dismiss: () => setError(undefined), find };
}

/** How far apart two readings of an alert's fired time may be and still be one alert (the lists' seconds, the database's microseconds). */
const FIRED_TOLERANCE_MS = 2000;

/** The list's row of the incident the number named, when the lists have it: its severity, name and status are the row's. */
export function rowOfIncident<T extends { modelId: string; entityName: string; fired: number }>(
  found: FoundIncident | undefined,
  lists: T[]
): T | undefined {
  return found
    ? lists.find(
        (a) =>
          a.modelId === found.modelId &&
          a.entityName.toLowerCase() === found.entity.toLowerCase() &&
          Math.abs(a.fired - found.fired) <= FIRED_TOLERANCE_MS
      )
    : undefined;
}
