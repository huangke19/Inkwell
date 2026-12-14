package models

import (
	"database/sql"
)

// Collection 词库。kind = 'normal' 是真实存储桶；kind = 'starred' 是按星标筛选的视图
type Collection struct {
	ID        int64
	Name      string
	Kind      string
	WordCount int
	CreatedAt int64
}

const (
	DefaultViewCollectionID  int64 = 1
	DefaultWriteCollectionID int64 = 2
	StarredCollectionID      int64 = 3
	KindStarred                    = "starred"
)

func ListCollections(db *sql.DB) ([]*Collection, error) {
	rows, err := db.Query(`
		SELECT c.id, c.name, COALESCE(c.kind,'normal'), c.created_at,
		       CASE WHEN COALESCE(c.kind,'normal') = 'starred'
		            THEN (SELECT COUNT(*) FROM words WHERE starred = 1)
		            ELSE (SELECT COUNT(*) FROM words w WHERE w.collection_id = c.id)
		       END AS cnt
		FROM collections c
		ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Collection
	for rows.Next() {
		c := &Collection{}
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.CreatedAt, &c.WordCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func GetCollection(db *sql.DB, id int64) (*Collection, error) {
	c := &Collection{}
	err := db.QueryRow(`
		SELECT c.id, c.name, COALESCE(c.kind,'normal'), c.created_at,
		       CASE WHEN COALESCE(c.kind,'normal') = 'starred'
		            THEN (SELECT COUNT(*) FROM words WHERE starred = 1)
		            ELSE (SELECT COUNT(*) FROM words w WHERE w.collection_id = c.id)
		       END
		FROM collections c WHERE c.id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Kind, &c.CreatedAt, &c.WordCount)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Scope 列表查询的过滤条件（真实词库 or 星标视图）
type Scope struct {
	Clause string
	Args   []any
	IsStar bool
}

func (c *Collection) Scope(level string) Scope {
	s := Scope{Clause: "collection_id = ?", Args: []any{c.ID}}
	if c.Kind == KindStarred {
		s = Scope{Clause: "starred = 1", IsStar: true}
	}
	if level != "" {
		s.Clause += " AND rating_cefr = ?"
		s.Args = append(s.Args, level)
	}
	return s
}
