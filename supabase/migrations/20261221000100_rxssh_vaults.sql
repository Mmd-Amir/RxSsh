begin;

create table public.rxssh_vaults (
    owner uuid primary key default auth.uid() references auth.users(id) on delete cascade,
    revision bigint not null check (revision > 0),
    payload text not null check (length(payload) between 40 and 11184812)
);

alter table public.rxssh_vaults enable row level security;
revoke all on public.rxssh_vaults from public, anon, authenticated;
grant select, insert, update on public.rxssh_vaults to authenticated;

create policy "read own encrypted vault" on public.rxssh_vaults
    for select to authenticated using (owner = (select auth.uid()));
create policy "insert own encrypted vault" on public.rxssh_vaults
    for insert to authenticated with check (owner = (select auth.uid()));
create policy "update own encrypted vault" on public.rxssh_vaults
    for update to authenticated using (owner = (select auth.uid()))
    with check (owner = (select auth.uid()));

commit;
