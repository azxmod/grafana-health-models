import { lastSegment, type UsedByModel } from '../../components/AppConfig/status';
import type { Row } from './row';

/** The Models page's views: every model, or the starred ones. */
export type ModelsView = 'all' | 'favorites';

/** At most this many referencing models are named in a row's hint, then "+N more". */
export const HINT_MODELS = 8;

/** The view `?tab=` names: `favorites`; anything else (none too) is All. */
export function viewOf(tab: string | null): ModelsView {
  return tab === 'favorites' ? 'favorites' : 'all';
}

/** The rows a view shows: Favorites the starred ones, All every row. */
export function viewRows(rows: Row[], view: ModelsView): Row[] {
  return view === 'favorites' ? rows.filter((r) => r.favorite) : rows;
}

/** "nested in 3" for a model other models reference; "" for a main model. */
export function usedByText(n: number | undefined): string {
  return n && n > 0 ? `nested in ${n}` : '';
}

/** The names of the models that reference a model, at most eight and then "+N more". */
export function usedByHint(models: UsedByModel[] | undefined): string {
  const list = models ?? [];
  const names = list.slice(0, HINT_MODELS).map((m) => m.name || lastSegment(m.model));
  return list.length > HINT_MODELS ? `${names.join(', ')} +${list.length - HINT_MODELS} more` : names.join(', ');
}
