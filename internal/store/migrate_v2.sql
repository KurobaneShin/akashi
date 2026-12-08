create table sessions_v2 (
  id              text primary key,
  agent           text not null check (agent in ('claude', 'codex', 'grok')),
  project         text not null,
  transcript_path text not null default '',
  writer_trust    text not null default 'local' check (writer_trust in ('ci', 'local', 'external')),
  read_set_incomplete integer not null default 0 check (read_set_incomplete in (0, 1)),
  first_seen_ns   integer not null,
  last_seen_ns    integer not null
) strict;

insert into sessions_v2 select id, agent, project, transcript_path, writer_trust, read_set_incomplete, first_seen_ns, last_seen_ns from sessions;
drop table sessions;
alter table sessions_v2 rename to sessions;

alter table events add column incomplete_reason text not null default '';

update events set incomplete_reason = 'incomplete before schema v2'
where session_id in (select id from sessions where read_set_incomplete = 1);
