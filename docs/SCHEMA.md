# Voxy Database Schema

Voxy uses **PostgreSQL on Neon** with the Golang backend owning all writes. The Next.js frontend must not query the database directly.

Money is stored in integer kobo. IDs are UUIDs. Timestamps are UTC. Every business-owned row carries `businessId` for tenant isolation.

## Current live tables found on Neon

`Business`, `Product`, `Customer`, `Conversation`, `Order`, `OrderItem`, `Payment`, `PaymentEvent`, `BusinessWallet`, `LedgerTransaction`, `Withdrawal`, `Receipt`, `AgentActivity`, `AuditLog`, `Alert`, `OtpToken`, `SubscriptionPayment`, `VoxyPointTransaction`.

The Go baseline migration must start from this live schema, including extra Business subscription/points columns and extra Payment columns. Do not run the old Prisma init migration.

## V1 core schema

### Identity and business
- `users`: id, name, email, passwordHash, role, createdAt, updatedAt
- `businesses`: id, ownerId, name, slug, category, description, phone, email, address, openingHours, deliveryInfo, policies, isOpen, ordersPaused, subscriptionPlan, subscriptionStatus, subscriptionExpiresAt, voxyPoints, createdAt, updatedAt
- `business_ai_configs`: businessId, employeeName, greeting, tone, fallbackMessage, escalationTriggers, rules, languages, voiceEnabled, voiceLanguages, createdAt, updatedAt
- `otp_tokens`: id, userId/email/phone, codeHash, purpose, expiresAt, usedAt, createdAt

### Catalog and inventory
- `products`: id, businessId, name, description, priceKobo, discountKobo, imageUrl, category, tags, isAvailable, stockQuantity, lowStockThreshold, voxyNote, createdAt, updatedAt
- `inventory_reservations`: id, businessId, productId, orderId, quantity, status, expiresAt, createdAt

### Customers and conversations
- `customers`: id, businessId, name, phone, email, channel, channelUserId, notes, createdAt, updatedAt
- `conversations`: id, businessId, customerId, channel, status, assignedTo, handoffReason, lastMessageAt, createdAt, updatedAt
- `messages`: id, conversationId, senderType (`customer|ai|staff|system`), content, intent, metadata, createdAt

### Orders, Bachs payments, receipts
- `orders`: id, businessId, customerId, conversationId, status, subtotalKobo, deliveryFeeKobo, totalKobo, fulfilmentType, deliveryAddress, customerNote, idempotencyKey, createdAt, updatedAt
- `order_items`: id, orderId, productId, nameSnapshot, priceKobo, quantity, totalKobo
- `payments`: id, businessId, orderId, provider (`bachs`), providerReference, checkoutUrl, amountKobo, currency, status, purpose, rawVerifyResponse, paidAt, createdAt, updatedAt
- `payment_events`: id, paymentId, provider, providerEventId, eventType, payload, processedAt, createdAt
- `receipts`: id, businessId, orderId, paymentId, receiptNumber, snapshot, createdAt

### Wallet, billing, points
- `business_wallets`: id, businessId, availableKobo, pendingKobo, currency, updatedAt
- `ledger_transactions`: id, businessId, walletId, type, amountKobo, balanceAfterKobo, reference, metadata, createdAt
- `withdrawals`: id, businessId, amountKobo, bankCode, accountNumberMasked, accountName, status, providerReference, createdAt, updatedAt
- `subscription_payments`: id, businessId, paymentId, plan, amountKobo, currency, periodStart, periodEnd, status, createdAt
- `voxy_point_transactions`: id, businessId, paymentId, points, amountKobo, type, reference, description, metadata, createdAt

### Voice calls
- `voice_sessions`: id, businessId, customerId, conversationId, language (`en|ig|yo`), status, provider, providerSessionId, startedAt, endedAt, durationSeconds, outcome, createdAt
- `voice_transcripts`: id, voiceSessionId, speaker, language, text, confidence, startedAtMs, endedAtMs, createdAt
- `voice_recordings`: id, voiceSessionId, storageUrl, consentStatus, retentionUntil, createdAt

### Operations
- `agent_activities`: id, businessId, conversationId, action, input, output, latencyMs, createdAt
- `audit_logs`: id, businessId, actorType, actorId, action, entityType, entityId, metadata, createdAt
- `alerts`: id, businessId, type, severity, title, body, isRead, createdAt

## Rules

- Server computes totals; never trust client totals.
- Bachs webhook is the payment truth; checkout redirect is not proof of payment.
- Payment events are idempotent by provider event ID/reference.
- Orders cannot oversell available stock.
- Agent tools can request payment but cannot mark payment successful.
- Igbo/Yoruba voice sessions store language, transcript confidence, outcome, and handoff reason.
