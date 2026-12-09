import { describe, expect, it } from "vitest";
import { slaLabel, ticketRef } from "./format";

const now = Date.parse("2026-12-09T12:00:00Z");

describe("slaLabel", () => {
  it("counts down to the first-response target", () => {
    expect(slaLabel({ sla_due_at: "2026-12-09T15:30:00Z", first_response_at: null, status: "new" }, now)).toEqual({ text: "due in 3h 30m", late: false });
  });
  it("flags a missed target", () => {
    expect(slaLabel({ sla_due_at: "2026-12-09T11:35:00Z", first_response_at: null, status: "open" }, now)).toEqual({ text: "overdue 25m", late: true });
  });
  it("is empty while waiting on the customer or solved", () => {
    expect(slaLabel({ sla_due_at: "2026-12-09T11:00:00Z", first_response_at: "2026-12-09T10:00:00Z", status: "pending" }, now).text).toBe("");
    expect(slaLabel({ sla_due_at: "2026-12-09T11:00:00Z", first_response_at: null, status: "solved" }, now).text).toBe("");
  });
  it("shows days for long waits", () => {
    expect(slaLabel({ sla_due_at: "2026-12-12T12:00:00Z", first_response_at: null, status: "new" }, now).text).toBe("due in 3d");
  });
});

it("formats ticket numbers", () => expect(ticketRef(10001)).toBe("SUP-10001"));
