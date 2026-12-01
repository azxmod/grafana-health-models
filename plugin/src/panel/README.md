# AzX Health Graph

This panel is installed as a nested plugin of the **AzX Health Models** app plugin.

It draws a health model as a graph, like the Azure portal's Graph view. Each card is an entity in its health state's
color. Select a card to see the entity's details.

An entity can nest other entities: switch on **Expand nested entities** and every unhealthy or degraded
nesting entity shows the entities it nests, down to the deepest failing ones, in the same graph. Healthy ones stay one
card. **Nested depth** sets how many levels open; empty uses the Nesting depth setting of AzX Health Models (default 4).

It also has a Timeline view: each entity's state over the time range.

The plugin's dashboards use it. To add it to your own dashboard, pick **AzX Health Graph** as the visualization and query
the **AzX Health Models** datasource.
