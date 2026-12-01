# Name your resource types

Each card on the graph shows its entity's resource type, such as "Storage account", with an icon. This page is for
Grafana Admins who change those names and icons. Everyone can read the list.

## Change a type's name or icon

Each card on the graph shows its entity's resource type, such as "Storage account", with an icon. AzX Health Models
ships a list of names and icons for Azure, AWS and Google Cloud types. Grafana Admins change the list on **Settings** >
**Resource types**.

The **Resource types** tab shows one catalog at a time. Choose it with **Catalog** at the right of the tabs: **Azure**,
**AWS**, **GCP** or **Custom**. The **Icons** tab lists the icons. A type belongs to the catalog its
identifier names: `Microsoft.Web/sites` is Azure, `AWS::Lambda::Function` is AWS, `run.googleapis.com/Service` is
GCP, and anything else, such as `shop/queue-worker`, is Custom. A type with a dot in its first part, such as
`contoso.shop/basket`, looks like an Azure type and belongs to Azure; write your own types as `shop/basket`. A catalog
refuses a type of another catalog and says which one it belongs to.

1. Open **AzX Health Models** > **Settings** > **Resource types**.
2. Under **Catalog**, select the catalog, and find the type. The search looks at the type and the name.
3. Change the **Name** or pick an **Icon**. The row says **edited**.
4. To remove a shipped type from the cards, select the eye. The row says **hidden**, and its cards get a name made
   from the type and the cube icon. **Unhide** brings it back.
5. To add a type the list lacks, select **Add a type**.
6. Select **Save the Azure catalog** (or the catalog you edit). Graphs drawn from then on use your changes.

**Revert** puts a shipped row back, and **Delete** removes a row you added. **Reset to shipped** drops all your
changes in a catalog, and a new version of AzX Health Models keeps your changes on top of its newer list.

## Work with a YAML file

| Button                  | What you get                                                            |
| ----------------------- | ----------------------------------------------------------------------- |
| **Download YAML**       | The whole catalog as it's now                                          |
| **Download my changes** | Only the rows you edited, added or hid, ready for a pull request        |
| **Upload YAML**         | Your changes replaced with the file's differences from the shipped list |

**Upload YAML** shows how many rows the file renames, adds, hides and drops as equal to the shipped list. Select
**Replace my changes** to keep them. A file that doesn't validate lists its errors and changes nothing. On **Custom**
the file's rows replace all rows.

A catalog file looks like this. `icon` takes any icon name from the **Icons** tab, which shows Grafana's Unicons-style icons (170) with their names; select an icon to copy its name.

```yaml
apiVersion: healthmodels.azxmod.github.io/v1
kind: ResourceTypes
name: azure
types:
  - type: Microsoft.Web/sites
    name: App Service
    icon: cloud
  - type: Microsoft.Cache/redisEnterprise
    hidden: true
```

![The Resource types tab of the Settings page: the Azure catalog with each type's name and icon](../images/administration/resource-types.jpg)
