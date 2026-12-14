package models

import (
	"database/sql"
	"time"
)

type Word struct {
	ID             int64
	Word           string
	Context        string
	SourceURL      string
	SourceTitle    string
	AIMeaning      string // JSON
	AIExamples     string // JSON
	AIScenarios    string // JSON
	AIMemoryTip    string
	AIEtymology    string
	AICollocations string // JSON
	AIGeneratedAt  int64
	RatingCEFR     string
	RatingFreq     string
	RatingRec      string
	CreatedAt      int64
	UpdatedAt      int64
	CollectionID   int64
	Starred        int
}

func (w *Word) AIReady() bool {
	return w.AIMeaning != ""
}

const selectCols = `id,word,COALESCE(context,''),
	COALESCE(source_url,''),COALESCE(source_title,''),
	COALESCE(ai_meaning,''),COALESCE(ai_examples,''),COALESCE(ai_scenarios,''),COALESCE(ai_memory_tip,''),COALESCE(ai_etymology,''),COALESCE(ai_collocations,''),
	COALESCE(ai_generated_at,0),
	COALESCE(rating_cefr,''),COALESCE(rating_freq,''),COALESCE(rating_rec,''),
	created_at,updated_at,
	COALESCE(collection_id,1),COALESCE(starred,0)`

func scanWordInto(w *Word, s interface{ Scan(...any) error }) error {
	return s.Scan(&w.ID, &w.Word, &w.Context, &w.SourceURL, &w.SourceTitle,
		&w.AIMeaning, &w.AIExamples, &w.AIScenarios, &w.AIMemoryTip, &w.AIEtymology, &w.AICollocations,
		&w.AIGeneratedAt,
		&w.RatingCEFR, &w.RatingFreq, &w.RatingRec,
		&w.CreatedAt, &w.UpdatedAt,
		&w.CollectionID, &w.Starred)
}

func scanWord(row *sql.Row) (*Word, error) {
	w := &Word{}
	if err := scanWordInto(w, row); err != nil {
		return nil, err
	}
	return w, nil
}

func scanWordRows(rows *sql.Rows) ([]*Word, error) {
	var words []*Word
	for rows.Next() {
		w := &Word{}
		if err := scanWordInto(w, rows); err != nil {
			return nil, err
		}
		words = append(words, w)
	}
	return words, rows.Err()
}

