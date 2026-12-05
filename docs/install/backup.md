# Back up the plugin's data

AzX Health Models keeps its operations and records in a database of its own. This page is for the people who run the
plugin: what the database holds, how the plugin survives a restart and how to back it up.

## What the database holds

The plugin keeps a state, in its own database ([Database](../reference/settings.md#database)): SQLite, a file on a volume that
outlives the container, or a PostgreSQL or MySQL server. Both examples create the database `healthmodels` on Grafana's
server and set `GRAFANA_DB_*`, so the state needs no volume.

| In the state                  | What it's                                                                                                                                                                                                                                                                         |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Operations                    | Each team's settings (channel, Workflow link, default model), each model's owner, teams and settings (alerts source, **Post alert cards**) and the changes to the resource type catalogs. You change them on the Teams, Model and **Resource types** pages. |
| Maintenance windows and mutes | What you schedule on the **Maintenance** page and set with a card's **Mute** button.                                                                                                                                                                                               |
| Cards                         | Which card each commitment is on, so the next notification updates it. Held notifications are kept by their keys only, and a card's images by their blob names in the images container, not by links: the state holds no signatures.                                             |

## How the plugin survives a restart

The plugin may stop at any moment, for a restart, a deploy or a saved setting. It records what it's about to do
before it does it, and it works out what's due from the stored state.

Only one Grafana writes the state at a time ([more than one replica](replicas.md)). It holds a lease, a row in the database, and renews it every 10
seconds. Another Grafana waits, and takes over once the lease is 30 seconds old. So after a crash, cards and the
watcher pause for up to 30 seconds (a Grafana that starts after the crash takes over at once when the lease is more than 30 seconds old). If a Grafana loses its lease anyway, it stops posting and says so on the home and
**Configuration** pages. Restart it when no other one runs.

At start the plugin logs how long it took to read the state and how many models, teams, cards and other documents it
found ("Read the plugin's state"). Check that line after a deploy.

When two people change the same setting at once, the second save is refused and the page shows what the first person
saved and who changed it. Changes to different settings both stay.

## Copy the operations to another Grafana

To fill a new Grafana with the operations of another, run `scripts/dev/state-copy.sh --from <url> --to <url>`. It sets
the teams' channels, the models' owners, settings and teams and the resource type changes through the plugin's
own pages' resources, matching teams by name. Enter each team's Workflow link again: it's sealed with the key of the
Grafana that holds it.

## Keep the state encryption key

The state holds each team's Workflow link, sealed with the **state encryption key**: the plugin's `stateEncryptionKey`
secret, 32 random bytes in base64 (`openssl rand -base64 32`). Both examples make one, keep it in their Key Vault and set `GRAFANA_STATE_ENCRYPTION_KEY` from it;
elsewhere set it the same way, or on the **Teams** tab. Keep a copy with the database's backups. Without the key a
link can't be saved; one sealed with another key can't be read, and the team's settings ask for it again. A plain link
(saved while no key was set) works, and is sealed at the next start once the key is set.

Any backup of the database made before that still holds plain links. Delete it once the key is set.

## Back up the database

- Back up the plugin's database with Grafana's. A SQLite database runs in WAL mode: copy `healthmodels.db` with its
  `-wal` and `-shm` files, or use SQLite's `.backup`.
- Keep the state encryption key and Grafana's `secret_key` with the backups.

The examples' PostgreSQL or MySQL keep 7 days of backups of the whole server, the `healthmodels`
database included.

The database is required. Without one (not set, or it can't be opened) the plugin posts no cards and saves nothing:
every app page shows a banner with the reason and a link to the **Database** tab, saving answers 503, and
**Diagnostics** has a Critical line. It starts again by itself once the database opens.
