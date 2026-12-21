// Package supabase embeds the setup migration for user-managed projects.
package supabase

import _ "embed"

//go:embed migrations/20261221000100_rxssh_vaults.sql
var SetupSQL string