func CreateWord(db *sql.DB, collectionID int64, word, context, sourceURL, sourceTitle string) (*Word, error) {
	res, err := db.Exec(
		`INSERT INTO words (word, context, source_url, source_title, collection_id) VALUES (?, ?, ?, ?, ?)`,
		word, context, sourceURL, sourceTitle, collectionID,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetWordByID(db, id)
}

// CreateWordWithAI 创建单词并同时写入 AI 内容
func CreateWordWithAI(db *sql.DB, collectionID int64, word, context, sourceURL, sourceTitle, meaning, examples, scenarios, memoryTip, etymology, collocations, cefr, freq, rec string) (*Word, error) {
	res, err := db.Exec(
		`INSERT INTO words (word, context, source_url, source_title, collection_id,
			ai_meaning, ai_examples, ai_scenarios, ai_memory_tip, ai_etymology, ai_collocations, ai_generated_at,
			rating_cefr, rating_freq, rating_rec)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		word, context, sourceURL, sourceTitle, collectionID,
		meaning, examples, scenarios, memoryTip, etymology, collocations, time.Now().Unix(),
		cefr, freq, rec,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetWordByID(db, id)
}

func GetWordByID(db *sql.DB, id int64) (*Word, error) {
	row := db.QueryRow(`SELECT `+selectCols+` FROM words WHERE id=?`, id)
	return scanWord(row)
}

// GetWordByText 全局按词查找。
// words.word 上有全局 UNIQUE COLLATE NOCASE 约束，同一个词只能存在于一个词库，
// 所以去重是全局的，collectionID 仅用于错误提示时定位所在词库。
func GetWordByText(db *sql.DB, word string) (*Word, error) {
	row := db.QueryRow(`SELECT `+selectCols+` FROM words WHERE word=?`, word)
	return scanWord(row)
}

const freqOrder = `CASE rating_freq WHEN '高频' THEN 0 WHEN '中频' THEN 1 WHEN '低频' THEN 2 ELSE 3 END`
const ratingRecOrder = `CASE rating_rec WHEN '强烈推荐' THEN 0 WHEN '建议掌握' THEN 1 WHEN '选择性记' THEN 2 WHEN '可以跳过' THEN 3 ELSE 4 END`
const cefrOrder = `CASE rating_cefr WHEN 'A1' THEN 0 WHEN 'A2' THEN 1 WHEN 'B1' THEN 2 WHEN 'B2' THEN 3 WHEN 'C1' THEN 4 WHEN 'C2' THEN 5 ELSE 6 END`

func wordOrder(sort string) string {
	switch sort {
	case "alpha":
		return "word ASC"
	case "created":
		return `created_at DESC, ` + ratingRecOrder + ` ASC, ` + freqOrder + ` ASC, ` + cefrOrder + ` ASC, word ASC`
	default:
		return ratingRecOrder + ` ASC, ` + freqOrder + ` ASC, ` + cefrOrder + ` ASC, created_at DESC, word ASC`
	}
}

func wordFilter(s Scope, q string) (string, []any) {
	where := s.Clause
	args := append([]any{}, s.Args...)
	if q != "" {
		const meaningJSON = `CASE WHEN json_valid(ai_meaning) THEN ai_meaning ELSE '{}' END`
		where += ` AND (
			word LIKE ?
			OR json_extract(` + meaningJSON + `, '$.primary_meaning') LIKE ?
			OR EXISTS (
				SELECT 1 FROM json_each(` + meaningJSON + `, '$.definitions') AS definition
				WHERE CASE WHEN definition.type = 'object' THEN json_extract(definition.value, '$.zh') END LIKE ?
			)
		)`
		pattern := "%" + q + "%"
		args = append(args, pattern, pattern, pattern)
	}
	return where, args
}

func ListWords(db *sql.DB, s Scope, q, sort string, limit, offset int) ([]*Word, error) {
	order := wordOrder(sort)
	where, args := wordFilter(s, q)
	args = append(args, limit, offset)

	rows, err := db.Query(`SELECT `+selectCols+` FROM words WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWordRows(rows)
}

// StarWord 设置/取消星标（不够熟练）
func StarWord(db *sql.DB, id int64, starred int) error {
	_, err := db.Exec(`UPDATE words SET starred=?, updated_at=unixepoch() WHERE id=?`, starred, id)
	return err
}

func DeleteWord(db *sql.DB, id int64) error {
	_, err := db.Exec(`DELETE FROM words WHERE id=?`, id)
	return err
}

func UpdateWordAI(db *sql.DB, id int64, meaning, examples, scenarios, memoryTip, etymology, collocations string) error {
	_, err := db.Exec(`UPDATE words SET
		ai_meaning=?, ai_examples=?, ai_scenarios=?, ai_memory_tip=?, ai_etymology=?, ai_collocations=?,
		ai_generated_at=?, updated_at=unixepoch()
		WHERE id=?`,
		meaning, examples, scenarios, memoryTip, etymology, collocations, time.Now().Unix(), id)
	return err
}

func UpdateWordRating(db *sql.DB, id int64, cefr, freq, rec string) error {
	_, err := db.Exec(`UPDATE words SET rating_cefr=?, rating_freq=?, rating_rec=?, updated_at=unixepoch() WHERE id=?`,
		cefr, freq, rec, id)
	return err
}

func CountWordsFiltered(db *sql.DB, s Scope, q string) (int, error) {
	var total int
	where, args := wordFilter(s, q)
	err := db.QueryRow(`SELECT COUNT(*) FROM words WHERE `+where, args...).Scan(&total)
	return total, err
}
