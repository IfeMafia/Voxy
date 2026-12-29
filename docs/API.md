# Voxy API Documentation

This is the API contract for the Voxy Golang backend.

The Next.js frontend in `frontend/` must consume this contract only. It must not import backend internals or query the database directly.

## Status

This document describes the target V1 contract to implement in Go, based on the previous Next.js backend, the current frontend API clients, and the Voxy V1 direction: an always-online AI employee that manages inventory/availability, tends to orders, and collects payment.

Implementation status today:

| Area | Status |
| --- | --- |
| `GET /health`, `GET /ready` | Implemented (Sprint 0) |
| Auth (signup/login/me/OTP/reset/change/logout), businesses, catalog, inventory reservations, image upload | Implemented in Sprint 1 (IFE-61/62/66/69); requires `DATABASE_URL` and migrations `0001`+`0002` on a confirmed database |
| Customers, conversations, orders, payments, wallet, receipts, operations | Contract defined here, implementation pending |
| WhatsApp, Telegram, web chat channels | Contract defined here, implementation pending |
| Voice calls (English, Igbo, Yoruba) | V1 contract, implementation in Sprint 4 |

Do not treat an endpoint below as live until its module is implemented and tested.

## Base URL

Local development:

```text
http://localhost:8080
```

Versioned API base:

```text
/api/v1
```

Frontend environment:

```env
NEXT_PUBLIC_API_URL=http://localhost:8080/api/v1
```

## Global conventions

### Content type

Requests and responses use JSON unless an endpoint says otherwise.

```http
Content-Type: application/json
Accept: application/json
```

### Authentication

Business-owner endpoints require a bearer token returned by signup or login.

```http
Authorization: Bearer <token>
```

Public customer endpoints must never expose private business fields such as password hashes, owner email, internal AI configuration, wallet balances, or audit data.

### Money

All money amounts are integer minor units.

- Currency: `NGN`
- Minor unit: kobo
- `100` kobo = ₦1
- ₦1,000 must be sent as `100000`
- Never send floating-point money values

Field names should make the unit explicit, for example `priceKobo`, `amountKobo`, `totalKobo`, `deliveryFeeKobo`.

### IDs and timestamps

- IDs are UUID strings.
- Timestamps are ISO 8601 UTC strings.
- Slugs are lowercase, URL-safe, and unique per business.

### Standard response format

Success:

```json
{
  "data": {},
  "error": null
}
```

Error:

```json
{
  "data": null,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Human readable error description",
    "details": {}
  }
}
```

### Common error codes

| HTTP | Code | Meaning |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | Invalid request body or query |
| 401 | `UNAUTHORIZED` | Missing or invalid token |
| 403 | `FORBIDDEN` | Authenticated but not allowed for this business/resource |
| 404 | `NOT_FOUND` | Resource does not exist or is not visible to caller |
| 409 | `CONFLICT` | Duplicate slug, invalid state transition, or idempotency conflict |
| 422 | `UNPROCESSABLE_ENTITY` | Valid shape, invalid business rule |
| 429 | `RATE_LIMITED` | Too many requests |
| 500 | `INTERNAL_ERROR` | Unexpected server error |

### Pagination

List endpoints accept:

```text
?page=1&limit=20
```

Recommended list response:

```json
{
  "data": {
    "items": [],
    "page": 1,
    "limit": 20,
    "total": 0
  },
  "error": null
}
```

### Idempotency

Money and order creation endpoints must support idempotency.

Clients should send:

```http
Idempotency-Key: <unique-client-generated-key>
```

Required for:

- `POST /api/v1/orders`
- `POST /api/v1/payments/initialize`
- `POST /api/v1/business/withdrawals`

Webhook handlers must also be idempotent. Duplicate Bachs, WhatsApp, or Telegram deliveries must not duplicate orders, payments, ledger credits, receipts, or customer messages.

### Tenant isolation

Every business-owned resource belongs to exactly one business. The backend must derive the business from the authenticated token or verified channel identity. It must never trust a client-supplied `businessId` alone for owner endpoints.

