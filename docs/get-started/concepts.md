# Concepts

This page explains the words the plugin uses. They're the terms of Azure Monitor health models, so they mean the
same for Azure Monitor health models and custom health models. For Azure's side of each concept, see Microsoft's
[health model concepts](https://learn.microsoft.com/azure/azure-monitor/health-models/concepts).

## Health model

A health model describes a workload as a set of entities and the relationships between them. It answers one
question: is my workload working for its users right now, and was it working over time?

## Entity

An entity is one part of the workload. It can be a user flow such as Checkout, a service such as an API, or an
Azure resource such as a database.

- Every model has one **root entity**. It stands for the whole workload and has the model's name.
- An entity can have **signals**, **children** or both.
- An entity with neither has the Unknown state.

## Relationship

A relationship links a **parent** entity to a **child** entity. Read it as "needs": Checkout needs the Orders
API, so Checkout is the parent and the Orders API the child.

- In the online shop, Storage serves the Orders API, the Catalog API and Sales reporting. Storage is a **shared
  child**: it has three parents.
- The Orders API needs both Storage and a queue, so it has two children.
- In a custom health model, every entity must be below the root entity. In an Azure Monitor health model, entities
  usually are, but Azure doesn't require it.

## Signal

A signal is a value that tells you how one entity is doing, such as an error rate or a response time.

- The value comes from a query that runs on a schedule, the **refresh interval**.
- Rules compare the value with thresholds. One rule says when the signal is Degraded, the other when it's
  Unhealthy.
- When no rule holds, the signal is Healthy. When the query fails or returns nothing, the signal is Unknown.

## Health state

Every entity and every signal has one of four health states. Each view shows them in the same colors.

| State     | Color           | Meaning                                                               |
| --------- | --------------- | --------------------------------------------------------------------- |
| Healthy   | green `#73BF69` | Customers check out, and pages load at their usual speed.             |
| Degraded  | amber `#FFBF00` | Customers still check out, but a few requests fail or pages are slow. |
| Unhealthy | red `#F2495C`   | Many checkouts fail, or pages are too slow to use.                    |
| Unknown   | gray `#8E8E8E`  | The plugin has no result yet, or a query failed, so it can't tell.    |

Your signals' thresholds decide where "a few" ends and "many" begins.

## Health rollup

An entity's state comes from its own signals and from its children. This is the health rollup.

1. The entity takes the worst state of its signals.
2. Each child's state counts according to the child's **impact**.
3. The parent's **roll-up rule** combines its children's states.
4. The entity's state is the worse of steps 1 and 3.

Unknown ranks lowest. An entity with one Healthy signal and one Unknown signal is Healthy.

### Impact

A child's impact says how much its state counts for its parents.

| Impact     | Effect on the parent                                          |
| ---------- | ------------------------------------------------------------- |
| Standard   | The child's state counts in full. This is the default.        |
| Limited    | Degraded counts as Healthy, and Unhealthy counts as Degraded. |
| Suppressed | The child's state doesn't count at all.                       |

### Roll-up rules

A parent's roll-up rule says how its children's states combine.

| Rule                                | The parent is                                                                      |
| ----------------------------------- | ---------------------------------------------------------------------------------- |
| Worst of (`WorstOf`)                | The worst state of its children. This is the default.                              |
| Best of (`BestOf`)                  | The best known state of its children.                                              |
| Healthy limit (`MinHealthy`)        | Counts its healthy children. Too few, and it's Degraded or Unhealthy.              |
| Not-healthy limit (`MaxNotHealthy`) | Counts its children that aren't healthy. Too many, and it's Degraded or Unhealthy. |

For the two limit rules you set the limits, as a number of children or as a percentage.

Say the shop runs its API on three servers, and the API copes as long as two of them work. With the healthy
limit, set the unhealthy limit to 1. The API stays Healthy with one server down. It turns Unhealthy when only one
server is left.

The two limit rules leave Unknown children out by default.

## Health objective

A health objective is a goal you set for an entity, as a percentage of time. Checkout's objective of 99.5 % means:
over the time you look at, Checkout may be Unhealthy for at most 0.5% of it.

The plugin compares it with what the entity **achieved** over the time range. Achieved is the time the entity wasn't
Unhealthy, out of the time its state was known. Degraded time doesn't count against the objective, as in Azure.
Time with an Unknown state doesn't count either way.

## Commitment

A commitment is an entity that stands for something you promise your users, such as "customers can check out".
An entity is a commitment when it has a health objective. The root entity is the exception: its objective is the
model's own. Commitments are a concept of this plugin, not of Azure.

- The **Commitments** table lists them with their health objective and what they achieved.
- Alert cards are about commitments. See [Notifications](../notifications/how-it-works.md).

## Nested entities

An entity can stand for a group of entities of its own. In the test model, Checkout
needs Payments, which has entities of its own. Payments shows in the shop's graph as one entity. Its state
there is the state of the group's top entity.

When several entities nest the same model, a graph that opens nested entities draws that model once, under the first
of them (with an alert, under the alerted entity). The entity that holds the full copy has a **Shared** mark; the others stay one card with a **Nested** mark, and a select on
it goes to the full copy.

## Main models

Models can nest each other: an entity of one model stands for another model or one of its entities. The plugin works out
the references and nobody configures them:

- A **main model** is one no other model references. Main models are where you start: the dashboard's model picker lists them first.
- A model nested in two or more models, such as a gateway several services depend on, says **nested in N** in its row,
  and its page has a **Nested in N** chip that lists those parent models.
- A model nested in one other model says **nested in 1**.

A model that references itself, or references another through several entities, counts once. References across sources
count too: a custom model can nest an Azure Monitor health model. They're read from what the plugin already has (the
copies of the Azure models and the custom model files), never from a live Azure read, and a model whose copy hasn't been
read yet isn't claimed to be main.

## History

The plugin keeps the history of every state change, so the views can show the past.

- Azure keeps the history of Azure Monitor health models for 30 days.
- Grafana keeps the history of custom health models as annotations. See
  [How custom models work](../health-models/custom/overview.md#history).
