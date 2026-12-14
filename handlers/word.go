package handlers

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"inkwell/freq"
	"inkwell/models"
)

const wordsPerPage = 15

type wordListPageData struct {
	Words         []*models.Word
	Query         string
	Sort          string
	BaseURL       string
	TargetID      string
	Total         int
	EmptyMsg      string
	Page          int
	TotalPages    int
	HasPrev       bool
	HasNext       bool
	PrevURL       string
	NextURL       string
	C             int64
	CName         string
	Collections   []*models.Collection
	IsStarredView bool
}

type WordHandler struct {
	db *sql.DB
	r  *Renderer
}

func NewWordHandler(db *sql.DB, r *Renderer) *WordHandler {
	return &WordHandler{db: db, r: r}
}

// ---- 词库上下文 ----

func collectionFromQuery(r *http.Request) int64 {
	if v := strings.TrimSpace(r.URL.Query().Get("c")); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			return id
		}
	}
	return 0
}

// currentCollection 解析当前词库；无效 id 回落到默认词库
func (h *WordHandler) currentCollection(r *http.Request, fallback int64) (int64, string) {
	id := collectionFromQuery(r)
	if id == 0 {
		id = fallback
	}
	if c, err := getCollection(h.db, id); err == nil {
		return c.ID, c.Name
	}
	c, err := getCollection(h.db, models.DefaultViewCollectionID)
	if err != nil {
		return id, ""
	}
	return c.ID, c.Name
}

// navData 给模板的通用词库导航数据
func (h *WordHandler) navData(cid int64, cname string) map[string]any {
	cols, _ := listCollections(h.db)
	return map[string]any{
		"C":           cid,
		"CName":       cname,
		"Collections": cols,
	}
}

func emptyMsgFor(s models.Scope) string {
	if s.IsStar {
		return "还没有标记「不够熟练」的单词。点开任意单词，点它名字旁边的 ☆ 就能收藏到这里。"
	}
	return ""
}

func (h *WordHandler) collectionName(id int64) string {
	if c, err := getCollection(h.db, id); err == nil {
		return c.Name
	}
	return ""
}

func (h *WordHandler) dupMessage(word string, cid int64) string {
	if name := h.collectionName(cid); name != "" {
		return "「" + word + "」已在《" + name + "》中，同一个词只能属于一个词库"
	}
	return "单词已存在：" + word
}

func (h *WordHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	sort := sortFromQuery(r)
	page := pageFromQuery(r)
	cid, cname := h.currentCollection(r, models.DefaultViewCollectionID)
	scope := scopeFor(h.db, cid)

	filteredTotal, err := countWordsFiltered(h.db, scope, q)
	if err != nil {
		http.Error(w, "查询失败", http.StatusInternalServerError)
		return
	}
	totalPages := (filteredTotal + wordsPerPage - 1) / wordsPerPage
	if totalPages == 0 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	words, err := listWords(h.db, scope, q, sort, wordsPerPage, (page-1)*wordsPerPage)
	if err != nil {
		http.Error(w, "查询失败", http.StatusInternalServerError)
		return
	}
	total, err := countWordsFiltered(h.db, scope, "")
	if err != nil {
		http.Error(w, "统计失败", http.StatusInternalServerError)
		return
	}
	cols, _ := listCollections(h.db)

	data := wordListPageData{
		Words:         words,
		Query:         q,
		Sort:          sort,
		BaseURL:       "/",
		TargetID:      "word-list",
		Total:         total,
		EmptyMsg:      emptyMsgFor(scope),
		Page:          page,
		TotalPages:    totalPages,
		HasPrev:       page > 1,
		HasNext:       page < totalPages,
		PrevURL:       listURL("/", cid, q, sort, page-1),
		NextURL:       listURL("/", cid, q, sort, page+1),
		C:             cid,
		CName:         cname,
		Collections:   cols,
		IsStarredView: scope.IsStar,
	}

	if isHTMX(r) {
		h.r.Fragment(w, "word_list", data, "templates/index.html")
		return
	}
	h.r.Page(w, "index", data)
}

func pageFromQuery(r *http.Request) int {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func sortFromQuery(r *http.Request) string {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort"))) {
	case "created":
		return "created"
	default:
		return "rating"
	}
}

