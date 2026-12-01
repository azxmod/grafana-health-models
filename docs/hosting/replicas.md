# Run more than one replica

Grafana can run as several replicas on one database, for fewer gaps when a replica stops. The plugin runs on every
replica. One of them holds its state and does the writing; the others read the same database. This page says what
that means and how to set it up.

## What each replica does

| What | On every replica | Only on the replica that holds the state |
| --- | --- | --- |
| Pages, dashboards, queries | Yes. Sessions are in Grafana's database. | |
| Azure health models | Yes. The states are read from the plugin's database, where the holder's poll puts them. | |
| Custom health models | The models made through the [API](../custom-models-api.md) (read from the database, within about 10 seconds of a save), the states, the signal values and the history are read from the plugin's database: the same on every replica. | The evaluator: it runs the signals' queries and saves the states each time (about every 5 s when they change, every 30 s when they don't). |
| A notification from Grafana's alerting | It is stored in the plugin's database and answered 204 (the inbox). | The holder takes the stored ones in order within 2 seconds, and handles each as if it had arrived there. |
| Saving a setting, a mute, a resolve, a model through the [custom models API](../custom-models-api.md) | | Yes. The other replicas answer 503 with the code `not-holder`, and the page sends the save again, see below. A script or Terraform calling the custom models API has no page to retry: point it at the holder, or retry on 503. |
| Posting and updating the cards, the watcher, the sync of dashboards and rules | | Yes. |

The holder is the replica that holds the lease, a row in the plugin's database ([Keep the plugin's
state](README.md#keep-the-plugins-state)). When it stops cleanly, another takes over in under a second. When it
crashes, another takes over after about 30 seconds. Meanwhile the other replicas keep showing the last states the
holder saved, for up to 2 minutes. After that a custom model is not evaluated yet on them, as it is after a start, and
the alert rules wait instead of raising a false alert.

## Notifications reach any replica

Every replica's alert contact point posts to the plugin of its own replica (the address the plugin calls Grafana at is
the replica's own), and with Grafana's alerting HA the replica that sends a notification is the one at position 0 in the
cluster, which is usually not the holder. A notification on a replica without the state is therefore not refused: the
replica stores the webhook's body in the plugin's database (`hm_notify_inbox`) before it answers 204. The holder takes the
rows oldest first, every 2 seconds, handles each as if it had arrived there, and deletes it. So a card is posted by the
holder's next round, not by a later flush or another replica's turn. Details:

- A row that the notifier can't finish yet (it answers 5xx, for example while the card's images are drawn) stays,
  with the rows after it, and is tried again 2 seconds later. After 10 minutes it is dropped, with a log line.
- A stop at the wrong moment handles a row twice at most: a card is posted by key, so the second time is an update.
- Rows not handled stay when the holder changes. The next holder drains them.

## Saves reach the load balancer's pick

A save, a mute or a resolve that reaches a replica without the state is refused at once with 503 and the body
`{"code": "not-holder", ...}` (and `Retry-After: 1`). The replicas have no addresses of their own behind the load
balancer, so a request can't be passed on. The pages send such a save again, up to 4 tries a second apart, and show an
error only if the last try fails: the load balancer's next pick may be the holder. Any other 503, such as "No database", is
shown at once. A replica that has seen no other renew the lease (it has just started, or a settings save made a new
instance in the same process) waits for the state up to 20 seconds as before.

Don't pin a person to a replica (session affinity on the ingress): their saves would all go to the same one.

## Alerting needs Redis

Grafana's alert rules run on every replica. Without a link between the replicas each one sends every notification. Grafana
links them with gossip, which needs the replicas' own addresses and UDP between them. Azure Container Apps gives
neither, so Grafana's alerting HA goes through Redis (`unified_alerting.ha_redis_address`, with its password and
`ha_redis_tls_enabled` for a TLS server). Use a Redis for each Grafana, or set `ha_redis_prefix`.

## Set it up in Azure Container Apps

In `examples/azure-container-apps` set `replicas` and a Redis:

| Setting | What it does |
| --- | --- |
| `replicas = 2` | At most 2, and with `min_replicas = 1` exactly 2. |
| `create_alerting_redis = true` | Creates an Azure Cache for Redis (Standard C0, TLS only, about $40 a month). Its key goes into the Key Vault as `alerting-redis-password`. |
| `alerting_redis = { address = "host:6380" }` | Uses a Redis you have. Put its password into the vault as `alerting-redis-password` and list that name in `secrets_in_vault`. |

`replicas` above 1 without a Redis is refused when Terraform plans. Both are off and 1 by default.

## Try it on your machine

`scripts/test/replicas.sh` runs two replicas the same way: the plugin's database and Grafana's own in one PostgreSQL,
Redis for the alerting, nginx as the load balancer on `GRAFANA_PORT`, replica A on that port plus 100 and replica B on
plus 200.

Run it in a second clone of the repository, so it can't touch the Grafana you run from the first. Build the plugin there
(`./scripts/dev/build.sh`) and put these lines in its `.env`; the script refuses to run without them:

```sh
COMPOSE_PROJECT_NAME=replicas-try
GRAFANA_INSTANCE=-replicas
GRAFANA_PORT=3001
GRAFANA_VOLUMES_EXTERNAL=false
```

| Command | What it does |
| --- | --- |
| `./scripts/test/replicas.sh up` | Starts them, one at a time (two new Grafanas can't migrate a database together). |
| `./scripts/test/replicas.sh status` | The holder, and each replica's custom model states and alert rules. |
| `./scripts/test/replicas.sh card a` | A test card (`b`, `lb`: the other replica, the load balancer) posted to that replica's own `/notify`. |
| `./scripts/test/replicas.sh stop-holder` | Kills the holder's container, as a crash does. `start` starts it again. |
| `./scripts/test/replicas.sh down` | Removes them and their volumes. |

To see a card posted once, run `./scripts/test/replicas.sh card a` (or `b`, or `lb` for the load balancer): the test card
is posted to that replica's own `/notify`. On the replica without the state it is stored and answered at once, and the fake
chat channel records one post about a second later, from the holder. `custom-demo.sh set checkout unhealthy` does the same
through Grafana's alerting.
