"use client";
import { AppShell } from "@/components/AppShell";
import { FollowRequests } from "@/components/People";

// Opened from a request in the inbox, or from Privacy (ADR 0063).
export default function FollowRequestsPage() {
  return (
    <AppShell>
      <div className="page">
        <h1 className="page-h1">Follow requests</h1>
        <FollowRequests />
      </div>
    </AppShell>
  );
}