## Health

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/health` | None | Process health check for local/dev and deployment probes |
| `GET` | `/api/v1/health` | None | Versioned health check |

Example:

```json
{
  "data": {
    "status": "ok",
    "service": "voxy-backend"
  },
  "error": null
}
```

## Auth

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/v1/auth/signup` | None | Create business owner account and business |
| `POST` | `/api/v1/auth/login` | None | Login and receive bearer token |
| `GET` | `/api/v1/auth/me` | Bearer | Current authenticated business profile |
| `POST` | `/api/v1/auth/forgot-password` | None | Start password reset |
| `POST` | `/api/v1/auth/reset-password` | None | Complete password reset with OTP/token |
| `POST` | `/api/v1/auth/verify-otp` | None | Verify OTP |
| `POST` | `/api/v1/auth/change-password` | Bearer | Change password |
| `POST` | `/api/v1/auth/logout` | Bearer | Logout/revoke session |
| `GET` | `/api/auth/google` | None | Optional Google OAuth start |
| `GET` | `/api/auth/google/callback` | None | Optional Google OAuth callback |

Signup request:

```json
{
  "email": "owner@example.com",
  "password": "SecurePassword123!",
  "name": "Voxy Gadgets Lagos",
  "slug": "voxy-gadgets-lagos"
}
```

Signup/login response:

```json
{
  "data": {
    "token": "<jwt>",
    "business": {
      "id": "b16a1d3d-b841-4cea-a183-259f111a3d27",
      "name": "Voxy Gadgets Lagos",
      "email": "owner@example.com",
      "slug": "voxy-gadgets-lagos"
    }
  },
  "error": null
}
```

Rules:

- Passwords are hashed server-side and never returned.
- Login errors must not reveal whether an email exists.
- Password reset tokens/OTPs expire and are single-use. OTPs are stored
  bcrypt-hashed, delivered by SMTP when configured, and never logged.
- Logout and password change/reset revoke outstanding tokens immediately
  (token-version check on every authenticated request).
- Production startup fails without `DATABASE_URL` and a `JWT_SECRET` of at
  least 32 characters.

## Businesses

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/api/v1/businesses/{id}` | Bearer owner | Owner view of business profile and AI configuration |
| `GET` | `/api/v1/businesses/by-slug/{slug}` | None | Public storefront profile |
| `PATCH` | `/api/v1/businesses/{id}` | Bearer owner | Update profile, hours, policies, delivery info, AI configuration |
| `POST` | `/api/v1/businesses/{id}/pause-orders` | Bearer owner | Pause new orders |
| `POST` | `/api/v1/businesses/{id}/resume-orders` | Bearer owner | Resume new orders |

Business fields include:

- `id`, `name`, `slug`, `email`, `logoUrl`, `description`, `category`
- `contactPhone`, `address`, `socialLinks`
- `hours`, `policies`, `deliveryInfo`, `supportedLanguages`
- `isVerified`, `isAcceptingOrders`
- `aiConfig`: employee name, persona, tone, greeting, fallback message, permitted actions, escalation triggers, rules
- `createdAt`, `updatedAt`

Public storefront responses must strip private fields.

## Catalog and inventory

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/api/v1/businesses/{businessId}/products` | Bearer owner | List products for dashboard |
| `GET` | `/api/v1/products?businessId={id}&isAvailable=true` | Public/owner | List products, optionally available only |
| `POST` | `/api/v1/products` | Bearer owner | Create product |
| `GET` | `/api/v1/products/{id}` | Public/owner | Get product details |
| `PATCH` | `/api/v1/products/{id}` | Bearer owner | Update product, price, availability, stock |
| `DELETE` | `/api/v1/products/{id}` | Bearer owner | Delete or archive product |
| `POST` | `/api/v1/upload` | Bearer owner | Upload product/business image |

Product fields:

```json
{
  "id": "uuid",
  "businessId": "uuid",
  "name": "Jollof Rice",
  "description": "Smoky party jollof",
  "priceKobo": 250000,
  "imageUrl": "https://example.com/jollof.jpg",
  "category": "Food",
  "isAvailable": true,
  "stockQuantity": 20,
  "lowStockThreshold": 5,
  "createdAt": "2026-12-26T00:00:00Z",
  "updatedAt": "2026-12-26T00:00:00Z"
}
```

Inventory rules:

- `isAvailable=false` means sold out/unavailable even if stock quantity exists.
- `stockQuantity` may be `null` for businesses that only use sold-out toggles.
- The agent must check current availability before confirming an order.
- Inventory policy (IFE-69): stock is decremented at reservation (hold) time
  inside a transaction that locks product rows, so concurrent orders cannot
  oversell. Release (cancel/expire) increments stock back exactly once;
  commit (order accepted/paid) keeps the decrement with no second decrement.
  Null `stockQuantity` means toggle-only availability, not quantity-limited.
  `isAvailable=false` blocks reservation even when stock exists.

