# Voxy Backend — Golang Revamp

This folder is the new home of the Voxy backend.

The old Voxy app was full-stack Next.js: the frontend, API routes, AI agent,
database access, payments, wallet, receipts, voice, scripts, and tests all
lived in one Next.js codebase. On branch `dr-doom-voxy-revamp-01`, the Next.js
backend has been cleared out and the frontend has been left in place. This Go
backend started as setup only. Sprint 0 added the foundation (config,
middleware, structured errors, health/readiness, Bachs naming, DB baseline).
Sprint 1 (IFE-61/62/66/69) implements auth, businesses, catalog, inventory
reservations, and image upload against Postgres (`internal/store`), with an
in-memory store for tests. Module routes return 503 until `DATABASE_URL`
points at a confirmed database with migrations `0001` and `0002` applied.
It is not wired to the frontend yet.

## Product direction this backend must serve

Voxy is an always-online AI employee for businesses. For version 1, the sharp
wedge is busy food vendors and similar businesses that already receive online
orders. The agent must:

1. Answer customers quickly on the channels they already use.
2. Check live catalogue, price, and inventory/availability data.
3. Build the order and confirm it with the customer.
4. Send a payment link and collect payment through a trusted provider.
5. Notify the business only with a confirmed, paid, itemized order.
6. Hand off to a human whenever it is unsure, the customer asks, or the
   situation is sensitive.

WhatsApp is the first channel to prioritize, the web ordering page is the
fallback for QR codes and social-media bios, Telegram comes next, and voice
calls are a later phase. Voice notes should be supported before full voice
calling because customers already send them.

Keep the engine general enough for other businesses, but prove it first with
one narrow cluster: busy vendors with real peak-hour order pain. Validate with
paying pilots before building the full platform.

## Non-negotiable rules

- **The LLM is a translator, not the business.** It turns messy customer
  messages into structured tool calls. Go validates everything and owns the
  truth.
- **Never invent business data.** Products, prices, availability, delivery
  fees, hours, and policies come only from approved business data.
- **The LLM never does money math.** Go computes subtotals, discounts,
  delivery fees, service fees, and totals from database prices.
- **All money is integer kobo.** No floats near money, ever.
- **Confirm before commitment.** The customer sees the full order summary
  before payment. The agent only requests payment; it can never claim a charge
  succeeded.
- **Payment truth comes from the provider.** Only a signature-verified webhook
  or a server-side verification call can mark an order paid. Redirects and
  receipt screenshots are not proof.
- **Idempotency everywhere money moves.** Orders, payment initialization,
  webhooks, ledger credits, receipts, refunds, and withdrawals must be safe to
  retry without duplicating effects.
- **Human handoff always works.** Complaints, allergies or health questions,
  payment disputes, bulk negotiation, abuse, and low-confidence situations go
  to a person and pause the agent for that conversation.
- **Tenant isolation from day one.** Every business-owned row carries a
  business ID, and every query is scoped by it.
- **Do not hold vendor money by default.** Prefer Bachs connected accounts and
  settlement so the vendor is settled directly and Voxy's fee is separated
  automatically. Only build a stored-balance wallet if the team explicitly
  chooses that regulated, higher-trust model.

## What the old Next.js backend contained

The removed backend was substantial. At the start of this branch the repo had
401 files. The backend surface included:

- `src/app/api/**` — 55 route files: assistant chat/TTS, Google auth,
  notifications, auth, business operations, businesses, conversations,
  customers, health, orders, payments, products, receipts, upload, and voice.
- `src/lib/ai/**` — agent reasoning, tools, grounding, handoff, intent,
  model providers and fallbacks, multilingual handling, voice STT/TTS, prompt
  building/sanitizing, security, and observability.
- `src/lib/services/**` — payment, Bachs, wallet, receipt, credit, and
  operations services.
- `src/lib/admin-engine/**` and `src/lib/admin_queries/**` — admin alerts,
  anomaly detection, audit, business control, credit guard, and system health.
- Server helpers for auth/JWT/OTP, database/Prisma, Supabase, Cloudinary,
  email, notifications, logging, responses, sentiment, language detection,
  tracking, and typing state.
