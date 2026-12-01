# Write a custom health model

In this guide you write a small custom health model for a web shop. It has a root entity, a Checkout flow and an
API behind it. The signals query the local demo Prometheus, so you can make them fail on purpose.

Before you begin, run the local stack with the simulated web shop and its Prometheus. See [Run it on your machine](../../../CONTRIBUTING.md#run-it-on-your-machine).

## Create the file

1. In the repository, create the file `stack/models/custom/my-shop.yaml`. Grafana reads every `.yaml` file in that folder.
2. Add the first lines:

   ```yaml
   # yaml-language-server: $schema=./schema/healthmodel-v1.json
   apiVersion: healthmodels.azxmod.github.io/v1
   kind: HealthModel
   name: my-shop
   entities:
     - name: my-shop
       displayName: My shop
   ```

3. Save the file.

The first line connects the file to its schema, so VS Code can help you. See [Check the file in VS Code](#check-the-file-in-vs-code).

The model's ID is `custom/my-shop`. The entity with the same name as the model is the **root entity**. It stands for
the whole shop.

Open the home page. Within about 10 seconds, **My shop** appears with the state Unknown. The root entity has no
signals and no children yet.

## Add an entity with a signal

Add an API to `entities`. Its signal is the share of requests that fail.

```yaml
- name: orders-api
  displayName: Orders API
  icon: SystemComponent
  signals:
    - name: error-rate
      displayName: Error rate
      datasource: { type: prometheus, uid: custom-demo-prometheus }
      query:
        expr: 'sum(rate(shop_requests_total{service="orders-api",code="500"}[1m])) / sum(rate(shop_requests_total{service="orders-api"}[1m])) * 100'
      dataUnit: Percent
      evaluationRules:
        degradedRule: { operator: GreaterThan, threshold: 1 }
        unhealthyRule: { operator: GreaterThan, threshold: 5 }
```

What the fields do:

| Field           | Meaning                                                             |
| --------------- | ------------------------------------------------------------------- |
| `datasource`    | The Grafana datasource to query, by its UID.                        |
| `query`         | The query, as a panel would send it. For Prometheus, that's `expr`. |
| `dataUnit`      | The unit shown next to the value.                                   |
| `degradedRule`  | Degraded when the error rate is over 1 %.                           |
| `unhealthyRule` | Unhealthy when it's over 5 %.                                       |

The query runs every minute. To change that for one signal, set `refreshInterval`, such as `PT30S` for 30 seconds. To
change it for every signal without one, set **Evaluate signals every** on the **Custom models** tab of the plugin's
**Configuration** page.

To find a datasource's UID, open it in **Connections** > **Data sources**. The UID is the last part of the page's
address.

Don't save yet. The new entity has no parent, and the file isn't valid without one.

## Connect the entities

Every entity except the root needs a parent. Add `relationships` at the end of the file:

```yaml
relationships:
  - { parent: my-shop, child: orders-api }
```

Save the file. After about a minute, **Orders API** and **My shop** turn green.

## Add a commitment

A commitment is something you promise your users. Add Checkout between the root and the API:

1. Add the entity:

   ```yaml
   - name: checkout
     displayName: Checkout
     icon: UserFlow
     healthObjective: 99.5
   ```

2. Change the relationships so Checkout depends on the API:

   ```yaml
   relationships:
     - { parent: my-shop, child: checkout }
     - { parent: checkout, child: orders-api }
   ```

3. Save the file.

Checkout now sits on the row below the root. It shows its health objective, and it's listed in the Commitments
table.

## Alerts

An entity alerts only when it says so. Add `alerts` to Checkout, as an Azure Monitor health model has them: a severity
for Degraded, for Unhealthy, or both.

```yaml
- name: checkout
  displayName: Checkout
  icon: UserFlow
  healthObjective: 99.5
  alerts:
    degraded: { severity: Sev3 }
    unhealthy: { severity: Sev1 }
```

The severity is `Sev0` (the most severe) to `Sev4`. It shows on the alert card. Checkout's alert cards go to the Grafana
teams that own it. See [Teams and owners](../../notifications/owners.md).

- An entity without `alerts` never alerts, a commitment or not. Any entity can have them, such as a queue.
- A state left out has no alert: with only `unhealthy`, Degraded raises nothing.
- An entity alerts on its own state. A parent alerts for a failure below only when it rolls up to the parent, and that
  follows the child's `impact`. A child with `impact: Suppressed` doesn't make its parent fail, so the parent's alert
  doesn't fire for it.

## Name an entity's type

Add `resourceType` to show what kind of thing an entity is. The card gets the type's name and icon:

```yaml
- name: storage
  displayName: Storage account
  resourceType: Microsoft.Storage/storageAccounts
```

The type comes from the resource type catalogs (Azure, AWS, GCP and Custom) on **Settings** > **Resource types**. Use
the type's ID as the catalog lists it, such as `AWS::S3::Bucket`. A type no catalog lists is still accepted: the card
shows its last part as words, such as "Gadgets" for `Contoso.Widgets/gadgets`, with the default icon. Add the type to
the Custom catalog to give it a name and an icon.

If an entity has both `resourceType` and `icon`, the card draws the `icon` and takes the name from the type. Leave
`icon` out to get the type's icon.

## Put the model in a tenant

Add `tenant` to say where the model lives: a tenant, an AWS account or a Google Cloud project. The value is a key you choose,
such as `aws-prod`. Models with the same key are in one tenant. A model without `tenant` is in the **Default** tenant.

```yaml
name: shop-aws
tenant: aws-prod
```

The pages show the tenants only when your models are in two or more (Default counts). Then **Commitments**, **Models**,
**Alerts** and **Maintenance** get a **Tenant** filter, and the rows, drawers, Teams cards and emails say each model's tenant.
Give a key a name on **Settings** > **Tenants**. Without a name, the page shows the key.

### Join an Azure tenant

A custom model can sit under an Azure tenant, next to the Azure Monitor health models of that tenant. Use the tenant's ID as
`tenant`. For example, a custom model that watches an app running in an Azure tenant:

```yaml
name: shop-app
tenant: 00000000-0000-0000-0000-000000000000 # the Azure tenant's ID
```

The plugin compares IDs without regard to case. The Azure tenant's name, when Azure tells it, shows on **Settings** >
**Tenants**.

## Try it

1. Make the API fail: `./scripts/test/custom-demo.sh set orders-api unhealthy --minutes 10`.
2. Wait about a minute. Orders API turns red, then Checkout and My shop with it.
3. Put it back: `./scripts/test/custom-demo.sh reset`.

## The whole file

```yaml
# yaml-language-server: $schema=./schema/healthmodel-v1.json
apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: my-shop
entities:
  - name: my-shop
    displayName: My shop
  - name: checkout
    displayName: Checkout
    icon: UserFlow
    healthObjective: 99.5
    alerts:
      degraded: { severity: Sev3 }
      unhealthy: { severity: Sev1 }
  - name: orders-api
    displayName: Orders API
    icon: SystemComponent
    signals:
      - name: error-rate
        displayName: Error rate
        datasource: { type: prometheus, uid: custom-demo-prometheus }
        query:
          expr: 'sum(rate(shop_requests_total{service="orders-api",code="500"}[1m])) / sum(rate(shop_requests_total{service="orders-api"}[1m])) * 100'
        dataUnit: Percent
        evaluationRules:
          degradedRule: { operator: GreaterThan, threshold: 1 }
          unhealthyRule: { operator: GreaterThan, threshold: 5 }
relationships:
  - { parent: my-shop, child: checkout }
  - { parent: checkout, child: orders-api }
```

## Nest another model

Split a big setup into models, and let one model show another model's state. An entity with `nests` takes its state from
the nested entity:

```yaml
entities:
  - name: my-shop
  - name: payments
    displayName: Payments
    nests: { model: payments }
  - name: stock
    displayName: Stock
    nests: { model: warehouse, entity: stock-levels }
relationships:
  - { parent: my-shop, child: payments }
  - { parent: my-shop, child: stock }
```

- `model` is the other model's `name`. Without `entity`, the entity takes the state of that model's root.
- With `entity`, it takes the state of that one entity, and so only of what's below it. Use it to keep unrelated
  failures of the nested entity out.
- The nested state counts like one more signal of the entity, next to its own signals and children.
- If the model or the entity isn't there, the entity is Unknown, and its nested signal says why.
- Models that nest each other in a ring aren't loaded. Each shows the ring as an error: `a → b → a`.

In the graph, a nesting entity shows **Nested entity**. Open it and select **View graph** to go into the nested entity.
`stack/models/custom/nested/` is a set of ten models nested three levels deep.

### Nest an Azure Monitor health model

An entity can stand for the root of a model of another source, such as an Azure Monitor health model, so your checkout
model and Azure's infrastructure model are one tree:

```yaml
entities:
  - name: my-shop
  - name: azure-shop
    displayName: Azure shop
    nests: { source: azure, model: example-shop }
relationships:
  - { parent: my-shop, child: azure-shop }
```

- `source` is the key of the other source: `azure` for Azure Monitor health models.
- `model` is the model's name in that source. If two models have the name, use `modelId` (the model's ID in that
  source) instead of `model`.
- The entity takes the state of the model's root. `entity` isn't allowed.
- The state comes from what AzX Health Models already reads from Azure (its once-a-minute poll), so nesting costs no
  extra Azure calls. One failed read keeps the last state; the second in a row makes the entity Unknown. The past of an entity that's only the nested entity, with no signals or children of its own, is the
  nested entity's recorded history, also from before you added it.
- If the model isn't in the source, or the source can't be read, the entity is Unknown and **Diagnostics** says which
  model can't be read and why. The model still loads.
- The graph opens the nested entity under the entity, as for a custom one. Pick one of its entities by its path
  (`azure-shop|payments|fraud`).

`stack/models/custom/azure-nesting.yaml` nests the test model `example-shop` this way.

An entity with `nests` and nothing else (no signals, no `resourceType`, no child entities) is drawn as one card with what it
nests, as in [Azure Monitor health models](../azure.md): the card is named for the nested entity and has the entity's own
name under it.

## Go further

| You want to                                             | Add                                                                                                   |
| ------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Use another datasource                                  | Its `type` and `uid`, and its own query fields in `query`, as a panel sends them.                     |
| Use the average instead of the last value               | `reducer: mean` on the signal.                                                                        |
| Keep a parent healthy while one of three children fails | `dependencies: { aggregationType: MinHealthy, unit: Absolute, unhealthyThreshold: 1 }` on the parent. |
| Make a child count less                                 | `impact: Limited` or `impact: Suppressed` on the child.                                               |
| Alert for an entity that isn't a commitment             | `alerts` on it, as on Checkout.                                                                       |
| Stop alert cards for the model                          | Turn off **Post alert cards** on the model's **Settings** tab in Grafana. A new model starts with it on. |

Every field is in the [field reference](../../reference/custom-model-fields.md).

## Check the file in VS Code

VS Code checks a model file while you type. It completes field names, shows each field's description when you hover,
lists the allowed values and underlines mistakes.

1. Install the extension **YAML** by Red Hat (`redhat.vscode-yaml`). The repository recommends it, so VS Code offers
   it when you open the folder.
2. Connect your file to the schema. In the repository, every `.yaml` file in `stack/models/custom/` is connected
   already. Anywhere else, make this the file's first line, with the path or address of the schema:

   ```yaml
   # yaml-language-server: $schema=<path or URL>/healthmodel-v1.json
   ```

The schema is `plugin/schemas/healthmodel-v1.json` in the repository, and each release has it as a download. It
catches most mistakes as you type:

- unknown fields and missing required fields
- values that aren't allowed, such as an unknown operator
- a health objective above 0 and at most 100
- the thresholds that each roll-up rule needs
- the form of names and durations
- a signal without a datasource, a query or a rule

## Find mistakes in a file

Grafana doesn't load a file with a mistake. Its model disappears from the lists, and the file shows instead:

- on the home page and the **Configuration** page, with every error on its own line;
- in Grafana's log, as a warning.

Each error says the file, the line and the field:

```text
my-shop.yaml:12: entities[1].impact: "Low" isn't one of Standard, Limited, Suppressed
```

The parser also checks what the schema can't:

- every relationship names entities that exist;
- names are unique, and the root entity has the model's name;
- relationships have no duplicates and no cycles, and every entity is under the root;
- models that nest each other don't form a ring;
- `refreshInterval` is at least 10 seconds.

## Look at the example model

`stack/models/custom/online-shop.yaml` is a bigger model of the same shop. It shows:

- three commitments, two of them owned by groups;
- a shared child, Storage, with three parents;
- a Limited entity and a Suppressed entity;
- latency signals, a queue backlog and a cache hit rate.

`stack/models/custom/testdata-demo.yaml` is a two-entity model on Grafana's TestData datasource. It works without anything
else running.