## Customers

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/v1/customers` | Public/owner | Create or identify customer for a business |
| `GET` | `/api/v1/customers?page=1&limit=20` | Bearer owner | List customers |
| `GET` | `/api/v1/businesses/{businessId}/customers` | Bearer owner | List customers for business |
| `GET` | `/api/v1/customers/{customerId}` | Bearer owner | Customer details |
| `GET` | `/api/v1/customers/{customerId}/conversations` | Bearer owner | Customer conversation history |

Customer identity should be scoped per business and channel. The same phone number may be a customer of multiple businesses without leaking data between them.

## Conversations and chat

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/v1/conversations` | Public | Start customer conversation with a business |
| `GET` | `/api/v1/conversations` | Bearer owner | List conversations |
| `GET` | `/api/v1/businesses/{businessId}/conversations` | Bearer owner | Business inbox |
| `GET` | `/api/v1/conversations/{conversationId}` | Bearer owner/public token | Conversation details and messages |
| `POST` | `/api/v1/conversations/{conversationId}/messages` | Public/owner | Send customer or staff message |
| `POST` | `/api/v1/conversations/{conversationId}/typing` | Public/owner | Typing indicator state |
| `POST` | `/api/v1/conversations/{conversationId}/report` | Public/owner | Report conversation issue |
| `POST` | `/api/v1/conversations/escalate` | Public/system | Escalate to human handoff |

Message rules:

- Store sender type explicitly: `customer`, `agent`, `staff`, or `system`.
- The agent must only use approved catalog, prices, policies, hours, and delivery information.
- When unsure, the agent must ask a clarifying question or escalate.
- Human handoff must create an alert and mark the conversation for owner attention.

## Orders

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/v1/orders` | Public/owner | Create order from confirmed cart |
| `GET` | `/api/v1/orders` | Bearer owner | List orders |
| `GET` | `/api/v1/businesses/{businessId}/orders` | Bearer owner | Business orders |
| `GET` | `/api/v1/orders/{id}` | Bearer owner/public token | Order details |
| `PATCH` | `/api/v1/orders/{id}` | Bearer owner | Update order details before fulfilment |
| `PATCH` | `/api/v1/orders/{id}/status` | Bearer owner | Transition order status |
| `DELETE` | `/api/v1/orders/{id}` | Bearer owner | Cancel/delete draft order where allowed |

Create order request:

```json
{
  "businessId": "uuid",
  "customerId": "uuid",
  "conversationId": "uuid",
  "items": [
    {
      "productId": "uuid",
      "quantity": 2
    }
  ],
  "delivery": {
    "type": "delivery",
    "address": "14 Admiralty Way, Lekki, Lagos",
    "phone": "+2348012345678"
  },
  "notes": "Less spicy"
}
```

Rules:

- The server computes item prices, subtotal, delivery fee, and total. Client-sent totals are ignored or rejected.
- The server re-checks availability and stock at order creation.
- Customer confirmation is required before payment is requested.
- Order creation must be idempotent.

Recommended order statuses:

```text
draft
awaiting_vendor_accept
awaiting_payment
paid
preparing
ready
out_for_delivery
picked_up
completed
rejected
expired
cancelled
refund_pending
refunded
```

Invalid transitions return `409 CONFLICT`.

## Payments

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/v1/payments/initialize` | Public/owner | Initialize Bachs checkout for an order |
| `GET` | `/api/v1/payments/verify/{reference}` | Public/owner | Verify payment reference with Bachs |
| `POST` | `/api/v1/payments/webhook` | Bachs signature | Receive Bachs webhook events |
| `GET` | `/api/v1/payments/callback` | None | Bachs browser callback/redirect |
| `GET` | `/api/v1/payments?status=SUCCESS&page=1&limit=20` | Bearer owner | List payments |
| `GET` | `/api/v1/payments/{id}` | Bearer owner | Payment details |

Initialize payment request:

```json
{
  "orderId": "uuid",
  "email": "customer@example.com"
}
```

Initialize payment response:

```json
{
  "data": {
    "reference": "PAY_67a8600ae3c5ccddb9eea62e",
    "checkoutUrl": "https://checkout.bachs.io/...",
    "amountKobo": 500000,
    "currency": "NGN"
  },
  "error": null
}
```

