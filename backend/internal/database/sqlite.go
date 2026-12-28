package database

import (
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// sqliteDialector keeps GORM from rebuilding tables that haven't changed. To
// alter a column, GORM copies the whole table, which needs time and as much
// free space again.
type sqliteDialector struct{ sqlite.Dialector }

func (d sqliteDialector) Migrator(db *gorm.DB) gorm.Migrator {
	return sqliteMigrator{d.Dialector.Migrator(db).(sqlite.Migrator)}
}

type sqliteMigrator struct{ sqlite.Migrator }

func (m sqliteMigrator) MigrateColumn(model any, field *schema.Field, column gorm.ColumnType) error {
	return m.Migrator.MigrateColumn(model, field, sqliteColumn{column, field})
}

type columnType = gorm.ColumnType // embedding gorm.ColumnType would hide its ColumnType method

// sqliteColumn hides differences that aren't real.
type sqliteColumn struct {
	columnType
	field *schema.Field
}

// Length is unknown: the driver reports a huge one for text, and SQLite doesn't
// limit it.
func (c sqliteColumn) Length() (int64, bool) { return 0, false }

// Unique is only compared for columns that should be unique: the driver also
// reports true for each column of a unique index over several. So GORM doesn't
// notice when a model's column stops being unique.
func (c sqliteColumn) Unique() (bool, bool) {
	if !c.field.Unique {
		return false, true
	}
	return c.columnType.Unique()
}
