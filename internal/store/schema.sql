create table sessions (
  id              text primary key,
  agent           text not null check (agent in ('claude', 'codex')),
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
  captured_at_ns integer not null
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

create table claims (
  id                  text primary key,
  project             text not null,
  session_id          text references sessions(id),
  trust_level         integer not null check (trust_level in (1, 2, 3)),
  claim_kind          text not null check (claim_kind in ('local', 'absence', 'finding', 'hypothesis')),
  body                text not null,
  produced_by         text not null,
  writer_trust        text not null check (writer_trust in ('ci', 'local', 'external')),
  read_set_incomplete integer not null default 0 check (read_set_incomplete in (0, 1)),
  commit_sha          text not null default '',
  store_kind          text not null,
  external_ref        text not null,
  valid_at_ns         integer not null,
  invalid_at_ns       integer,
  created_at_ns       integer not null,
  unique (store_kind, external_ref),
  check (trust_level <> 1 or session_id is null)
) strict;

create index claims_by_project on claims(project, invalid_at_ns);

create virtual table claim_text using fts5(claim_id unindexed, body, tokenize = 'porter unicode61');

create table anchors (
  claim_id     text not null references claims(id),
  kind         text not null check (kind in ('file', 'search', 'citation')),
  path         text not null,
  start_line   integer not null default 0,
  end_line     integer not null default 0,
  content_hash blob,
  primary key (claim_id, kind, path, start_line, end_line)
) strict;

create table evidence (
  id            text primary key,
  claim_id      text not null references claims(id),
  kind          text not null check (kind in ('shell', 'test', 'commit')),
  spec          text not null,
  created_at_ns integer not null
) strict;

create table verdicts (
  id            integer primary key,
  claim_id      text not null references claims(id),
  evidence_id   text references evidence(id),
  verdict       text not null check (verdict in ('confirmed', 'stale', 'contradicted', 'unverifiable')),
  commit_sha    text not null default '',
  checked_at_ns integer not null
) strict;

create table recall_log (
  id         integer primary key,
  recall_id  text not null,
  at_ns      integer not null,
  mode       text not null check (mode in ('shadow', 'serve')),
  session_id text not null default '',
  project    text not null,
  query      text not null,
  claim_id   text,
  verdict    text check (verdict in ('valid', 'stale', 'unverifiable')),
  reason     text not null default ''
) strict;
