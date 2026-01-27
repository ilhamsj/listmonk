package migrations

import (
	"log"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V6_1_0(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf, lo *log.Logger) error {
	// Dynamic segment: optional SQL WHERE expression on campaigns, evaluated at send time.
	_, err := db.Exec(`ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS subscriber_filter TEXT NULL`)
	if err != nil {
		return err
	}
	return nil
}