- `prisma/**` — PostgreSQL schema and migration. Models were `Business`,
  `Product`, `Customer`, `Conversation`, `Order`, `OrderItem`, `Payment`,
  `PaymentEvent`, `BusinessWallet`, `LedgerTransaction`, `Withdrawal`,
  `Receipt`, `AgentActivity`, `AuditLog`, `Alert`, and `OtpToken`.
- `sql/**`, `scripts/**`, `src/scripts/**`, and `scratch/**` — schema patches,
  migrations, seed/fix scripts, provider/model tests, and one-off experiments.
- `tests/**` — agent, grounding, order-builder, product-tool, sales,
  multilingual, escalation, end-to-end, TTS, and voice tests.

The old documented API modules were: authentication, business profile and AI
configuration, products, customers, conversations and chat, orders, payments
and Bachs checkout, business wallet/ledger/withdrawals, receipts, business
operations dashboard, and health check. The modules below preserve that work,
reorganized for Go and corrected where the revamp direction changes it.

## Target architecture

One Go modular monolith. No microservices until a real bottleneck forces it.

```text
backend/
  cmd/api/                 # process entrypoint
  internal/
    auth/                  # identity, sessions, OTP, OAuth, roles
    businesses/            # tenants, profiles, slugs, AI configuration
    catalog/               # products, extras, availability, inventory
    customers/             # customer identity per business/channel
    conversations/         # messages, state, escalation, handoff
    agent/                 # LLM orchestration, tools, grounding, evals
    orders/                # carts, state machine, holds, totals
    payments/              # Bachs, webhooks, refunds, splits
    wallet/                # balances, ledger, withdrawals if needed
    receipts/              # receipt snapshots and retrieval
    operations/            # metrics, alerts, audit, admin
    channels/              # web, WhatsApp, Telegram, voice adapters
    notifications/         # email, dashboard, WhatsApp pings
    uploads/               # signed/direct image uploads
    billing/               # Voxy plans, usage, per-order fees
    config/                # environment configuration
    httpapi/               # HTTP routing and transport concerns
    platform/              # database, jobs, observability, limits
  migrations/              # SQL migrations
  api/                     # OpenAPI contract
```

Recommended stack:

- Go standard library `net/http` first; add `chi` only if routing needs it.
- PostgreSQL as the source of truth, with `pgx` and `sqlc` for type-safe SQL.
- SQL migrations with `goose` or `golang-migrate`.
- Postgres-backed jobs first, for example River. Add Redis only for a proven
  need such as rate limiting or short-lived locks.
- Server-sent events for live dashboard order updates.
- Structured logs with business, conversation, order, and payment IDs.
- Next.js stays as frontend only: landing page, vendor dashboard, and public
  ordering pages. It consumes the Go API and never queries the database.

## Module-by-module replication plan

### 1. `auth` — authentication and access

**Old backend:** signup, login, logout, current user, change/forgot/reset
password, OTP verification, Google OAuth start/callback, JWT helpers, admin
auth, and business ownership checks. `Business` stored email, password hash,
and verification state; `OtpToken` supported verification flows.

**Replicate in Go:**

- Business owner signup, login, logout, refresh/session handling, and `me`.
- Password hashing with a modern algorithm, OTP issue/verify with expiry and
  attempt limits, forgot/reset password, and change password.
- Google OAuth authorization and callback.
- Role-based access for business owner, staff, and Voxy admin/lighthouse users.
- Ownership middleware: a business user can only access their own business.
- Audit events for login, password, OTP, and role changes.

**Improve:** separate the login identity from the business profile instead of
making `Business` carry both forever. Decide early whether staff accounts are
in V1; if yes, model users and business memberships properly.

**Priority:** first. Everything else depends on tenant identity.

### 2. `businesses` — tenants, profile, and AI configuration

**Old backend:** get business by ID, public profile by slug, update profile
and AI configuration. Fields included name, slug, logo, description, category,
contact phone, address, social links, hours, policies, delivery information,
supported languages, and AI config such as persona, tone, rules, permitted
actions, and escalation triggers. Public responses stripped private fields.

**Replicate in Go:**

- Business creation, owner view, public slug view, and profile updates.
- Opening hours, temporary closure, pause-orders switch, delivery zones/fees,
  pickup/delivery settings, policies, and supported languages.
