-- Living Faith Church Otukpo · security hardening, RLS, content archiving and
-- document import metadata.
--
-- This migration is safe to re-run (all objects use IF NOT EXISTS / OR REPLACE
-- or are recreated idempotently).

-- 1. Ensure the standard Supabase roles exist in local/test PostgreSQL
-- environments. On Supabase these roles already exist and this block is a no-op.
do $$
begin
  if not exists (select 1 from pg_roles where rolname = 'anon') then
    create role anon nologin noinherit;
  end if;
  if not exists (select 1 from pg_roles where rolname = 'authenticated') then
    create role authenticated nologin noinherit;
  end if;
  if not exists (select 1 from pg_roles where rolname = 'service_role') then
    create role service_role nologin noinherit bypassrls;
  end if;
end $$;

-- 2. Harden the shared updated_at trigger function.
create or replace function public.set_updated_at()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  new.updated_at = pg_catalog.now();
  return new;
end;
$$;

revoke all on function public.set_updated_at() from public, anon, authenticated;

-- 3. Archive support for editorial content (archive hides and unpublishes;
-- restore returns the item to draft state).
alter table public.weekly_programmes add column if not exists archived_at timestamptz;
alter table public.service_units add column if not exists archived_at timestamptz;
alter table public.announcements add column if not exists archived_at timestamptz;
alter table public.prayer_bulletins add column if not exists archived_at timestamptz;
alter table public.hymns add column if not exists archived_at timestamptz;
alter table public.events add column if not exists archived_at timestamptz;

create index if not exists weekly_programmes_archive_idx on public.weekly_programmes (archived_at);
create index if not exists service_units_archive_idx on public.service_units (archived_at);
create index if not exists announcements_archive_idx on public.announcements (archived_at);
create index if not exists prayer_bulletins_archive_idx on public.prayer_bulletins (archived_at);
create index if not exists hymns_archive_idx on public.hymns (archived_at);
create index if not exists events_archive_idx on public.events (archived_at);

-- 4. Uploaded import documents (stored in Supabase Storage when configured,
-- local disk for development). Unique (kind, sha256) prevents accidental
-- duplicate imports of the same document for the same content type.
create table if not exists public.import_documents (
  id           uuid primary key default gen_random_uuid(),
  kind         text not null check (kind in ('prayer_bulletin', 'hymn', 'announcement')),
  filename     text not null unique,
  original_name text not null,
  mime_type    text not null,
  size_bytes   bigint not null check (size_bytes > 0),
  sha256       text not null check (length(sha256) = 64),
  storage_path text not null unique,
  uploaded_by  uuid references public.admin_users(id) on delete set null,
  created_at   timestamptz not null default now(),
  unique (kind, sha256)
);
create index if not exists import_documents_created_idx on public.import_documents (created_at desc);
create index if not exists import_documents_kind_idx on public.import_documents (kind, created_at desc);

-- 5. Row Level Security. The Go backend connects as the database owner /
-- service role (which bypass RLS); direct anon/authenticated Supabase clients
-- may only read explicitly published public content. RLS is intentionally not
-- forced so the owner connection used by the Go backend continues to work.
do $$
declare
  t text;
begin
  foreach t in array array[
    'admin_users', 'admin_sessions', 'church_settings', 'weekly_programmes',
    'service_units', 'announcements', 'prayer_bulletins', 'prayer_days',
    'prayer_points', 'hymns', 'events', 'submissions', 'media_assets',
    'import_documents'
  ] loop
    execute format('alter table public.%I enable row level security', t);
  end loop;
end $$;

-- 6. Explicit table/sequence privileges. Remove broad defaults from public
-- browser roles and grant only public read access to published content.
revoke all on all tables in schema public from anon, authenticated;
revoke all on all sequences in schema public from anon, authenticated;
revoke all on all tables in schema public from public;
revoke all on all sequences in schema public from public;

grant usage on schema public to anon, authenticated, service_role;
-- Service-role access for tables present now and future tables created by the
-- migration owner (ALTER DEFAULT PRIVILEGES applies only to objects created
-- by the role that runs the migration).
grant all on all tables in schema public to service_role;
grant all on all sequences in schema public to service_role;
grant all on table public.import_documents to service_role;

grant select on public.church_settings to anon, authenticated;
grant select on public.weekly_programmes to anon, authenticated;
grant select on public.service_units to anon, authenticated;
grant select on public.announcements to anon, authenticated;
grant select on public.prayer_bulletins to anon, authenticated;
grant select on public.prayer_days to anon, authenticated;
grant select on public.prayer_points to anon, authenticated;
grant select on public.hymns to anon, authenticated;
grant select on public.events to anon, authenticated;

-- 7. Public read policies. Unpublished, draft and archived rows are hidden from
-- anon/authenticated clients. Administrative tables (admin_users,
-- admin_sessions, submissions, media_assets, import_documents) have RLS enabled
-- with no public policies, so browser clients cannot read or mutate them.
drop policy if exists public_read_church_settings on public.church_settings;
create policy public_read_church_settings on public.church_settings
  for select to anon, authenticated using (true);

drop policy if exists public_read_weekly_programmes on public.weekly_programmes;
create policy public_read_weekly_programmes on public.weekly_programmes
  for select to anon, authenticated using (is_published and archived_at is null);

drop policy if exists public_read_service_units on public.service_units;
create policy public_read_service_units on public.service_units
  for select to anon, authenticated using (is_published and archived_at is null);

drop policy if exists public_read_announcements on public.announcements;
create policy public_read_announcements on public.announcements
  for select to anon, authenticated using (is_published and archived_at is null);

drop policy if exists public_read_prayer_bulletins on public.prayer_bulletins;
create policy public_read_prayer_bulletins on public.prayer_bulletins
  for select to anon, authenticated using (is_published and archived_at is null);

drop policy if exists public_read_prayer_days on public.prayer_days;
create policy public_read_prayer_days on public.prayer_days
  for select to anon, authenticated using (
    exists (
      select 1 from public.prayer_bulletins b
       where b.id = prayer_days.bulletin_id
         and b.is_published
         and b.archived_at is null
    )
  );

drop policy if exists public_read_prayer_points on public.prayer_points;
create policy public_read_prayer_points on public.prayer_points
  for select to anon, authenticated using (
    exists (
      select 1
        from public.prayer_days d
        join public.prayer_bulletins b on b.id = d.bulletin_id
       where d.id = prayer_points.day_id
         and b.is_published
         and b.archived_at is null
    )
  );

drop policy if exists public_read_hymns on public.hymns;
create policy public_read_hymns on public.hymns
  for select to anon, authenticated using (is_published and archived_at is null);

drop policy if exists public_read_events on public.events;
create policy public_read_events on public.events
  for select to anon, authenticated using (is_published and archived_at is null);

-- 8. Ensure future tables created in public by the migration owner do not
-- inherit broad browser-role grants.
alter default privileges in schema public revoke all on tables from anon, authenticated;
alter default privileges in schema public revoke all on sequences from anon, authenticated;
alter default privileges in schema public grant all on tables to service_role;
alter default privileges in schema public grant all on sequences to service_role;