Payment rules:

- The agent may request payment, but it must never claim payment succeeded.
- Only verified Bachs webhook/verify results may mark an order paid.
- Webhook signature validation uses `X-Bachs-Timestamp` and `X-Bachs-Signature` (HMAC-SHA256 over `timestamp + "." + rawBody` with `BACHS_WEBHOOK_SECRET`); reject stale timestamps and dedupe by event ID. Handle `checkout.completed`, `checkout.expired`, `collection.succeeded`, `collection.failed`, `collection.abandoned`, and `refund.paid`.
- Webhook handling is idempotent through stored payment events.
- The business is notified for fulfilment only after payment is confirmed, unless the business explicitly accepts unpaid orders.

Bachs webhook/callback URLs to configure in the Bachs dashboard:

```text
Webhook:  https://<backend-domain>/api/v1/payments/webhook
Callback: https://<backend-domain>/api/v1/payments/callback
```

## Wallet, ledger, and withdrawals

These endpoints exist in the previous backend contract. Keep them only if Voxy continues with a stored-balance wallet. The recommended V1 direction is Bachs subaccounts/split payments so Voxy does not hold vendor money unnecessarily; that decision must be confirmed before implementing wallet withdrawals.

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/api/v1/business/balance` | Bearer owner | Available and pending balances |
| `GET` | `/api/v1/business/ledger?type=CREDIT&page=1&limit=20` | Bearer owner | Immutable ledger entries |
| `POST` | `/api/v1/business/withdrawals` | Bearer owner | Request withdrawal |
| `GET` | `/api/v1/business/withdrawals?status=SUCCESS&page=1&limit=20` | Bearer owner | List withdrawals |
| `GET` | `/api/v1/business/withdrawals/{id}` | Bearer owner | Withdrawal details |

Wallet rules if implemented:

- Ledger entries are immutable.
- Available and pending balances are derived or transactionally maintained.
- Withdrawals are idempotent.
- Reversals create compensating ledger entries; they do not edit history.

## Receipts

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/api/v1/receipts/{id}` | Bearer owner/public token | Receipt by ID |
| `GET` | `/api/v1/receipts/order/{orderId}` | Bearer owner/public token | Receipt by order |
| `GET` | `/api/v1/receipts/payment/{paymentId}` | Bearer owner | Receipt by payment |

Receipts store a snapshot of items, totals, business, customer, payment date, amount, and currency at payment time.

## Operations dashboard

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/api/v1/business/dashboard` | Bearer owner | Dashboard summary metrics |
| `GET` | `/api/v1/business/agent-activity?action=PAYMENT_REQUEST&page=1&limit=20` | Bearer owner | Agent activity log |
| `GET` | `/api/v1/business/audit-logs?page=1&limit=20` | Bearer owner | Audit log |
| `GET` | `/api/v1/business/alerts?unreadOnly=true` | Bearer owner | Alerts and notifications |
| `PATCH` | `/api/v1/business/alerts/{id}` | Bearer owner | Mark alert read/unread |

Dashboard metrics should be derived from orders, payments, conversations, customers, and agent activity. Do not expose another business's metrics.

## Channels and webhooks

### Web chat

The public web storefront uses the businesses, products, conversations, orders, and payments endpoints above.

### WhatsApp

Target V1 channel. Provider/BSP choice is still an open decision.

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/api/v1/webhooks/whatsapp` | Provider verify token | Webhook verification challenge |
| `POST` | `/api/v1/webhooks/whatsapp` | Provider signature | Inbound WhatsApp messages/status events |

Rules:

- Verify provider signatures where supported.
- Deduplicate inbound messages by provider message ID.
- Map inbound sender to a business-scoped customer.
- Send payment links in-chat.
- Notify the business only after confirmed payment or human escalation.

