# Test health model

A small health model, "Online shop", for developing the Grafana app against states we control. Terraform creates
it, with everything it needs, in one resource group of its own.

```
example-shop (root)
├── Checkout          commitment, health objective 99.5 %, Azure alerts (Degraded Sev2, Unhealthy Sev1)
│   ├── Web frontend
│   ├── Orders API ── Storage account, Order queue
│   └── Payments          (nests example-shop-payments, below)
├── Product search    commitment, Azure alert (Unhealthy Sev2)
│   ├── Web frontend      (shared)
│   └── Catalog API ── Storage account, Cache (suppressed)
└── Sales reporting   commitment, impact Limited, Azure alert (Unhealthy Sev3)
    ├── Product search    (commitment → commitment link)
    └── Storage account   (shared by three parents)

example-shop-payments (nested; Checkout's Payments entity reads its root)
└── Card payments     commitment, health objective 99 %, Azure alerts (Degraded Sev2, Unhealthy Sev1)
    ├── Payment gateway
    └── Fraud check
```

Checkout depends on Payments (standard impact, worst of), so a failure in the nested entity turns Checkout Unhealthy by
itself: its alert fires, and the card's image opens `example-shop-payments` along the failing path (Checkout, Payments,
Card payments, Fraud check). Card payments posts a card of its own. Sales reporting follows Product search through its
commitment link, so it is Unhealthy whenever Product search is (the Catalog API's scheduled latency, daily 03:00 UTC).

With nothing reported every entity is Healthy: the leaves have a simulated-incidents signal (random 30-minute blocks) and
the Storage account, Catalog API signals need no reports. The nested entity's identity has Monitoring Reader on the
group for its Log Analytics signals.

The Storage account's and Catalog API's signals take their query from signal definitions (`signaldefinitions.tf`),
one of each kind.

| Entity | Signals | How to change them |
| --- | --- | --- |
| Storage account | Transactions (metric), Resource Health, failed blob reads (Log Analytics) | `./signals.sh storage-requests 200`: Transactions > 100 is Degraded, > 500 Unhealthy; 404s > 5 Degraded, > 20 Unhealthy, over 5 minutes. Logs arrive after ~5 min. |
| Catalog API | p95 latency (Prometheus on an Azure Monitor workspace; needs no data) | On a schedule from PromQL time functions: Unhealthy daily 03:00–03:10 UTC, Degraded Mondays 14:00–14:30 UTC. A fixed value instead: `terraform apply -var catalog_latency_ms=3000` (> 500 Degraded, > 2000 Unhealthy). |
| Web frontend, Orders API, Order queue, Cache, Payment gateway, Fraud check | Simulated incidents (Log Analytics `print` query; needs no data) and an external signal | By themselves: each 30-minute block is Degraded (~1.8 %) or Unhealthy (~0.6 %) at random, per entity, so history builds up without anything running. Manually: `./signals.sh report web Unhealthy --minutes 30`; reports expire, then the signal is Unknown. `./signals.sh healthy` sets the external signals Healthy for a day. |

Tags on the health model resource: `-var 'model_tags={"environment"="test"}'` (or in `terraform.tfvars`).
Azure alerts have no action groups, so they only show in Azure Monitor (and in Grafana through the datasource).

History builds up from the day the model is created; Azure keeps 30 days.

Cost: cents a month. The storage account is Standard LRS, the Log Analytics workspace has a 0.1 GB daily cap,
the Azure Monitor workspace holds no data, and health reports are free API calls.

## Use

Needs Terraform 1.6+, the az CLI logged in, Owner (or Contributor + Role Based Access Control Administrator) on
the subscription, and Storage Blob Data Contributor on the state storage account.

```sh
cp backend.hcl.example backend.hcl            # remote state
cp terraform.tfvars.example terraform.tfvars  # gitignored: resource_group_name, storage_account_name
terraform init -backend-config=backend.hcl
terraform apply
./signals.sh healthy
# Grafana lists the model by itself; make it the default in the app's settings if you like
```

The resource group has a **CanNotDelete lock** (`no-delete`), so the subscription's clean-up doesn't remove it. The lock also blocks every delete inside the group: before removing an entity or relationship from `main.tf`, or `terraform destroy` (which removes everything, the group included), run `terraform destroy -target='azapi_resource.lock[0]'`; the next apply puts it back. The root entity's canvas position is set by
`azapi_update_resource`, since the root is created with the model.

## Testing alert cards

- **Card work:** `go run ./tools/card firing` (in `plugin/`), then `resolved` (or `degraded`, `error`, `error-resolved`): a test card ("TEST · …") in seconds, through the same app endpoint Grafana calls, with the real graph image. It never touches a real alert's card.
- **End to end, regularly** (after changing the datasource, the rule, the app or the infra): a real incident, `./signals.sh report orders-api Unhealthy --minutes 10` (or `gateway` in the nested Payments model). Checkout's Azure alert fires within about a minute, Grafana posts its card, and after the report expires (Unknown, then Healthy) Azure resolves it and the same card collapses to "Resolved". About 15 minutes in all.