- AI configuration: persona, tone, rules, permitted tools/actions, escalation
  triggers, auto-accept rules, and human handoff contacts.
- Strict public/private response separation. Never expose password data, AI
  internals, private email, payment configuration, or internal notes publicly.

**Improve for V1:** add structured delivery zones and fees instead of only
free-text delivery info. The agent needs machine-readable rules to quote an
order correctly.

**Priority:** first, with auth and catalog.

### 3. `catalog` — products, availability, and inventory

**Old backend:** list, create, update, and delete products; product
availability endpoint; business product listing. `Product` had business ID,
name, description, `priceKobo`, `discountKobo`, currency, image URL,
`isAvailable`, optional `stockQuantity`, and tags.

**Replicate in Go:**

- Product/menu CRUD scoped to a business, with search, tags/categories,
  pagination, image URL, price, discount, and availability.
- One-tap sold-out/available toggles for peak-hour use.
- Optional stock quantities, low-stock thresholds, and stock adjustments with
  an audit trail.
- Extras/add-ons, variants, and item notes where the menu needs them.
- Bulk menu import during onboarding, starting with a spreadsheet or structured
  draft reviewed by the vendor.

**Improve for V1:** inventory means "what can I sell right now?" Do not build
recipes, suppliers, or a full ERP. When an order is accepted or awaiting
payment, hold stock briefly so the agent cannot oversell the last portion.
Release the hold on expiry, rejection, or cancellation.

**Priority:** first. The agent is only as good as this data.

### 4. `customers` — customer identity

**Old backend:** create/register customers, list business customers, get and
update a customer, and list a customer's conversations. `Customer` stored
business ID, name, phone, email, and channel (`web_chat` or `voice`).

**Replicate in Go:**

- Customer records scoped per business and channel identity: web session,
  WhatsApp number, Telegram ID, and later voice caller.
- Name, phone, email where available, saved delivery addresses, preferences,
  last order, and repeat-order data.
- Business customer list with search, pagination, conversation history, and
  order history.
- Merge/dedupe rules when the same person appears on more than one channel.

**Improve:** customer data belongs to the vendor. It must be exportable and
deletable, never sold, and never used to market another vendor. Say this in
writing; it is a selling point.

**Priority:** early, but keep it lean.

### 5. `conversations` — messages, state, and handoff

**Old backend:** create conversations, send messages, get conversation,
escalate by conversation or globally, report, and typing state. Conversations
stored business, customer, status (`active`, `handed_off`, `closed`), messages
as JSON, and agent state. Escalation created alerts, agent activity, and email
notification.

**Replicate in Go:**

- Conversation and message tables. Prefer one row per message over a JSON blob
  so inbox queries, pagination, search, and analytics stay sane.
- Message roles that distinguish customer, AI assistant, human staff, and
  system. The old contract could not distinguish human takeover replies from
  AI replies; fix that.
- Conversation stage and cart state stored server-side, not only in the LLM
  prompt.
- Business inbox endpoint: all conversations for a business with status
  filters and pagination. The old backend gap list called this out.
- Escalation and handoff: pause the agent, notify the business loudly, record
  the reason, and let staff resume or close the conversation.
- Typing/presence only where the channel supports it.

**Priority:** early. This is the vendor's inbox and the agent's memory.

### 6. `agent` — reasoning, tools, grounding, and safety

**Old backend:** reasoning layer, conversation engine/context, intent
classification, system instructions, business-data gateway, grounding and
policy checking, handoff manager, sales playbook and objection handling,
product/order/payment tools, tool registry with permissions, provider chain
and fallbacks, prompt sanitizing, language handling, observability, and tests
for grounding, order building, product tools, sales behavior, and
multilingual behavior.

**Replicate in Go:**

- A small, sharp tool set:
  - `get_menu`
  - `check_availability`
  - `get_product_details`
  - `update_cart`
  - `quote_delivery`
  - `create_order`
  - `request_payment`
  - `get_order_status`
  - `escalate_to_human`
- Tool permissions granted per turn. A tool the turn was not granted cannot
  run.
- Business-data gateway as the only path to facts. Tools read approved data;
  the model does not browse or invent.
- Structured tool calls and validated JSON. If model output fails validation,
  retry once, then fall back to buttons/list menus or handoff. The customer
  should never see a broken agent.
