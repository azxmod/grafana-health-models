//go:build dbintegration

package db

import (
	"database/sql"
	"testing"
)

// upgradeServerConfig is an empty database of its own beside the one the suite uses.
func upgradeServerConfig(t *testing.T, e Engine, env string) Config {
	cfg := serverConfig(t, e, env)
	driver, dsn := cfg.driverAndDSN()
	admin, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := cfg.Database + "_upgrade"
	if _, err := admin.Exec("DROP DATABASE IF EXISTS " + name); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	cfg.Database = name
	return cfg
}

func TestPostgreSQLUpgradeKeepsIncidentNumbers(t *testing.T) {
	upgradeTest(t, upgradeServerConfig(t, PostgreSQL, "AZXMOD_TEST_POSTGRES"))
}

func TestMySQLUpgradeKeepsIncidentNumbers(t *testing.T) {
	upgradeTest(t, upgradeServerConfig(t, MySQL, "AZXMOD_TEST_MYSQL"))
}

func TestPostgreSQLRevisionSeed(t *testing.T) {
	revisionSeedTest(t, upgradeServerConfig(t, PostgreSQL, "AZXMOD_TEST_POSTGRES"))
}

func TestMySQLRevisionSeed(t *testing.T) {
	revisionSeedTest(t, upgradeServerConfig(t, MySQL, "AZXMOD_TEST_MYSQL"))
}
