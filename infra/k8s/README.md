# Kubernetes (RKE2)

- `charts/loop/`: Helm chart for the application workloads: core-api (with
  a pre-install/pre-upgrade migration Job), web client, admin and finance
  portals, ingress, NetworkPolicies and PodDisruptionBudgets. Secrets come
  from Vault's agent injector; pods join the Linkerd mesh.
- `validate.sh`: `helm lint`, `helm template` (default, staging and
  production values) and kubeconform against the Kubernetes 1.33 schemas.
  CI runs it (`.github/workflows/k8s.yml`).
- `environments/`: staging and production values (ADR 0055).
- `argocd/`: the Argo CD project and the two applications.
- `platform/`: RKE2 node configuration and Rook Ceph (cluster, object
  store, users, `buckets.sh`); see `platform/README.md`.

Platform services (PostgreSQL, Redis, NATS, MinIO, Keycloak, Vault,
OpenSearch, NGINX ingress, Linkerd, Prometheus) are installed from their
vendors' charts or operators and are not part of this chart. The chart has
been validated statically; it has not yet run on a cluster (a local kind
cluster could not start in the build sandbox). See
`docs/deployment-guide.md` section 3.

    helm upgrade --install loop infra/k8s/charts/loop -n loop \
      --set images.tag=<commit-sha> -f <environment-values>.yaml
