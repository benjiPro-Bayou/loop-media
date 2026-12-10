# Help desk manual

Audience: customer support agents. Needs the `support` role and an OTP
app; the desk asks for a sign-in with OTP in the last 5 minutes. On the
development stack the `staff` user has the role. Portal:
http://localhost:3003 (ADR 0017).

## Where tickets come from

Customers write from the mobile app: Settings > Support > Contact support.
They pick a topic (account, coins and payouts, their videos, safety,
something else), a subject and a message. Safety requests start at high
priority, everything else at normal. A customer can have 10 unsolved
requests at a time.

## The queue

- **My queue**: new and open tickets assigned to you.
- **Unassigned**: new and open tickets nobody has taken.
- **Waiting**: tickets waiting on the customer.
- **Solved**: closed tickets (a customer reply reopens one).

Each row shows the first-response clock: "due in 3h" or, in red,
"overdue 25m". Targets: urgent 1 hour, high 4 hours, normal 24 hours, low
72 hours (open question OQ-D1). The badge at the top counts your queue and
the overdue tickets.

## Working a ticket

1. Open it from the queue. **Assign to me** takes it; **Release** hands it
   back. Replying also assigns an unassigned ticket to you.
2. Set **Priority**, or **Escalate** to make it urgent. Before the first
   answer, the due time follows the priority.
3. Tick **Internal note** to write something only agents see, then **Add
   note**.
4. Insert a **macro** and edit it, then **Send & pending** (waiting on the
   customer) or **Send & solve**. The customer gets a notification in the
   app and sees the reply as "Loop Support".

Assignment, priority and status changes are on the audit trail (admin
portal, action `ticket.updated`).

Never ask a customer for their password or one-time codes. For report
outcomes, payouts and account actions, the decision belongs to Trust &
Safety or Finance; use the macros to explain where it is.
