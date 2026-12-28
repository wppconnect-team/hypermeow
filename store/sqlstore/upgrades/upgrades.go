// Copyright (c) 2025 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package upgrades

import (
	"context"
	"embed"
	"slices"

	"go.mau.fi/util/dbutil"
)

//go:embed *.sql
var upgrades embed.FS

var Table = dbutil.BuildUpgradeTable().WithFS(upgrades).
	WithRaw(18, 19, 8, "Reconcile upstream and HyperMeow chat settings", dbutil.TxnModeOn, reconcileUpstreamSchema).Finish()

func reconcileUpstreamSchema(ctx context.Context, db *dbutil.Database) error {
	// Inspect the table on the active search path. Another PostgreSQL schema
	// can have a table with the same name and a different set of columns.
	rows, err := db.Query(ctx, "SELECT * FROM whatsmeow_chat_settings LIMIT 0")
	if err != nil {
		return err
	}
	columns, err := rows.Columns()
	closeErr := rows.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if !slices.Contains(columns, "wasa_root_secret_id") {
		if _, err = db.Exec(ctx, "ALTER TABLE whatsmeow_chat_settings ADD COLUMN wasa_root_secret_id TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	// Importing upstream v16 skips the fork's v15->v16 index migration.
	_, err = db.Exec(ctx, "CREATE INDEX IF NOT EXISTS whatsmeow_sender_keys_sender_idx ON whatsmeow_sender_keys (our_jid, sender_id)")
	return err
}