- Provider abstraction with timeouts, fallback, cost/token logging, and a
  small/fast model for routine turns. Use a stronger model only for messy
  multi-item orders or recovery.
- Conversation state summary per turn so "add one more drink" and "same as
  yesterday" work.
- Language support only where evaluated. Do not advertise five languages
  until each passes real ordering tests.
- Agent activity log for every tool call, handoff, payment request, and
  failure.

**Evaluations are part of the module, not an afterthought.** Build a golden
set of at least 100 realistic conversations: typos, mixed language, voice-note
transcripts, sold-out items, mid-order changes, wrong addresses, price
questions, complaints, allergy questions, and requests for a human. Every
prompt or model change must pass: correct items, correct server-side total, no
invented items, correct confirmation, correct handoff.

**Priority:** core V1, after catalog/orders/payments contracts exist.

### 7. `orders` — cart, state machine, and fulfilment

**Old backend:** create orders with server-side price calculation and
idempotency key, get order, update draft items, update status, cancel order,
and list orders by business. Statuses were `draft`, `confirmed`, `paid`, and
`cancelled`. `OrderItem` stored product, quantity, and unit price in kobo.

**Replicate and expand in Go:**

```text
DRAFT -> AWAITING_VENDOR_ACCEPT -> AWAITING_PAYMENT -> PAID ->
PREPARING -> READY -> OUT_FOR_DELIVERY / PICKED_UP -> COMPLETED

Side exits: REJECTED, EXPIRED, CANCELLED, REFUND_PENDING, REFUNDED
```

- Server-side totals from current database prices, discounts, delivery zone
  fee, and any transparent service fee.
- Idempotent order creation.
- Vendor accept/reject, or auto-accept only when the vendor enables it and all
  items are available.
- Payment-link expiry, stock-hold release, and polite customer notification
  with one-tap reorder.
- Fulfilment details: pickup or delivery, address, phone, notes, scheduled or
  pre-order time later.
- Order events table for every state change, actor, and timestamp.
- Vendor order board queries by status, with live updates.

**Improve:** payment before vendor acceptance creates refund risk. Accept or
reserve first, then collect payment, unless the vendor explicitly enables
auto-accept.

**Priority:** core V1.

### 8. `payments` — Bachs checkout, verification, and webhooks

**Old backend:** initialize payment, verify by reference, Bachs webhook,
browser callback, list payments, and get payment details. It used unique
references, HMAC-SHA512 webhook validation, idempotent `PaymentEvent`
handling, server-side totals, and on success updated payment/order, credited
the ledger, created a receipt, and logged audit/alert records.

**Replicate in Go:**

- Initialize Bachs checkout for an accepted order with a unique reference.
- Verify amount and currency server-side before trusting any result.
- Webhook endpoint that verifies the signature, stores the raw event, returns
  quickly, processes asynchronously, and treats duplicate events as no-ops.
- Callback endpoint for browser return only. It may show status; it must not
  be the source of payment truth.
- Payment list/details for the business, refund flow, and failed/expired
  payment handling.
- Bachs connected account per vendor with settlement: vendor settlement goes
  directly to the vendor, Voxy's fee is split automatically.
- Decide explicitly who bears Bachs fees and show it in the order summary.
  Never silently absorb payment or messaging costs.

**Priority:** core V1. This module must be boring, tested, and exact.

### 9. `wallet` — balances, ledger, and withdrawals

**Old backend:** business wallet with available and pending balances in kobo,
immutable ledger transactions (`CREDIT`, `DEBIT`, `FEE`, `WITHDRAWAL`,
`REVERSAL`), withdrawal requests, Bachs payout destinations, atomic balance
reservation, and failure reversal.

**Replicate only if the money model needs it:**

- If Voxy uses Bachs connected accounts/settlement and never holds vendor funds, this
  module becomes a fee/revenue ledger for Voxy, not a vendor stored-balance
  wallet. That is the preferred V1 model.
- If the team deliberately chooses stored balances, replicate the old module
  fully: double-entry-style immutable ledger, pending/available balances,
  withdrawal idempotency, recipient verification, reservation, reversal on
  failure, and reconciliation reports.
- Either way, ledger entries are append-only. Corrections are new reversal
  entries, never edits to history.

