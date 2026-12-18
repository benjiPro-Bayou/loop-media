"use client";
import { useParams } from "next/navigation";
import { Inbox } from "@/components/Inbox";

export default function MessagesPage() {
  const { id } = useParams<{ id: string }>();
  return <Inbox open={id} />;
}
