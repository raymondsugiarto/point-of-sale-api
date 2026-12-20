# Payroll rules API (rider commission rules)

Base `/api/v1`, envelope `{ "data": ... }`, snake_case. Reads need `payroll.read` or `payroll.manage`;
writes need `payroll.manage`. All data is scoped to the caller's organization. Migration: `000015_add_payroll_rules`.

## Rule model (how the rider rules map)

| Rule | Component |
|---|---|
| Target harian 68 cup | `payroll-settings.daily_target` (one shared value) |
| Uang makan Rp 15.000 (min 1 cup + 8 jam) | `MEAL_ALLOWANCE` amount 15000, `min_cups` 1, `min_hours` 8 |
| Bonus kehadiran Rp 35.000 (min 28 cup + 8 jam) | `ATTENDANCE_BONUS` amount 35000, `min_cups` 28, `min_hours` 8 |
| Bonus target Rp 20.000 (capai target harian) | `BONUS_TARGET` amount 20000, `minimum_target` **0** (= daily target) |
| Komisi mulai cup ke-29 (Rp 1.000–1.200) | rate = `commission` of the item, or of the item's variant when the variant sets one; first paid cup = `payroll-settings.commission_start_cup` (29). No salary component. |
| Bonus lembur Rp 10.000 / 2 jam | `OVERTIME_BONUS` amount 10000 (per block), `min_cups` 23 (cups sold during overtime) |

Defaults (until `PUT /payroll-settings`): `daily_target` 68, `commission_start_cup` 29, `overtime_after_hours` 8, `overtime_block_hours` 2.

Calculation per closed session (`worked` = `closed_at - opened_at`):
- **Commission:** every sold cup has a rate snapshotted on its order line at sale time: the variant's
  `commission` when the item's variant sets one, else the item's `commission`. Cups are numbered 1, 2, 3…
  across the session's COMPLETED order lines in sale order (`ordered_at`, then line creation); a cup earns its
  line's rate only when its number is `>= commission_start_cup`. A line straddling the threshold is split
  (e.g. start 29, a line covering cups 25–32 pays 4 cups). Changing a rate affects only later sales.
- **MEAL_ALLOWANCE / ATTENDANCE_BONUS:** paid when `sold_qty >= min_cups` and `worked >= min_hours`. Both 0 = always paid (old rules).
- **BONUS_TARGET:** highest reached tier only; `minimum_target` 0 means `daily_target`.
- **OVERTIME_BONUS:** overtime starts `overtime_after_hours` after the session opened. Paid
  `amount x floor(overtime_minutes / (overtime_block_hours x 60))` only when `sold_qty >= daily_target`
  and cups from orders placed at/after overtime start (`ordered_at`) `>= min_cups`. Only full blocks count.
- Only COMPLETED orders count; one cup = one unit of `order_item.qty`.

## Salary components

`GET /salary-components` (paged) / `POST` / `PATCH /salary-components/:id` / `DELETE /salary-components/:id`

`POST` body:
```json
{ "component_type": "ATTENDANCE_BONUS", "minimum_target": 0, "min_cups": 28, "min_hours": 8, "amount": 35000 }
```
`component_type`: `MEAL_ALLOWANCE | BONUS_TARGET | ATTENDANCE_BONUS | OVERTIME_BONUS`.
`min_cups` 0..100000, `min_hours` 0..24 (default 0 if omitted), `amount` is whole rupiah.

Allowed fields per type (else `422` validation on that field):

| Type | `minimum_target` | `min_cups` | `min_hours` |
|---|---|---|---|
| MEAL_ALLOWANCE, ATTENDANCE_BONUS | must be 0 | optional | optional |
| BONUS_TARGET | 0 (= daily target) or >= 1 | must be 0 | must be 0 |
| OVERTIME_BONUS | must be 0 | cups sold in overtime | must be 0 |

One rule per type + `minimum_target` (else `409`). `PATCH` takes any of `minimum_target`, `min_cups`, `min_hours`, `amount`.

Response (`data`):
```json
{ "id": "…", "component_type": "ATTENDANCE_BONUS", "minimum_target": 0, "min_cups": 28, "min_hours": 8,
  "amount": 35000, "created_at": "…", "updated_at": "…" }
```

## Payroll settings

`GET /payroll-settings` and `PUT /payroll-settings` (full replace, all four required):
```json
{ "daily_target": 68, "commission_start_cup": 29, "overtime_after_hours": 8, "overtime_block_hours": 2 }
```
Response adds `"is_default": true` while nothing has been saved. Ranges: target and start cup 1..100000, hours 1..24.

## Payroll preview / run

`GET /payrolls?view=preview&driver_id=…&date_from=2026-11-01&date_to=2026-11-30`, `POST /payrolls`, `GET /payrolls/:id`
(request bodies unchanged). New fields, additive:

Totals (`PayrollOutput` and preview): `total_attendance_bonus`, `total_overtime_bonus` (next to `total_meal_allowance`, `total_bonus_target`).
Per session (`sessions[]`): `attendance_bonus`, `overtime_bonus`, `worked_minutes`, `overtime_qty`. `total` includes everything.

Example session (rider with 70 cups, 12 h, 25 cups in overtime, rules above):
```json
{ "stock_session_id": "…", "session_date": "2026-11-01", "sold_qty": 70, "commission": 42000,
  "meal_allowance": 15000, "bonus_target": 20000, "attendance_bonus": 35000, "overtime_bonus": 20000,
  "worked_minutes": 720, "overtime_qty": 25, "total": 132000 }
```
(commission = cups 29..70 = 42 cups x 1.000 = 42.000; overtime = 2 blocks x 10.000.)

Saved runs created before this change read the new fields as 0.

## Item and variant commission (set where the rate lives)

`POST/PATCH /items` already take `commission` (rupiah per cup, whole rupiah, >= 0). New: each entry of
`variants` takes an optional `commission`:
```json
{ "variants": [ { "variant_id": "…", "extra_price": 3000, "commission": 1200 },
                { "variant_id": "…", "extra_price": 0 } ] }
```
`commission: null` or omitted = the variant uses the item's `commission`. `GET /items` returns
`variants[].commission` (number or `null`). `PATCH` with `variants` replaces the list, so send the
current `commission` of kept variants (omitting it resets it to the item's).

## Removed
`COMMISSION_TIER` no longer exists (the earlier draft of this document); creating it returns `422`.
