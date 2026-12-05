import type { ModelStatus } from '../../components/AppConfig/status';
import type { Change, ModelRole } from '../../models';

/** A Grafana team by ID and name. */
export interface TeamName {
  id: string;
  name: string;
}

/** One row of the model lists (the root and Models pages). */
export interface Row {
  status: ModelStatus;
  /** The datasource the model was read from. */
  dsUid: string;
  /** The model's tenant: its key (what the Tenant filter holds) and the name shown (src/tenants.ts). */
  tenant: string;
  tenantName: string;
  /** Whether the models have two or more tenants, so the lists and drawers say them. */
  tenantShown: boolean;
  /** The model's owner team (none: the model has no owner), the teams that act on some of its entities, and whether its cards are posted. */
  owner?: TeamName;
  subscribed: TeamName[];
  /** The teams following (read-only copies), and every team that owns, acts on or follows the model. */
  following: TeamName[];
  teamIds: string[];
  /** Who changed the model's settings last, and what. */
  lastChange?: Change;
  silent: boolean;
  /** The viewer's role in the model through their teams. */
  role?: ModelRole;
  /** Whether the viewer starred the model (a favorite), and how to star or unstar it. */
  favorite: boolean;
  onFavorite: (id: string) => void;
  /** Whether it is the viewer's own default model, and how to make it so. */
  isDefault: boolean;
  onDefault: (id: string | undefined) => void;
}
