# Name your tenants

A tenant is where a model lives: an Azure tenant, or what a custom model's file names with `tenant`. This page is for
Grafana Admins who give tenants readable names, and for everyone who filters by tenant. A custom model without a
tenant is in **Default**.

## See your tenants

Open **AzX Health Models** > **Settings** > **Tenants**. The tab has a row for each tenant your models are in,
**Default** included: its key, **Your name**, **Name in Azure** when Azure names it, the number of **Models**, the
**Datasources** that list them and the **Last change**.

![The Tenants tab: a row per tenant with its key, your name, its models and datasources](../images/administration/tenants.jpg)

## Name a tenant

1. On the **Tenants** tab, select the pencil on the tenant's row.
2. Enter the name, then save. An empty name removes it.

A tenant's name is the one you gave it, else the name Azure has for it, else its key shortened. If someone else changed
the name since you opened the page, the save is refused and the page shows who changed it.

## Where tenants show

With models in two or more tenants:

- **Commitments**, **Models**, **Alerts** and **Maintenance** have a **Tenant** filter as the first filter. One choice
  holds on all four pages, and Grafana remembers it for you.
- A model's row says "owner · tenant", and the **Alerts** list says the tenant under the model's name.
- The model page and the alert drawer show the tenant as a gray badge.
- The Teams card, the email and the graph image show the tenant among the details.

With one tenant, none of this shows.
