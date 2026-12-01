import { ConnectionsDraft } from './connections';
import { ConnectionStatus } from './posting';
import { GeneralDraft } from './settingsPayload';

/** What every tab of the Configuration page gets. */
export interface TabProps {
  conn: ConnectionsDraft;
  onConn: (patch: Partial<ConnectionsDraft>) => void;
  general: GeneralDraft;
  onGeneral: (patch: Partial<GeneralDraft>) => void;
  /** Provisioning owns the settings: shown, not edited. */
  managed: boolean;
  /** Which secrets are set: what the running plugin has, else Grafana's secureJsonFields. */
  secretFields?: Record<string, boolean>;
  /** What the backend sees of the connections; none until it answers. */
  status?: ConnectionStatus;
  /** The settings as saved: a live check describes those. */
  saved: ConnectionsDraft;
}

/** A check's line: what the backend sees, shown by a box's title. */
export type CheckState = { ok: boolean; text: string } | undefined;