func listURL(path string, c int64, q, sort string, page int) string {
	values := url.Values{}
	if c > 0 {
		values.Set("c", strconv.FormatInt(c, 10))
	}
	if q != "" {
		values.Set("q", q)
	}
	if sort != "" {
		values.Set("sort", sort)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if encoded := values.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

func (h *WordHandler) Create(w http.ResponseWriter, r *http.Request) {
	var word, context, sourceURL, sourceTitle string
	cid := models.DefaultWriteCollectionID

	if r.Header.Get("Content-Type") == "application/json" {
		// 扩展 / API 调用
		var body struct {
			Word         string `json:"word"`
			Context      string `json:"context"`
			SourceURL    string `json:"sourceUrl"`
			SourceTitle  string `json:"sourceTitle"`
			CollectionID int64  `json:"collectionId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "请求格式错误"})
			return
		}
		word = strings.TrimSpace(body.Word)
		context = strings.TrimSpace(body.Context)
		sourceURL = strings.TrimSpace(body.SourceURL)
		sourceTitle = strings.TrimSpace(body.SourceTitle)
		if body.CollectionID > 0 {
			if _, err := getCollection(h.db, body.CollectionID); err == nil {
				cid = body.CollectionID
			}
		}
	} else {
		word = strings.TrimSpace(r.FormValue("word"))
		context = strings.TrimSpace(r.FormValue("context"))
		sourceURL = strings.TrimSpace(r.FormValue("source_url"))
		sourceTitle = strings.TrimSpace(r.FormValue("source_title"))
		if v := strings.TrimSpace(r.FormValue("c")); v != "" {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				if _, err := getCollection(h.db, id); err == nil {
					cid = id
				}
			}
		}
	}

	isJSON := r.Header.Get("Content-Type") == "application/json"

	if word == "" {
		if isJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "单词不能为空"})
			return
		}
		h.r.Fragment(w, "form_error", map[string]any{"Error": "单词不能为空"})
		return
	}

	existing, _ := getWordByText(h.db, word)
	if existing != nil {
		if isJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "already_exists", "word": word, "id": existing.ID,
				"collectionId": existing.CollectionID, "collectionName": h.collectionName(existing.CollectionID),
			})
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		h.r.Fragment(w, "form_error", map[string]any{"Error": h.dupMessage(word, existing.CollectionID)})
		return
	}

	created, err := createWord(h.db, cid, word, context, sourceURL, sourceTitle)
	if err != nil {
		slog.Error("创建单词失败", "err", err)
		if isJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "保存失败"})
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		h.r.Fragment(w, "form_error", map[string]any{"Error": "保存失败，请重试"})
		return
	}

	if isJSON {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"id": created.ID, "word": created.Word, "collectionId": created.CollectionID})
		return
	}
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", "/words/"+strconv.FormatInt(created.ID, 10))
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/words/"+strconv.FormatInt(created.ID, 10), http.StatusSeeOther)
}

// Star 切换「不够熟练」星标（HTMX，返回按钮本身）
func (h *WordHandler) Star(w http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	wd, err := getWordByID(h.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "查询失败", http.StatusInternalServerError)
		return
	}
	next := 1
	if wd.Starred == 1 {
		next = 0
	}
	if err := starWord(h.db, id, next); err != nil {
		http.Error(w, "操作失败", http.StatusInternalServerError)
		return
	}
	wd.Starred = next
	cnt, _ := getCollection(h.db, models.StarredCollectionID)
	starredCount := 0
	if cnt != nil {
		starredCount = cnt.WordCount
	}
	h.r.Fragment(w, "star_result", map[string]any{
		"Word":         wd,
		"ShowCount":    true,
		"StarredCount": starredCount,
		"StarChipID":   models.StarredCollectionID,
	})
}

func (h *WordHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	word, err := getWordByID(h.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "查询失败", http.StatusInternalServerError)
		return
	}

	data := h.navData(word.CollectionID, "")
	if c, err := getCollection(h.db, word.CollectionID); err == nil {
		data["CName"] = c.Name
	}
	data["Word"] = word
	data["ShowContextTranslation"] = true
	h.r.Page(w, "word_detail", data)
}

// CreateWithAI 处理 POST /api/words/with-ai，接收完整 AI 内容直接保存
func (h *WordHandler) CreateWithAI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Word           string        `json:"word"`
		Context        string        `json:"context"`
		SourceURL      string        `json:"sourceUrl"`
		SourceTitle    string        `json:"sourceTitle"`
		PrimaryMeaning string        `json:"primary_meaning"`
		PartOfSpeech   string        `json:"part_of_speech"`
		Phonetic       string        `json:"phonetic"`
		EnglishDef     string        `json:"english_def"`
		Definitions    []interface{} `json:"definitions"`
		Examples       []interface{} `json:"examples"`
		Scenarios      []interface{} `json:"scenarios"`
		MemoryTip      string        `json:"memory_tip"`
		Etymology      string        `json:"etymology"`
		Collocations   []interface{} `json:"collocations"`
		CEFRLevel      string        `json:"cefr_level"`
		CollectionID   int64         `json:"collectionId"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "请求格式错误"})
		return
	}

	cid := models.DefaultWriteCollectionID
	if body.CollectionID > 0 {
		if _, err := getCollection(h.db, body.CollectionID); err == nil {
			cid = body.CollectionID
		}
	}

	word := strings.TrimSpace(body.Word)
	if word == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "单词不能为空"})
		return
	}

	existing, _ := getWordByText(h.db, word)
	if existing != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{
			"error": "already_exists", "word": word, "id": existing.ID,
			"collectionId": existing.CollectionID, "collectionName": h.collectionName(existing.CollectionID),
		})
		return
	}

	// 构造 AI 内容 JSON
	meaningJSON, _ := json.Marshal(map[string]any{
		"primary_meaning": body.PrimaryMeaning,
		"part_of_speech":  body.PartOfSpeech,
		"phonetic":        body.Phonetic,
		"english_def":     body.EnglishDef,
		"definitions":     body.Definitions,
	})
	examplesJSON, _ := json.Marshal(body.Examples)
	scenariosJSON, _ := json.Marshal(body.Scenarios)
	collocationsJSON, _ := json.Marshal(body.Collocations)

	// 评级
	var cefr, freqVal, rec string
	if body.CEFRLevel != "" {
		rt := freq.CEFRToRating(body.CEFRLevel)
		cefr, freqVal, rec = rt.CEFR, rt.Freq, rt.Rec
	}

	created, err := createWordWithAI(h.db, cid, word, strings.TrimSpace(body.Context),
		strings.TrimSpace(body.SourceURL), strings.TrimSpace(body.SourceTitle),
		string(meaningJSON), string(examplesJSON), string(scenariosJSON),
		body.MemoryTip, body.Etymology, string(collocationsJSON),
		cefr, freqVal, rec)
	if err != nil {
		slog.Error("创建单词失败", "err", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "保存失败"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{"id": created.ID, "word": created.Word, "collectionId": created.CollectionID})
}

func (h *WordHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	cid := int64(0)
	if wd, err := getWordByID(h.db, id); err == nil {
		cid = wd.CollectionID
	}

	if err := deleteWord(h.db, id); err != nil {
		http.Error(w, "删除失败", http.StatusInternalServerError)
		return
	}

	if isHTMX(r) {
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, listURL("/", cid, "", "", 1), http.StatusSeeOther)
}

func (h *WordHandler) GetAI(w http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	word, err := getWordByID(h.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "查询失败", http.StatusInternalServerError)
		return
	}

	// ?refresh=1 强制重新生成
	if r.URL.Query().Get("refresh") == "1" {
		word.AIGeneratedAt = 0
		word.AIMeaning = ""
	}

	exp, err := EnsureAI(h.db, word)
	if err != nil {
		slog.Error("AI 生成失败", "word", word.Word, "err", err)
		h.r.Fragment(w, "ai_error", map[string]any{
			"WordID": word.ID,
			"Error":  err.Error(),
		})
		return
	}

	h.r.Fragment(w, "ai_explanation", map[string]any{"Word": word, "AI": exp, "ShowContextTranslation": true})
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func idFromPath(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}
