# Grafana with the AzX Health Models app baked in. Built from the repository root (examples/deploy.sh):
#   docker build -f examples/image/Dockerfile .
# after the plugin is built (plugin/dist: npm run build and mage -v build:linux).
FROM grafana/grafana:13.3.1

# Plugins live outside Grafana's data directory (/var/lib/grafana)
ENV GF_PATHS_PLUGINS=/var/lib/grafana-plugins
COPY --chown=472:0 plugin/dist /var/lib/grafana-plugins/azxmod-healthmodels-app

COPY examples/image/grafana.ini /etc/grafana/grafana.ini

# The address the plugin calls Grafana at (the app's and the datasource's grafanaUrl, provisioned from this). Grafana's
# public address goes through the ingress and its IP allow list, which Grafana's own outbound address isn't on. App
# Service listens on 8080 and overrides it.
ENV GRAFANA_INTERNAL_URL=http://localhost:3000/
# The plugin's own database: SQLite in Grafana's data folder unless a deployment sets a server (GRAFANA_DB_ENGINE and
# the rest, which the Terraform examples do)
ENV GRAFANA_DB_PATH=/var/lib/grafana/healthmodels.db

# The app enabled, the datasource with managed identity, the Teams contact points, templates and policy, and the
# Health model alert rule
COPY stack/grafana/provisioning/plugins /etc/grafana/provisioning/plugins
COPY examples/image/provisioning/datasources /etc/grafana/provisioning/datasources
COPY stack/grafana/provisioning/alerting/contact-points.yaml stack/grafana/provisioning/alerting/health-model-alerts.yaml /etc/grafana/provisioning/alerting/

# The sample custom health model on Grafana's built-in TestData datasource (needs nothing else); a file share mounted
# at /etc/grafana/custom-models replaces it with your own models
COPY stack/grafana/provisioning/datasources/testdata.yaml /etc/grafana/provisioning/datasources/testdata.yaml
COPY stack/models/custom/testdata-demo.yaml stack/models/custom/testdata-states.yaml stack/models/custom/testdata-cycle.yaml /etc/grafana/custom-models/
