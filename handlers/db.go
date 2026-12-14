package handlers

// 这个文件把 models 包的函数包一层，让 handlers 的代码简洁
// 使用小写名避免污染 handlers 的对外接口

import (
	"database/sql"

	"inkwell/models"
)

func createWord(db *sql.DB, collectionID int64, word, context, sourceURL, sourceTitle string) (*models.Word, error) {
	return models.CreateWord(db, collectionID, word, context, sourceURL, sourceTitle)
}

func createWordWithAI(db *sql.DB, collectionID int64, word, context, sourceURL, sourceTitle, meaning, examples, scenarios, memoryTip, etymology, collocations, cefr, freq, rec string) (*models.Word, error) {
	return models.CreateWordWithAI(db, collectionID, word, context, sourceURL, sourceTitle, meaning, examples, scenarios, memoryTip, etymology, collocations, cefr, freq, rec)
}

func getWordByID(db *sql.DB, id int64) (*models.Word, error) {
	return models.GetWordByID(db, id)
}

func getWordByText(db *sql.DB, word string) (*models.Word, error) {
	return models.GetWordByText(db, word)
}

func listWords(db *sql.DB, s models.Scope, q, sort string, limit, offset int) ([]*models.Word, error) {
	return models.ListWords(db, s, q, sort, limit, offset)
}

func starWord(db *sql.DB, id int64, starred int) error { return models.StarWord(db, id, starred) }

func scopeFor(db *sql.DB, collectionID int64) models.Scope {
	return models.ScopeForCollection(db, collectionID)
}

func deleteWord(db *sql.DB, id int64) error {
	return models.DeleteWord(db, id)
}

func countWordsFiltered(db *sql.DB, s models.Scope, q string) (int, error) {
	return models.CountWordsFiltered(db, s, q)
}

// 词库
func listCollections(db *sql.DB) ([]*models.Collection, error) {
	return models.ListCollections(db)
}

func getCollection(db *sql.DB, id int64) (*models.Collection, error) {
	return models.GetCollection(db, id)
}
