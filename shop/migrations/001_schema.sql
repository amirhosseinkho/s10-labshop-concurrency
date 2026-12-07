-- LabShop schema.

CREATE TABLE products (
    id      bigserial PRIMARY KEY,
    name    text   NOT NULL,
    price   bigint NOT NULL,             -- rials
    stock   int    NOT NULL,
    version int    NOT NULL DEFAULT 1    -- bumped on every price change
);

CREATE TABLE orders (
    id          bigserial PRIMARY KEY,
    product_id  bigint NOT NULL REFERENCES products (id),
    qty         int    NOT NULL,
    customer_id bigint NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE gift_cards (
    code           text PRIMARY KEY,
    initial_amount bigint NOT NULL
);

-- The balance of a card is initial_amount minus the sum of its redemptions.
CREATE TABLE gift_card_redemptions (
    id          bigserial PRIMARY KEY,
    code        text   NOT NULL REFERENCES gift_cards (code),
    amount      bigint NOT NULL,
    redeemed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE coupons (
    code    text PRIMARY KEY,
    percent int  NOT NULL
);

-- Each customer may use a coupon once.
CREATE TABLE coupon_uses (
    id          bigserial PRIMARY KEY,
    code        text   NOT NULL REFERENCES coupons (code),
    customer_id bigint NOT NULL,
    used_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE customers (
    id     bigserial PRIMARY KEY,
    name   text   NOT NULL,
    points bigint NOT NULL DEFAULT 0    -- loyalty points
);

CREATE TABLE point_transfers (
    id         bigserial PRIMARY KEY,
    from_id    bigint NOT NULL REFERENCES customers (id),
    to_id      bigint NOT NULL REFERENCES customers (id),
    points     bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Shipping labels to print. Both shop instances run a label printer.
CREATE TABLE label_jobs (
    id         bigserial PRIMARY KEY,
    batch      text NOT NULL,
    status     text NOT NULL DEFAULT 'PENDING',   -- PENDING, PRINTING, DONE
    picked_by  text,
    created_at timestamptz NOT NULL DEFAULT now(),
    done_at    timestamptz
);

-- One row per label that came out of a printer.
CREATE TABLE labels (
    id         bigserial PRIMARY KEY,
    job_id     bigint NOT NULL REFERENCES label_jobs (id),
    printed_by text   NOT NULL,
    printed_at timestamptz NOT NULL DEFAULT now()
);

-- A customer may hold at most three ACTIVE pickup slots.
CREATE TABLE pickups (
    id          bigserial PRIMARY KEY,
    customer_id bigint NOT NULL REFERENCES customers (id),
    slot        text   NOT NULL,
    status      text   NOT NULL DEFAULT 'ACTIVE',
    created_at  timestamptz NOT NULL DEFAULT now()
);
