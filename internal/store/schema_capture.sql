create table sessions (
  id              text primary key,
  agent           text not null check (agent in ('claude', 'codex', 'grok')),
  project         text not null,
  transcript_path text not null default '',
  writer_trust    text not null default 'local' check (writer_trust in ('ci', 'local', 'external')),
  read_set_incomplete integer not null default 0 check (read_set_incomplete in (0, 1)),
  first_seen_ns   integer not null,
  last_seen_ns    integer not null
) strict;

create table events (
  id             text primary key,
  session_id     text not null references sessions(id),
  hook_event     text not null,
  tool_name      text not null default '',
  tool_use_id    text not null default '',
  cwd            text not null default '',
  captured_at_ns integer not null,
  incomplete_reason text not null default ''
) strict;

create index events_by_tool_use on events(session_id, tool_use_id, hook_event);

create table read_set (
  session_id   text not null references sessions(id),
  tool_use_id  text not null,
  tool         text not null,
  path         text not null,
  kind         text not null check (kind in ('file', 'search')),
  query        text,
  content_hash blob,
  primary key (session_id, tool_use_id, path, kind),
  check ((kind = 'file') = (query is null))
) strict;