**Priority:** decision required before implementation. Do not rebuild a wallet
just because the old backend had one.

### 10. `receipts` — proof of paid orders

**Old backend:** automated unique receipt numbers on verified payment,
complete snapshot of order items, customer, business, and payment metadata,
with retrieval by receipt ID, order ID, or payment ID.

**Replicate in Go:**

- Generate exactly one receipt per successful payment/order.
- Store an immutable snapshot so later menu or price changes do not rewrite
  history.
- Authenticated business retrieval and a safe customer receipt link.
- Receipt data for dashboard, email/WhatsApp confirmation, and support.

**Priority:** with payments.

### 11. `operations` — dashboard, alerts, audit, and admin

**Old backend:** dashboard metrics, agent activity, audit logs, alerts,
mark-alert-read, admin alerts/anomaly detection/audit/business control/credit
guard/system health, and lighthouse/admin frontend support.

**Replicate in Go:**

- Dashboard summary: today's orders, paid revenue, chats, conversion from
  chat to paid order, top items, missed/expired orders, and peak hours.
- Alerts for paid orders, handoffs, payment failures, low stock, and system
  problems. Paid-order and handoff alerts must be loud.
- Audit log for business, catalog, order, payment, auth, and admin actions.
- Agent activity and cost reporting per business.
- Admin operations with strict role checks and audit trails.
- Health and readiness endpoints that check database and critical providers
  without leaking secrets.

**Improve:** compute metrics server-side. The old frontend had to aggregate
from multiple endpoints, which does not scale.

**Priority:** dashboard basics in V1; deep admin analytics later.

### 12. `channels` — web, WhatsApp, Telegram, and voice

**Old backend:** web assistant chat, public storefront chat, voice chat,
voice sessions, TTS route, YarnGPT voice integration, STT/TTS providers,
language utilities, and voice tests. WhatsApp was only a place to share the
Voxy link; Telegram was absent.

**Replicate in Go, in this order:**

1. **WhatsApp:** vendor number integration through the WhatsApp Cloud API or a
   BSP with coexistence where possible, inbound webhooks, list/button
   messages, order summaries, payment links, status updates, and handoff.
   Design short conversations because messaging has per-message cost. Pass
   messaging costs through on the vendor's account.
2. **Web:** public ordering page per business slug with the same agent core
   plus tap-to-order menu. Fast on cheap Android phones and bad networks.
3. **Telegram:** bot adapter reusing the same conversation, cart, order, and
   payment core.
4. **Voice notes:** transcribe, then treat as text in the same agent flow.
5. **Voice calls later:** sessions, STT, agent turn, TTS, interruption/barge-in,
   and provider fallback. Do not let voice calling delay paid-order V1.

Every channel adapter translates channel events into the same internal
conversation events. Business logic must not be duplicated per channel.

**Priority:** WhatsApp and web for V1; Telegram next; calls later.

### 13. `notifications` — telling the right person once

**Old backend:** notifications route, email alerts on escalation, mailer
helpers, operational alerts, and dashboard notification support.

**Replicate in Go:**

- Vendor notifications for paid orders, handoffs, rejections, refunds, and
  low stock: dashboard sound/SSE plus WhatsApp ping to the owner.
- Customer notifications for order accepted, payment confirmed, preparing,
  ready, out for delivery, cancelled, and refunded.
- Email for account, security, receipts, and escalation fallback.
- Notification outbox with retries so a provider failure does not lose the
  message or duplicate it endlessly.
- Template management for WhatsApp messages outside the customer-service
  window. Keep templates utility-only and boring.

**Priority:** paid-order and handoff notifications are V1-critical.

### 14. `uploads` — images and storage

**Old backend:** upload route, Cloudinary helper, Supabase storage SQL/fixes,
and product/business image URLs. The backend gap list noted that direct image
upload and storage were incomplete in the documented contract.

**Replicate in Go:**

- Signed/direct upload flow for product and logo images.
- File type, size, and ownership validation.
- Image URL storage on products/businesses, replacement, and deletion rules.
- No public bucket writes without authorization.

**Priority:** needed for real menus, but simple.

### 15. `billing` — Voxy's own revenue and usage limits

