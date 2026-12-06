package generator_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testDDL exercises core PostgreSQL data types and relations.
const testDDL = `
CREATE DATABASE test_db;

CREATE TYPE user_status AS ENUM ('active', 'inactive');

CREATE TABLE users (
	id BIGSERIAL PRIMARY KEY,
	status user_status NOT NULL,
	email VARCHAR(255) NOT NULL UNIQUE,
	preferences JSONB
);

CREATE TABLE profiles (
	user_id BIGINT UNIQUE REFERENCES users(id),
	bio TEXT,
	location POINT
);

CREATE TABLE posts (
	id SERIAL PRIMARY KEY,
	author_id BIGINT NOT NULL REFERENCES users(id),
	title VARCHAR(255) NOT NULL
);

CREATE TABLE groups (
	id UUID PRIMARY KEY,
	name VARCHAR(255) NOT NULL
);

CREATE TABLE user_groups (
	user_id BIGINT REFERENCES users(id),
	group_id UUID REFERENCES groups(id),
	PRIMARY KEY (user_id, group_id)
);

CREATE TABLE devices (
	id UUID PRIMARY KEY,
	ip_address INET NOT NULL,
	optional_ip INET,
	subnet CIDR NOT NULL,
	optional_subnet CIDR,
	mac_addr MACADDR NOT NULL,
	optional_mac MACADDR,
	log_seq PG_LSN,
	flags VARBIT(8),
	active_interval INTERVAL
);
`

// compositeDDL exercises composite primary and foreign keys.
const compositeDDL = `
CREATE TABLE parents (
	tenant_id INT,
	id INT,
	name VARCHAR(255),
	PRIMARY KEY (tenant_id, id)
);

CREATE TABLE children (
	id INT PRIMARY KEY,
	tenant_id INT,
	parent_id INT,
	FOREIGN KEY (tenant_id, parent_id) REFERENCES parents(tenant_id, id)
);
`

// nexusDDL exercises non-public schema naming and unique index detection.
const nexusDDL = `
CREATE SCHEMA IF NOT EXISTS nexus;

CREATE TABLE IF NOT EXISTS nexus.users
(
    id                        UUID PRIMARY KEY NOT NULL DEFAULT uuidv7(),
    name                      VARCHAR(255)     NOT NULL,
    email                     VARCHAR(255)     NOT NULL,
    password                  VARCHAR(255)     NOT NULL,
    two_factor_secret         VARCHAR(512),
    two_factor_recovery_codes VARCHAR(128)[],
    created_at                TIMESTAMPTZ(6) NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ(6) NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_b36ae3d17c33fcb518047247480b2e31
    ON nexus.users (email);
`

// franchiseInquiriesDDL exercises custom schema enum resolution.
const franchiseInquiriesDDL = `
CREATE SCHEMA IF NOT EXISTS nexus;

CREATE TYPE nexus.franchise_inquiry_status AS ENUM (
	'pending',
	'contacted',
	'archived'
);

CREATE TABLE IF NOT EXISTS nexus.franchise_inquiries
(
    id         UUID PRIMARY KEY         NOT NULL,
    name       VARCHAR(255)             NOT NULL,
    email      VARCHAR(255)             NOT NULL,
    phone      VARCHAR(50)              NOT NULL,
    message    TEXT                     NOT NULL,
    status     nexus.franchise_inquiry_status NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ(6)           NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ(6)           NOT NULL DEFAULT NOW()
);
`

// fleetDDL exercises multiple foreign keys to the same target table.
const fleetDDL = `
CREATE SCHEMA IF NOT EXISTS fleet;

CREATE TABLE IF NOT EXISTS fleet.addresses
(
    id     UUID PRIMARY KEY NOT NULL DEFAULT uuidv7(),
    street VARCHAR(255)     NOT NULL
);

CREATE TABLE IF NOT EXISTS fleet.franchises
(
    id                 UUID PRIMARY KEY NOT NULL DEFAULT uuidv7(),
    name               VARCHAR(255)     NOT NULL UNIQUE,
    address_billing_id UUID NOT NULL REFERENCES fleet.addresses (id)
);
`

// laravelDDL exercises go.laravel.com/db PostgreSQL Blueprint DDL output.
const laravelDDL = `
create table "users" (
	"id" bigserial not null primary key,
	"email" varchar(255) not null,
	"status" varchar(255) check ("status" in ('pending', 'active')) not null,
	"created_at" timestamp(6) without time zone null,
	"updated_at" timestamp(6) without time zone null
);
create unique index "users_email_unique"
	on "users" using btree ("email");
alter table "users" add constraint "users_email_unique"
	unique using index "users_email_unique";
comment on table "users" is 'Application users';

create table "posts" (
	"id" bigserial not null primary key,
	"user_id" bigint not null,
	"title" varchar(255) not null,
	"legacy_note" text null
);
alter table "posts" add constraint "posts_user_id_foreign"
	foreign key ("user_id") references "users" ("id") on delete cascade;
create index "posts_user_id_index" on "posts" ("user_id");

alter table "users"
	alter column "status" type varchar(64),
	drop constraint if exists "users_status_check",
	alter column "status" set not null;
alter table "posts" drop column "legacy_note";
`

// assertLineLength verifies generated files satisfy the 80-column limit.
func assertLineLength(t *testing.T, dir string, files []string) {
	t.Helper()

	for _, f := range files {
		p := filepath.Join(dir, f)
		require.FileExists(t, p)

		b, err := os.ReadFile(p)
		require.NoError(t, err)

		lines := strings.Split(string(b), "\n")
		for idx, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "sqlStr :=") {
				continue
			}
			assert.LessOrEqual(
				t, len(line), 80,
				"Line %d in %s exceeds 80 chars: %q", idx+1, f, line,
			)
		}
	}
}

// assertNoStructTags verifies generated models contain no struct tags.
func assertNoStructTags(t *testing.T, modelsPath string) {
	t.Helper()

	b, err := os.ReadFile(modelsPath)
	require.NoError(t, err)

	content := string(b)
	assert.NotContains(t, content, "`")
	assert.NotContains(t, content, "json:")
	assert.NotContains(t, content, "db:")
	assert.NotContains(t, content, "model:")
}
