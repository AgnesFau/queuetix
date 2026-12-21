\set ON_ERROR_STOP 1
\pset format unaligned
\pset tuples_only on
\pset fieldsep '|'
\pset footer off

CREATE TEMP TABLE scope AS
SELECT id, slug FROM events
WHERE status = 'PUBLISHED' AND (:'event' = '' OR slug = :'event' OR id::text = :'event');

SELECT 'INFO', 'scope', count(*) || ' published events: ' || coalesce(string_agg(slug, ', ' ORDER BY slug), '-') FROM scope;

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'oversell',
       count(*) || ' categories sold more than their quota' || coalesce(': ' || string_agg(c.name || ' ' || c.sold || '/' || c.quota, ', '), '')
FROM ticket_categories c JOIN scope s ON s.id = c.event_id
WHERE c.sold > c.quota;

WITH issued AS (
  SELECT t.category_id, count(*) AS n FROM tickets t GROUP BY t.category_id
)
SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'sold-equals-tickets',
       count(*) || ' categories where sold differs from the tickets issued' || coalesce(': ' || string_agg(c.name || ' sold ' || c.sold || ' tickets ' || coalesce(i.n, 0), ', '), '')
FROM ticket_categories c JOIN scope s ON s.id = c.event_id
LEFT JOIN issued i ON i.category_id = c.id
WHERE c.sold <> coalesce(i.n, 0);

WITH per_order AS (
  SELECT o.id,
         (SELECT coalesce(sum(quantity), 0) FROM order_items WHERE order_id = o.id) AS bought,
         (SELECT count(*) FROM tickets WHERE order_id = o.id) AS issued
  FROM orders o JOIN scope s ON s.id = o.event_id
  WHERE o.status = 'PAID'
)
SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'paid-orders-tickets',
       count(*) || ' paid orders without exactly one ticket per seat' || coalesce(' (' || sum(issued - bought) FILTER (WHERE issued > bought) || ' extra)', '')
FROM per_order WHERE bought <> issued;

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'tickets-only-for-paid',
       count(*) || ' tickets belong to an order that is not PAID'
FROM tickets t JOIN orders o ON o.id = t.order_id JOIN scope s ON s.id = o.event_id
WHERE o.status <> 'PAID';

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'duplicate-ticket-codes',
       count(*) || ' ticket codes used more than once'
FROM (SELECT code FROM tickets GROUP BY code HAVING count(*) > 1) d;

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'one-pending-order',
       count(*) || ' users with more than one PENDING order for an event'
FROM (
  SELECT o.user_id, o.event_id FROM orders o JOIN scope s ON s.id = o.event_id
  WHERE o.status = 'PENDING' GROUP BY o.user_id, o.event_id HAVING count(*) > 1
) d;

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'ticket-limit',
       count(*) || ' users holding or owning more than 4 tickets for an event'
FROM (
  SELECT o.user_id, o.event_id FROM orders o JOIN scope s ON s.id = o.event_id
  JOIN order_items i ON i.order_id = o.id
  WHERE o.status IN ('PENDING', 'PAID') GROUP BY o.user_id, o.event_id HAVING sum(i.quantity) > 4
) d;

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'duplicate-orders',
       count(*) || ' orders share a user and idempotency key'
FROM (
  SELECT user_id, idempotency_key FROM orders GROUP BY user_id, idempotency_key HAVING count(*) > 1
) d;

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'paid-orders-have-payment',
       count(*) || ' paid orders with a price but no payment notification'
FROM orders o JOIN scope s ON s.id = o.event_id
WHERE o.status = 'PAID' AND o.total_amount > 0
  AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.order_id = o.id);

SELECT CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END, 'expired-holds-released',
       count(*) || ' PENDING orders more than 1 minute past their deadline'
FROM orders o JOIN scope s ON s.id = o.event_id
WHERE o.status = 'PENDING' AND o.expires_at < now() - interval '1 minute';

SELECT 'INFO', 'orders', coalesce(string_agg(status || ' ' || n, ', ' ORDER BY status), 'none')
FROM (SELECT o.status, count(*) AS n FROM orders o JOIN scope s ON s.id = o.event_id GROUP BY o.status) d;

SELECT 'STOCK', c.event_id, c.id, s.slug || ' / ' || c.name,
       c.quota - c.sold - coalesce((
         SELECT sum(i.quantity) FROM order_items i JOIN orders o ON o.id = i.order_id
         WHERE i.category_id = c.id AND o.status = 'PENDING'
       ), 0)
FROM ticket_categories c JOIN scope s ON s.id = c.event_id
ORDER BY s.slug, c.name;