### Telegram

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/v1/webhooks/telegram` | Telegram secret token | Inbound Telegram updates |

Telegram follows the same conversation, order, and payment rules as WhatsApp.

### Voice

Voice notes may come before full voice calls. Full voice calling is not V1 unless explicitly re-scoped.

## Agent tool contract

The LLM is not the source of truth. It translates customer messages into structured tool calls. Go validates every tool call, computes totals, checks inventory, controls order state, and owns payment truth.

Planned internal tools:

| Tool | Purpose |
| --- | --- |
| `get_menu` | Fetch available catalog for the business |
| `check_availability` | Check product availability/stock |
| `get_product_details` | Fetch one product's approved details |
| `update_cart` | Add/remove/change cart items |
| `quote_delivery` | Quote delivery fee and timing |
| `create_order` | Create confirmed order |
| `request_payment` | Initialize payment link for an order |
| `get_order_status` | Fetch current order status |
| `escalate_to_human` | Hand off to business staff |

Agent safety rules:

- Never invent products, prices, discounts, delivery promises, or policies.
- Confirm the full order and total before payment.
- Never claim payment succeeded without backend payment confirmation.
- Escalate refunds, complaints, anger, ambiguity, or requests for a human.

## End-to-end paid order flow

1. Customer messages the business on WhatsApp, Telegram, or web.
2. Backend identifies business and customer, then loads conversation state.
3. Agent reads catalog/availability through tools.
4. Customer builds cart; backend validates items and quantities.
5. Backend quotes delivery and total in kobo.
6. Customer confirms order.
7. Backend creates order idempotently.
8. Backend initializes Bachs payment and sends payment link.
9. Bachs webhook/verify confirms payment idempotently.
10. Backend marks order paid, creates receipt, records payment event/ledger or split settlement.
11. Backend notifies business to fulfil.
12. Business updates order status until completed.

## Environment variables

Backend `.env` should contain names like these. Never commit real secret values.

```env
DATABASE_URL=
JWT_SECRET=
BACHS_SECRET_KEY=
BACHS_BASE_URL=https://api.bachs.io
BACHS_WEBHOOK_SECRET=
FRONTEND_URL=http://localhost:3000
WHATSAPP_PROVIDER=
WHATSAPP_ACCESS_TOKEN=
WHATSAPP_VERIFY_TOKEN=
TELEGRAM_BOT_TOKEN=
TELEGRAM_WEBHOOK_SECRET=
```

## Open decisions affecting this contract

- Stored-balance wallet versus Bachs connected accounts/settlement only.
- WhatsApp provider/BSP, markup, and coexistence on the vendor's existing number.
- Who bears Bachs fees in the pilot offer.
- Whether staff accounts/roles are required in V1 or owner-only first.
- Which languages pass evaluation before being advertised.
- Refund policy when a vendor cannot fulfil a paid order.

## Legacy backend coverage

The previous Next.js backend had 55 API route files. The endpoint tables above cover the core V1 contract. The remaining legacy routes are accounted for here so nothing is silently lost during implementation.

| Legacy route | Go contract decision |
| --- | --- |
| `POST /api/assistant/chat` | Replace with conversation message flow plus agent tools; do not expose a separate unscoped assistant endpoint |
| `POST /api/assistant/tts` | Voice phase; text-to-speech for agent replies |
| `GET /api/auth/google` | Optional Google OAuth start |
| `GET /api/auth/google/callback` | Optional Google OAuth callback |
| `GET /api/notifications` | Covered by alerts/notifications module; expose as `GET /api/v1/business/alerts` for owners |
| `POST /api/v1/auth/change-password` | Add to auth module |
| `POST /api/v1/auth/logout` | Add to auth module; revoke/expire session or token where supported |
| `POST /api/v1/auth/verify-otp` | Add to auth module for OTP verification |
| `POST /api/v1/conversations/{id}/escalate` | Preferred escalate path; keep `/api/v1/conversations/escalate` only if frontend compatibility requires it |
| `PATCH /api/v1/products/{id}/availability` | Add to catalog module for sold-out/availability toggle |
| `POST /api/v1/voice/chat` | Voice phase |
| `POST /api/v1/voice/sessions` | Voice phase; create voice session |
| `GET /api/v1/voice/sessions/{id}` | Voice phase; get voice session |

Additional former-backend areas that are internal modules rather than public endpoints are covered in [`../backend/README.md`](../backend/README.md): agent reasoning/tools/grounding, admin engine, anomaly detection, audit, credit guard, system health, sentiment/language detection, typing state, email, Cloudinary uploads, Supabase integration, and observability.

Live database note: Neon also contains subscription and Voxy points data (`SubscriptionPayment`, `VoxyPointTransaction`, business subscription fields, and extra payment fields). Billing implementation must account for those tables before replacing the old backend in production.

## Related documents

- Backend module plan: [`../backend/README.md`](../backend/README.md)
