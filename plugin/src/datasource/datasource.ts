import {
  CoreApp,
  DataFrame,
  DataQueryRequest,
  DataQueryResponse,
  DataSourceInstanceSettings,
  Field,
  FieldType,
  ScopedVars,
} from '@grafana/data';
import { DataQuery } from '@grafana/schema';
import { DataSourceWithBackend, getDataSourceSrv, getTemplateSrv } from '@grafana/runtime';
import { catchError, combineLatest, forkJoin, from, map, merge, Observable, of, switchMap } from 'rxjs';

import { dashboardZone } from '../dashboardZone';
import { hasValues, nestedTarget, noteResponse, SignalQueryReply, withSignalConfig } from './signalData';
import { DEFAULT_QUERY, HealthModelQuery, HealthModelsOptions, QUERY_TYPES } from './types';
import { VariableSupport } from './variables';
import { custom } from '../frames';

/** A request of its own for one target: each query of a mixed panel has its own requestId, so one doesn't cancel another. */
function own<T extends DataQuery>(request: DataQueryRequest<HealthModelQuery>, refId: string, targets: T[]) {
  return { ...request, requestId: `${request.requestId}_${refId}`, targets } as unknown as DataQueryRequest<T>;
}

export class DataSource extends DataSourceWithBackend<HealthModelQuery, HealthModelsOptions> {
  constructor(instanceSettings: DataSourceInstanceSettings<HealthModelsOptions>) {
    super(instanceSettings);
    this.variables = new VariableSupport(this);
    // The annotations query type as a dashboard's annotation query: the standard processing reads the frame's time,
    // title, text and tags fields, and the datasource's query editor edits the query.
    this.annotations = { getDefaultQuery: () => ({ queryType: 'annotations' }) };
  }

  getDefaultQuery(_: CoreApp): Partial<HealthModelQuery> {
    return DEFAULT_QUERY;
  }

  /**
   * A signalData target is resolved first (the signal-query resource): a signal with a datasource of its own is
   * queried there from the browser (signalData.ts); one the source reads itself goes to the backend. Every other
   * target goes to the backend as usual.
   */
  query(request: DataQueryRequest<HealthModelQuery>): Observable<DataQueryResponse> {
    const streams: Array<Observable<DataQueryResponse>> = [];
    const zone = dashboardZone(request.timezone);
    const backend = request.targets
      .filter((t) => t.queryType !== 'signalData')
      .map((t) => (t.queryType === 'dailyStatus' || t.queryType === 'incidentCounts' ? { ...t, timezone: zone } : t));
    for (const t of request.targets) {
      if (t.queryType === 'signalData' && this.filterQuery(t)) {
        streams.push(this.signalData(request, t));
      }
    }
    if (backend.length > 0) {
      streams.push(
        super
          .query({ ...request, requestId: `${request.requestId}_backend`, targets: backend })
          .pipe(switchMap((res) => this.withLiveLines(request, res)))
      );
    }
    return streams.length === 1 ? streams[0] : merge(...streams);
  }

  /**
   * The timeline's signal rows that say they have a live line (meta.custom.live: a datasource and a query) get its
   * points (meta.custom.livePoints), read from that datasource as the viewer. A failing read leaves the recorded row.
   */
  private withLiveLines(
    request: DataQueryRequest<HealthModelQuery>,
    res: DataQueryResponse
  ): Observable<DataQueryResponse> {
    const wanted = res.data.filter((f) => custom(f).live);
    if (wanted.length === 0) {
      return of(res);
    }
    return forkJoin(wanted.map((f) => this.liveLine(request, f))).pipe(
      map((lines) => {
        const byFrame = new Map(wanted.map((f, i) => [f, lines[i]]));
        return {
          ...res,
          data: res.data.map((f) => {
            const points = byFrame.get(f);
            return points ? { ...f, meta: { ...f.meta, custom: { ...custom(f), livePoints: points } } } : f;
          }),
        };
      })
    );
  }

  private liveLine(request: DataQueryRequest<HealthModelQuery>, frame: DataFrame) {
    const live = custom(frame).live as {
      datasource: { type?: string; uid: string };
      query: Record<string, unknown>;
    };
    const refId = `${frame.refId ?? 'A'}_live`;
    return from(getDataSourceSrv().get(live.datasource)).pipe(
      switchMap((ds) =>
        from(
          ds.query(
            own(request, refId, [nestedTarget({ title: '', datasource: live.datasource, query: live.query }, refId)])
          )
        )
      ),
      map((res): Array<[number, number]> => {
        const values = res.data?.[0]?.fields?.find((f: Field) => f.type === FieldType.number);
        const times = res.data?.[0]?.fields?.find((f: Field) => f.type === FieldType.time);
        if (!values || !times) {
          return [];
        }
        return times.values
          .map((t: number, i: number) => [Number(t), values.values[i]] as [number, number | null])
          .filter((p: [number, number | null]): p is [number, number] => p[1] != null);
      }),
      catchError(() => of([] as Array<[number, number]>))
    );
  }

  private signalData(request: DataQueryRequest<HealthModelQuery>, target: HealthModelQuery) {
    const t = this.applyTemplateVariables(target, request.scopedVars);
    return from(
      this.getResource('signal-query', {
        modelId: t.modelId,
        entity: t.entity,
        signal: t.signal,
      }) as Promise<SignalQueryReply>
    ).pipe(
      switchMap((reply) => {
        if (reply.datasource) {
          const live = from(getDataSourceSrv().get(reply.datasource)).pipe(
            switchMap((ds) =>
              from(ds.query(own(request, target.refId, [nestedTarget(reply, target.refId)]))).pipe(
                switchMap((res) => of({ ...res, data: withSignalConfig(res.data, reply) }))
              )
            )
          );
          if (!reply.recorded) {
            return live;
          }
          // The values the health model recorded next to the live line: the backend's signalData answers them for a
          // signal whose own query it doesn't run. The other stream failing doesn't take the line away.
          const recorded = super
            .query(own(request, `${target.refId}_recorded`, [{ ...target, refId: `${target.refId}_recorded` }]))
            .pipe(catchError(() => of({ data: [] })));
          return combineLatest([live, recorded]).pipe(
            map(([l, r]) => ({ ...l, data: [...l.data, ...r.data.filter(hasValues)] }))
          );
        }
        if (reply.reads) {
          return super.query(own(request, target.refId, [target]));
        }
        return of(noteResponse(target.refId, reply.note ?? 'not charted', request.range?.from.valueOf()));
      }),
      catchError((err) =>
        of({ data: [], error: { refId: target.refId, message: err?.data?.message ?? err?.message ?? String(err) } })
      )
    );
  }

  applyTemplateVariables(query: HealthModelQuery, scopedVars: ScopedVars) {
    const replace = (v?: string) => (v ? getTemplateSrv().replace(v, scopedVars) : v);
    return {
      ...query,
      modelId: replace(query.modelId),
      entity: replace(query.entity),
      signal: replace(query.signal),
      viewAs: replace(query.viewAs),
      expandNested: query.expandNested === undefined ? undefined : replace(query.expandNested),
    };
  }

  filterQuery(query: HealthModelQuery): boolean {
    const spec = QUERY_TYPES[query.queryType ?? 'signalHistory'];
    if (query.hide || !spec) {
      return false;
    }
    return (
      (!spec.model || !!query.modelId) &&
      (spec.entity !== 'required' || !!query.entity) &&
      (!spec.signal || !!query.signal)
    );
  }
}
