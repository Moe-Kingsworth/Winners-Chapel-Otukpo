-- Living Faith Church Otukpo · initial database schema
-- PostgreSQL 14+ (uses built-in gen_random_uuid()).

create or replace function public.set_updated_at()
returns trigger
language plpgsql
as $$
begin
  new.updated_at = now();
  return new;
end;
$$;

create table if not exists public.admin_users (
  id            uuid primary key default gen_random_uuid(),
  email         text not null,
  name          text not null,
  role          text not null default 'editor' check (role in ('admin', 'editor')),
  password_hash text not null,
  is_active     boolean not null default true,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create unique index if not exists admin_users_email_lower_idx on public.admin_users (lower(email));

drop trigger if exists admin_users_set_updated_at on public.admin_users;
create trigger admin_users_set_updated_at before update on public.admin_users
  for each row execute function public.set_updated_at();

create table if not exists public.admin_sessions (
  id              uuid primary key default gen_random_uuid(),
  admin_user_id   uuid not null references public.admin_users(id) on delete cascade,
  token_hash      text not null unique,
  csrf_token_hash text not null,
  expires_at      timestamptz not null,
  created_at      timestamptz not null default now(),
  last_used_at    timestamptz not null default now(),
  ip_address      text not null default '',
  user_agent      text not null default ''
);
create index if not exists admin_sessions_expires_idx on public.admin_sessions (expires_at);
create index if not exists admin_sessions_user_idx on public.admin_sessions (admin_user_id);

create table if not exists public.church_settings (
  id                  smallint primary key default 1 check (id = 1),
  church_name         text not null,
  alias               text not null default '',
  tagline             text not null default '',
  address             text not null,
  phone               text not null default '',
  email               text not null default '',
  giving_info         text not null default '',
  map_url             text not null default '',
  facebook_url        text not null default '',
  youtube_url         text not null default '',
  instagram_url       text not null default '',
  x_url               text not null default '',
  domi_radio_url      text not null default '',
  domi_radio_app_url  text not null default '',
  domi_radio_play_url text not null default '',
  office_hours        text not null default '',
  programme_note      text not null default '',
  updated_at          timestamptz not null default now()
);

drop trigger if exists church_settings_set_updated_at on public.church_settings;
create trigger church_settings_set_updated_at before update on public.church_settings
  for each row execute function public.set_updated_at();

create table if not exists public.weekly_programmes (
  id            uuid primary key default gen_random_uuid(),
  day_of_week   smallint not null check (day_of_week between 0 and 6),
  start_time    time not null,
  end_time      time,
  title         text not null,
  note          text not null default '',
  highlight     boolean not null default false,
  display_order integer not null default 0,
  is_published  boolean not null default true,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create index if not exists weekly_programmes_day_idx on public.weekly_programmes (day_of_week, start_time);
drop trigger if exists weekly_programmes_set_updated_at on public.weekly_programmes;
create trigger weekly_programmes_set_updated_at before update on public.weekly_programmes
  for each row execute function public.set_updated_at();

create table if not exists public.service_units (
  id                      uuid primary key default gen_random_uuid(),
  slug                    text not null unique,
  name                    text not null,
  category                text not null check (category in ('welcome', 'order', 'teach', 'worship', 'tech')),
  icon                    text not null default '',
  tagline                 text not null default '',
  description             text not null,
  responsibilities        jsonb not null default '[]'::jsonb check (jsonb_typeof(responsibilities) = 'array'),
  leadership              jsonb not null default '[]'::jsonb check (jsonb_typeof(leadership) = 'array'),
  members                 jsonb not null default '[]'::jsonb check (jsonb_typeof(members) = 'array'),
  meeting_info            text not null default '',
  membership_requirements jsonb not null default '[]'::jsonb check (jsonb_typeof(membership_requirements) = 'array'),
  how_to_join             jsonb not null default '[]'::jsonb check (jsonb_typeof(how_to_join) = 'array'),
  contact_info            text not null default '',
  display_order           integer not null default 0,
  is_published            boolean not null default true,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now()
);
create index if not exists service_units_order_idx on public.service_units (display_order, name);
drop trigger if exists service_units_set_updated_at on public.service_units;
create trigger service_units_set_updated_at before update on public.service_units
  for each row execute function public.set_updated_at();

create table if not exists public.announcements (
  id            uuid primary key default gen_random_uuid(),
  label         text not null default '',
  title         text not null,
  body          text not null default '',
  slide_type    text not null default 'content' check (slide_type in ('title', 'content', 'close')),
  bg_variant    smallint not null default 2 check (bg_variant between 1 and 5),
  items         jsonb not null default '[]'::jsonb check (jsonb_typeof(items) = 'array'),
  subtitle      text not null default '',
  image_url     text not null default '',
  is_published  boolean not null default true,
  published_at  timestamptz,
  display_order integer not null default 0,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create index if not exists announcements_order_idx on public.announcements (display_order, created_at);
drop trigger if exists announcements_set_updated_at on public.announcements;
create trigger announcements_set_updated_at before update on public.announcements
  for each row execute function public.set_updated_at();

create table if not exists public.prayer_bulletins (
  id           uuid primary key default gen_random_uuid(),
  title        text not null,
  week_start   date not null,
  week_end     date not null,
  guidelines   text not null default '',
  is_published boolean not null default true,
  published_at timestamptz,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  check (week_end >= week_start)
);
create index if not exists prayer_bulletins_week_idx on public.prayer_bulletins (week_start desc);
drop trigger if exists prayer_bulletins_set_updated_at on public.prayer_bulletins;
create trigger prayer_bulletins_set_updated_at before update on public.prayer_bulletins
  for each row execute function public.set_updated_at();

create table if not exists public.prayer_days (
  id            uuid primary key default gen_random_uuid(),
  bulletin_id   uuid not null references public.prayer_bulletins(id) on delete cascade,
  day_name      text not null,
  day_date      date not null,
  theme         text not null default '',
  display_order integer not null default 0,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),
  unique (bulletin_id, day_date)
);
create index if not exists prayer_days_bulletin_idx on public.prayer_days (bulletin_id, display_order, day_date);
drop trigger if exists prayer_days_set_updated_at on public.prayer_days;
create trigger prayer_days_set_updated_at before update on public.prayer_days
  for each row execute function public.set_updated_at();

create table if not exists public.prayer_points (
  id            uuid primary key default gen_random_uuid(),
  day_id        uuid not null references public.prayer_days(id) on delete cascade,
  prayer_text   text not null,
  scripture_ref text not null default '',
  scripture_text text not null default '',
  display_order integer not null default 0,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create index if not exists prayer_points_day_idx on public.prayer_points (day_id, display_order);
drop trigger if exists prayer_points_set_updated_at on public.prayer_points;
create trigger prayer_points_set_updated_at before update on public.prayer_points
  for each row execute function public.set_updated_at();

create table if not exists public.hymns (
  id            uuid primary key default gen_random_uuid(),
  number        integer not null check (number > 0),
  title         text not null,
  author        text not null default '',
  group_label   text not null default '',
  verses        jsonb not null default '[]'::jsonb check (jsonb_typeof(verses) = 'array'),
  refrain       text not null default '',
  is_published  boolean not null default true,
  display_order integer not null default 0,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create index if not exists hymns_order_idx on public.hymns (display_order, number);
drop trigger if exists hymns_set_updated_at on public.hymns;
create trigger hymns_set_updated_at before update on public.hymns
  for each row execute function public.set_updated_at();

create table if not exists public.events (
  id           uuid primary key default gen_random_uuid(),
  title        text not null,
  description  text not null default '',
  starts_at    timestamptz not null,
  ends_at      timestamptz,
  location     text not null default '',
  image_url    text not null default '',
  is_published boolean not null default true,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  check (ends_at is null or ends_at >= starts_at)
);
create index if not exists events_start_idx on public.events (starts_at);
drop trigger if exists events_set_updated_at on public.events;
create trigger events_set_updated_at before update on public.events
  for each row execute function public.set_updated_at();

create table if not exists public.submissions (
  id          uuid primary key default gen_random_uuid(),
  kind        text not null check (kind in ('prayer_request', 'testimony', 'service_unit_interest', 'fellowship_interest')),
  name        text not null,
  message     text not null default '',
  phone       text not null default '',
  area        text not null default '',
  unit_id     uuid references public.service_units(id) on delete set null,
  unit_name   text not null default '',
  status      text not null default 'new' check (status in ('new', 'reviewed', 'archived')),
  admin_notes text not null default '',
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);
create index if not exists submissions_kind_status_idx on public.submissions (kind, status, created_at desc);
drop trigger if exists submissions_set_updated_at on public.submissions;
create trigger submissions_set_updated_at before update on public.submissions
  for each row execute function public.set_updated_at();

create table if not exists public.media_assets (
  id            uuid primary key default gen_random_uuid(),
  filename      text not null unique,
  original_name text not null,
  mime_type     text not null,
  size_bytes    bigint not null check (size_bytes > 0),
  url_path      text not null,
  alt_text      text not null default '',
  created_by    uuid references public.admin_users(id) on delete set null,
  created_at    timestamptz not null default now()
);
create index if not exists media_assets_created_idx on public.media_assets (created_at desc);
