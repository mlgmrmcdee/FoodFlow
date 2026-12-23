CREATE TABLE roles (code text PRIMARY KEY);
INSERT INTO roles VALUES ('admin'),('cashier'),('cook'),('waiter');
CREATE TABLE users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 login text NOT NULL UNIQUE CHECK (login = lower(login) AND length(login)>0),
 password_hash text NOT NULL, role_code text NOT NULL REFERENCES roles(code),
 active boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sessions (
 token_hash bytea PRIMARY KEY CHECK(octet_length(token_hash)=32),
 user_id bigint REFERENCES users(id), created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL, revoked_at timestamptz,
 CHECK(expires_at>created_at)
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);
CREATE TABLE categories (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name text NOT NULL UNIQUE,
 active boolean NOT NULL DEFAULT true, sort_order integer NOT NULL DEFAULT 0
);
CREATE TABLE products (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, category_id bigint NOT NULL REFERENCES categories(id),
 name text NOT NULL, description text NOT NULL DEFAULT '', price_minor bigint NOT NULL CHECK(price_minor BETWEEN 0 AND 100000000),
 active boolean NOT NULL DEFAULT true, UNIQUE(category_id,name)
);
CREATE TABLE dining_tables (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, label text NOT NULL UNIQUE,
 qr_token_hash bytea UNIQUE CHECK(octet_length(qr_token_hash)=32), active boolean NOT NULL DEFAULT true
);
CREATE TABLE orders (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 table_id bigint REFERENCES dining_tables(id), created_by bigint REFERENCES users(id),
 guest_token_hash bytea CHECK(octet_length(guest_token_hash)=32),
 idempotency_key uuid NOT NULL UNIQUE, request_hash bytea NOT NULL CHECK(octet_length(request_hash)=32),
 status text NOT NULL DEFAULT 'new' CHECK(status IN ('new','accepted','preparing','ready','completed','cancelled')),
 payment_status text NOT NULL DEFAULT 'unpaid' CHECK(payment_status IN ('unpaid','paid','refunded')),
 total_minor bigint NOT NULL CHECK(total_minor>=0), version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK(created_by IS NOT NULL OR guest_token_hash IS NOT NULL)
);
CREATE INDEX orders_queue_idx ON orders(status,created_at);
CREATE INDEX orders_guest_idx ON orders(guest_token_hash);
CREATE TABLE order_items (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id),
 product_id bigint NOT NULL REFERENCES products(id), product_name text NOT NULL,
 unit_price_minor bigint NOT NULL CHECK(unit_price_minor BETWEEN 0 AND 100000000),
 quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 100),
 line_total_minor bigint GENERATED ALWAYS AS (unit_price_minor * quantity) STORED
);
CREATE INDEX order_items_order_idx ON order_items(order_id);
CREATE TABLE order_status_history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id),
 old_status text, new_status text NOT NULL, actor_id bigint REFERENCES users(id), created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(old_status IN ('new','accepted','preparing','ready','completed','cancelled')),
 CHECK(new_status IN ('new','accepted','preparing','ready','completed','cancelled'))
);
CREATE INDEX order_history_idx ON order_status_history(order_id,id);
CREATE TABLE payments (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id),
 amount_minor bigint NOT NULL CHECK(amount_minor>0), kind text NOT NULL CHECK(kind IN ('payment','refund')),
 method text NOT NULL CHECK(method IN ('cash','card')), actor_id bigint NOT NULL REFERENCES users(id),
 idempotency_key uuid NOT NULL UNIQUE, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payments_order_idx ON payments(order_id);
CREATE TABLE settings (key text PRIMARY KEY, value jsonb NOT NULL);
CREATE TABLE audit_log (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, actor_id bigint REFERENCES users(id),
 action text NOT NULL, object_type text NOT NULL, object_id text, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_created_idx ON audit_log(created_at);
