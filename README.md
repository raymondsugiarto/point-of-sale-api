# point-of-sale-api

Go API of **BrewFlow — the operating system for coffee businesses** (Fiber v3 · GORM · Postgres · slog · Cobra).
Built on `go-fiber-baseline` ([`docs/go-fiber-standards.md`](docs/go-fiber-standards.md)); every table and query follows
[`docs/database-standards.md`](docs/database-standards.md). Product scope: [`../docs/PRD.md`](../docs/PRD.md).

## Phase 0 — modules (`internal/module/…`)

| Module | Routes (`/api/v1`) |
| --- | --- |
| `auth` | `POST /auth/login` (Admin Console, bound to the request's domain) · `POST /auth/platform/login` · `GET /auth/me` · `POST /auth/password` |
| `organization` | `GET/POST /organizations` (`?view=summary` = monitoring numbers) · `GET/PATCH /organizations/:id` · public `GET /branding` |
| `user` | `GET/POST /organizations/:organization_id/users` · `PATCH/DELETE …/users/:id` (staff users) |
| `access` | `/permissions` · `/roles` (+ `PUT /roles/:id/permissions`) · `GET /users` · `PUT /users/:id/roles` |
| `activitylog` | `GET /activity-logs` (`?view=users`) |
| `itemcategory` | `GET/POST /item-categories` · `GET/PATCH/DELETE /item-categories/:id` (409 while items use it) |
| `stocksession` | `GET/POST /stock-sessions` · `GET/PATCH /stock-sessions/:id` · `POST /stock-sessions/:id/close` — Start / Close Shift. Carried items only (`out_qty`, `return_qty`, price/cost/commission snapshots); a driver has one open session and sees only their own, `stock_session.manage_all` (ADMIN) sees all Close Shift also takes `reported_amount` (the sales money the driver holds); sessions return `total_sales_amount` (derived from COMPLETED orders), `reported_amount` and `amount_variance` (reported − sales) |
| `order` | `GET/POST /orders` · `GET /orders/:id` — walk-in sale keyed in by the driver into an open stock session (COMPLETED, paid CASH/QRIS at once). Lines snapshot price/cost/commission; code `ORD-YYYYMMDD-NNNN` per organization; a driver sees and records only their own, `order.manage_all` (ADMIN) sees all |
| points earning | `item.points_earned` (set per item via `POST/PATCH /items`, shown on the Admin Console page *Poin item*): the points one unit earns a registered customer. An order line snapshots `points` and the order `total_points`. `POST /orders/:id/pickup` (`order.pickup`, a driver only for their own orders) hands a PENDING customer order over: it becomes COMPLETED in the driver's open stock session, is paid (`payment_method`), counts as sold, and `total_points` are credited to `customer.points_balance` with a `point_mutation` (EARN) in the same transaction. Walk-in sales keep the snapshot but earn nobody points yet (no customer is attached to them) |
| `reward` | `GET/POST /rewards` · `GET/PATCH/DELETE /rewards/:id` · `GET /redemptions` (Admin Console: `reward.read` / `reward.manage` / `redemption.read`) and, for a customer session, `GET /customer/rewards` · `POST /customer/rewards/:id/redeem` · `GET /customer/redemptions`. A reward costs `points_cost` points and may hand over a free item (`item_id` + `item_qty`); `stock` null = unlimited (PATCH `-1` makes it unlimited again). Redeeming runs in one transaction under the organization lock: it checks active, stock and balance, lowers stock and `customer.points_balance`, writes a `point_mutation` (REDEEM, negative) and a `reward_redemption` with a code `RDM-YYYYMMDD-NNNN` the customer shows the driver. Earning points is not built yet, so balances stay 0 until it is |
| `driver` | `GET/POST /drivers` · `GET/PATCH/DELETE /drivers/:id` · `PUT /drivers/:id/password` · `POST /drivers/:id/qr` — driver master: account (user + phone/email login + DRIVER role) with a `driver` profile (display name, active flag, unguessable `qr_token` for `/d/<qr_token>`). `id` is the user id, the key used by stock sessions, orders and payroll. Deactivating also blocks sign-in; delete is soft and refused (409) while a session is open. Read: `user.read` / `user.manage` / `stock_session.manage_all` / `payroll.*`; write: `user.manage`; QR: `driver_qr.manage` |
| `customer` | `POST /customer/sign-up` · `POST /customer/sign-in` · `GET /customer/drivers/:token` (public; organization from the request domain) · `GET /customer/me` · `GET /customer/items` · `POST/GET /customer/orders` (customer session, actor `CUSTOMER`; staff tokens are refused). A customer is a user without credential or role plus a `customer` profile; the phone number is the only credential (no code yet). An order names the driver by the scanned `qr_token`, is source `CUSTOMER`, status `PENDING`, paid at pickup, not counted as sold until picked up. Items show price and active variants only, never cost or commission |
| `payroll` | `GET/POST/PATCH/DELETE /salary-components` · `GET/POST /payrolls` · `GET /payrolls?view=preview` · `GET/PATCH /payrolls/:id` — driver pay derived from closed sessions: commission (order line snapshots) + meal allowance + highest reached bonus tier. A saved run freezes the figures, a session is paid once, `paid_amount` / `remaining_amount` track what was handed over. ADMIN only (`payroll.read` / `payroll.manage`) |
| `variant` | `GET/POST /variants` · `GET/PATCH/DELETE /variants/:id` — master list of flavours (strawberry, caramel, …), shared by any number of items; name unique per organization, deletion refused (409) while an item offers it. An item picks its variants with `variants: [{variant_id, extra_price}]` on `POST/PATCH /items` (table `item_variant`, an item has n variants); `extra_price` is whole rupiah added to the item's price per unit for that variant (0 = none, set per item, not on the shared variant); stock is still carried per item. An order line names the variant sold (`variant_id`, required when the item has active variants) and snapshots its name; the line's unit `price` (and subtotal) includes the variant's `extra_price`. `item.read` / `item.manage` |
| `item` | `GET/POST /items` (`search`, `category_id`, `is_active`) · `GET/PATCH/DELETE /items/:id` — price, cost, driver commission, variants one level deep; changes are audit-logged in the same transaction |

Shared: `apperror`, `response` (envelope), `pagination`, `validator`, `authn` (JWT + staff guard), `password`, `database`, `logger`.
Phase 1 so far: item + category, stock session, order (+ payment), payroll (commission / meal / bonus). Stock sessions now return `sold_qty` per item (derived from orders) and the close-shift variance. Admin UI: stock sessions, items, payroll (`/admin/payroll`). Next: driver profile and QR, cash and accounting parity. Later: customer, driver location, point, reward (PRD phases 2–4).

## Run

```bash
cp .env.example .env                 # set DATABASE_MAIN_PASSWORD and SERVER_JWT_SECRETKEY
make migrate-up                      # or leave database.main.autoMigrate=true: serve migrates at startup
go run ./cmd/server seed access      # permission catalogue + ROOT + role grants (idempotent)
go run ./cmd/server seed user --password '…'          # first platform ADMIN
go run ./cmd/server seed organization             # Brewstory on localhost:3060 (--name, --domain, --timezone); run after seed access
# SQL alternative for a dev platform admin (admin / admin): db/seeds/default_platform_admin.sql
make run                             # http://localhost:3061
```

Create an organization (`POST /organizations`), then its first user (`POST /organizations/:id/users`, default role ADMIN).

## Checks

```bash
go build ./... && go vet ./... && make test   # -race; includes db/standards_test.go and internal/standards
make lint
```

`down.sql` files are written by the project owner (database-standards §4.2); the three `up.sql` files here have none yet.
