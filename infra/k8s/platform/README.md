# Platform: RKE2 and Rook Ceph (decision D7, ADR 0055)

Loop runs on-prem on RKE2 with Rook Ceph for object storage (RGW, S3
API) and block volumes. Build **staging first**, run the launch checklist
on it, then build production the same way.

| Step | Files | Notes |
| --- | --- | --- |
| 1. RKE2 servers (3) and agents | `rke2/server-config.yaml`, `rke2/agent-config.yaml` | CIS profile, secrets encryption, etcd snapshots every 6 h to S3 |
| 2. Rook operator | upstream chart `rook-release/rook-ceph` v1.18 | namespace `rook-ceph` |
| 3. Ceph cluster | `rook-ceph/cluster.yaml` | 3 mons, OSDs on raw disks of the storage nodes |
| 4. Object store and users | `rook-ceph/object-store.yaml` | RGW `loop` behind TLS on 443; users `loop-admin`, `core-api`, `media-worker` |
| 5. Buckets and policies | `rook-ceph/buckets.sh` | same buckets, rules and policies as `infra/compose/minio` |
| 6. Platform services | vendor charts | CloudNativePG, Redis, NATS, Keycloak, Vault, OpenSearch, Linkerd, kube-prometheus-stack, Loki, Tempo, Argo CD |
| 7. Loop | `../argocd/` | `project.yaml`, then `loop-staging.yaml` (auto sync) or `loop-production.yaml` (manual) |

Sizing for the launch SLOs (50,000 daily users): production 3 servers
(4 vCPU, 16 GiB), 6 agents (16 vCPU, 64 GiB) of which 3 carry Ceph OSDs
(4 x 4 TB NVMe each, replica 3 for metadata, erasure coding 4+2 for video
data), 2 GPU-less transcode nodes for the media worker. Staging: 3 nodes
(8 vCPU, 32 GiB, 2 x 2 TB) running everything.

The manifests are checked with kubeconform where schemas exist
(`../validate.sh`); Rook custom resources are checked against the Rook
CRD schemas when they are available offline, otherwise skipped.
