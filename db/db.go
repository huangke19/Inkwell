package db

import (
	"database/sql"
	_ "embed"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed migrations/001_init.sql
var initSQL string

//go:embed migrations/002_add_ratings.sql
var addRatingsSQL string

//go:embed migrations/003_add_source.sql
var addSourceSQL string

//go:embed migrations/004_add_etymology_collocations.sql
var addEtymologyCollocationSQL string

//go:embed migrations/005_add_collections.sql
var addCollectionsSQL string

//go:embed migrations/006_add_starred.sql
var addStarredSQL string

func applyMigration(db *sql.DB, migrationSQL string) error {
	for _, stmt := range strings.Split(migrationSQL, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	return nil
}

func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path+"?_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(initSQL); err != nil {
		db.Close()
		return nil, err
	}

	// 逐条执行迁移，忽略"列已存在"错误（SQLite 不支持 IF NOT EXISTS）
	for _, migrationSQL := range []string{addRatingsSQL, addSourceSQL, addEtymologyCollocationSQL, addCollectionsSQL, addStarredSQL} {
		if err := applyMigration(db, migrationSQL); err != nil {
			db.Close()
			return nil, err
		}
	}

	if err := backfillCollections(db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

// backfillCollections 一次性数据迁移（版本号守卫，只跑一次）：
//  1. 预置两个词库 1=NGSL 核心词表（浏览默认）、2=我的词库（新增默认）
//  2. 把迁移前已存在的非 NGSL 单词归入「我的词库」
func backfillCollections(db *sql.DB) error {
	const version = 5

	if _, err := db.Exec(`INSERT INTO collections (id, name) SELECT 1, 'NGSL 1.2 核心词表'
		WHERE NOT EXISTS (SELECT 1 FROM collections WHERE id = 1)`); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO collections (id, name) SELECT 2, '我的词库'
		WHERE NOT EXISTS (SELECT 1 FROM collections WHERE id = 2)`); err != nil {
		return err
	}
	// 3 = 「不够熟练」，kind=starred 表示这是一个按星标筛选的视图，不是独立存储桶
	if _, err := db.Exec(`INSERT INTO collections (id, name, kind) SELECT 3, '不够熟练', 'starred'
		WHERE NOT EXISTS (SELECT 1 FROM collections WHERE id = 3)`); err != nil {
		return err
	}

	var applied int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&applied); err != nil {
		return err
	}
	if applied > 0 {
		return nil
	}

	if _, err := db.Exec(`UPDATE words SET collection_id = 2
		WHERE collection_id = 1 AND COALESCE(source_title,'') NOT LIKE 'NGSL%'`); err != nil {
		return err
	}
	_, err := db.Exec(`INSERT OR IGNORE INTO schema_migrations (version) VALUES (?)`, version)
	return err
}
