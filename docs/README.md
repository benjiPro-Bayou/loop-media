# Handover index

The documents in the project pack's handover index (section 5), and where
each one lives. The handover is complete when every document exists, is
current, and has been reviewed by the receiving team.

| Document | Contents | Audience | Where |
| --- | --- | --- | --- |
| Architecture decision records | One record per decision, with context and consequences | Architects, engineers | [adr/](adr/README.md) |
| System architecture and data flow | Diagram, modules, flows, communication matrix, data classification | Everyone | [architecture.md](architecture.md) |
| API reference | Operations, rules, Swagger UI and the versioned OpenAPI file | Frontend, partners | [api/](api/README.md) |
| Security guide | Header standard, auth flows, key rotation, threat model, pen-test status | Security, operations | [security-guide.md](security-guide.md), [threat model](../security/threat-model/README.md) |
| Local setup | Run everything on a Mac or Linux laptop with one command, phone app included | Everyone | [local-setup.md](local-setup.md) |
| Deployment guide | Docker Compose, settings, Helm chart for Kubernetes, test APK and sample data | Operations | [deployment-guide.md](deployment-guide.md) |
| Runbooks | One per alert: symptoms, checks, fix, escalation | On-call engineers | [runbooks/](runbooks/README.md) |
| Backup and disaster recovery | Backup and restore steps, measured RPO and RTO | Operations | [backup-and-restore.md](backup-and-restore.md) |
| User and admin manuals | Workflows for creators, finance, admins and testers | Support, operations | [manuals/](manuals/README.md) |
| Test reports | Unit, integration, contract, end-to-end, security scans, restore drill | QA, management | [reports/test-report-2026-12-08.md](reports/test-report-2026-12-08.md), [reports/restore-drill-2026-12-08.md](reports/restore-drill-2026-12-08.md), [reports/security-assessment-2026-12-08.md](reports/security-assessment-2026-12-08.md) |
| Project close report | Status against the checklist, open risks and items, lessons learned | Management | [reports/project-close-report.md](reports/project-close-report.md) |
| Release 2 close report | Coins, gifts and Shop: what shipped, tests, open questions | Management | [reports/release-2-close-report.md](reports/release-2-close-report.md) |
| Gate I review | Gaps found in the handover and what was added | Management, receiving team | [reports/gate-i-review.md](reports/gate-i-review.md) |