**Old backend:** credit service, AI usage logs, credit guard, pricing plans on
the site, and wallet/fee concepts. The site offered Starter at ₦15,000/month
and Business at ₦45,000/month, with payments and handoff only on Business and
unlimited text conversations on Starter.

**Replicate with corrected pricing logic:**

- Payments and human handoff belong in every plan. Charge for volume,
  locations, reports, channels, and voice later.
- No unlimited AI/messaging promise. Track conversations, agent turns, model
  cost, messaging cost, and paid orders per business.
- Support per-paid-order pricing and/or subscription plans, setup fees, pilot
  periods, caps, invoices, and failed-payment handling for Voxy's own fees.
- Pass through WhatsApp messaging and payment-provider costs explicitly.
- Usage limits that degrade gracefully to button flows or handoff instead of
  silently burning margin.

**Priority:** pilot pricing can start simple, but usage metering must exist
before scale.

### 16. `platform` — database, jobs, security, and observability

**Old backend:** Prisma/PostgreSQL, Supabase, Neon/database helpers, SQL patch
files, seed/fix scripts, response helpers, logging, tracking, and health
checks.

**Build in Go:**

- PostgreSQL schema and migrations owned by this backend.
- Background workers for payment expiry, order timeouts, notification
  retries, daily summaries, receipt generation, and reconciliation.
- Webhook inbox/outbox patterns for provider events and notifications.
- Rate limiting, request IDs, structured logs, error tracking, and metrics.
- Secrets only through environment/secret management. Never commit real keys.
- Backups, restore drills, and migration rollback thinking before real vendor
  money depends on the system.
- Tests at module boundaries, especially orders, payments, ledger, agent
  tools, and webhook idempotency.

**Priority:** foundation work alongside the first modules.

## Frontend contract notes

The frontend remains Next.js for now. It should eventually call this Go API
for auth, businesses, catalog, customers, conversations, orders, payments,
receipts, operations, uploads, and billing. The existing frontend API client
files under `src/lib/api/` are useful references for the shapes the UI expects,
but they are not the contract. The contract will be defined in `api/` as
OpenAPI and versioned deliberately.

Known frontend/backend mismatches from the old audits to resolve during wiring:

- Dashboard metrics should come from one operations endpoint.
- Inbox needs business-level conversation listing with pagination.
- Public storefront must read the new business/catalog API, not legacy data.
- Wallet screens depend on the wallet-versus-split-payments decision.
- Customer search/filter and customer update need API support.
- Product search/tag filters and pagination should be supported server-side.
- Human staff messages must be distinguishable from AI messages.

## Build order

1. **Foundation:** config, database, migrations, health, logging, auth,
   businesses, catalog.
2. **Paid-order core:** customers, conversations, orders, payments, receipts,
   notifications.
3. **Agent core:** tools, grounding, provider fallback, eval set, handoff.
4. **Channels:** WhatsApp first, web ordering page, then Telegram.
5. **Operations:** dashboard metrics, alerts, audit, agent activity, admin.
6. **Money model:** billing, usage metering, split payments; wallet only if
   explicitly chosen.
7. **Later:** voice calls, repeat-order intelligence, promotions, loyalty,
   multi-branch, POS/rider integrations.

## Local setup

This setup phase has no database or provider wiring. The server only exposes
`GET /health`.

```bash
cd backend
cp .env.example .env
go run ./cmd/api
curl http://localhost:8080/health
```

Useful commands:

```bash
go run ./cmd/api
go build -o bin/voxy-api ./cmd/api
go test ./...
go vet ./...
gofmt -w .
```

No Docker and no Makefile in this phase. Run the backend directly with the
Go tooling until the team explicitly decides otherwise.

## Open decisions

- Wallet with stored balances, or Bachs connected accounts/settlement only?
  Recommendation: splits first; do not hold vendor money.
- Which WhatsApp provider/BSP, what markup, and does it support coexistence on
  the vendor's existing number?
- Who bears Bachs fees in the pilot offer: vendor, customer service fee, or
  split transparently?
- Which vendor cluster is first, and which five vendors get pilot offers?
- Are staff accounts and roles required in V1, or owner-only first?
- Which languages pass evaluation before they are advertised?
- What is the refund policy when a vendor cannot fulfil a paid order?

Do not start wiring modules until these decisions are recorded where they
affect money, identity, or channel onboarding.
