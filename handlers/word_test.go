package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"inkwell/db"
	"inkwell/models"
)

func newTestHandler(t *testing.T) *WordHandler {
	t.Helper()
	t.Chdir("..")
	database, err := db.Open(filepath.Join(t.TempDir(), "words.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return NewWordHandler(database, NewRenderer())
}

func TestListFiltersAndNavigation(t *testing.T) {
	h := newTestHandler(t)
	for i := 16; i >= 1; i-- {
		_, err := models.CreateWordWithAI(h.db, 2, fmt.Sprintf("entry%02d", i), "", "", "",
			`{"primary_meaning":"释义","definitions":[{"zh":"补充含义"}]}`, "[]", "[]", "", "", "[]", "B1", "中频", "建议掌握")
		if err != nil {
			t.Fatal(err)
		}
	}
	// 非法 JSON、本词库其他等级及其他词库不应影响筛选和页数。
	if _, err := h.db.Exec(`INSERT INTO words (word, collection_id, ai_meaning, rating_cefr)
		VALUES ('bad', 2, 'bad json', 'B1'), ('another', 2, '{"primary_meaning":"补充"}', 'A2'),
			('elsewhere', 1, '{"primary_meaning":"补充"}', 'B1')`); err != nil {
		t.Fatal(err)
	}
	q := url.QueryEscape("补充")
	target := "/?c=2&level=B1&q=" + q + "&sort=alpha"
	r := httptest.NewRequest("GET", target, nil)
	w := httptest.NewRecorder()
	h.List(w, r)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "找到 16 个单词") || !strings.Contains(body, "第 1 / 2 页") ||
		!strings.Contains(body, "entry01") || strings.Contains(body, "entry16") ||
		!strings.Contains(body, "level=B1&amp;page=2&amp;q="+q+"&amp;sort=alpha") {
		t.Fatalf("列表筛选或排序不符合预期，HTTP %d", w.Code)
	}

	r = httptest.NewRequest("GET", target+"&page=99", nil)
	r.Header.Set("HX-Request", "true")
	w = httptest.NewRecorder()
	h.List(w, r)
	body = w.Body.String()
	if !strings.Contains(body, "第 2 / 2 页") || !strings.Contains(body, "entry16") ||
		strings.Contains(body, "entry01") || strings.Contains(body, "<html") ||
		!strings.Contains(body, `id="word-count" hx-swap-oob="true">18`) {
		t.Fatalf("分页片段错误 %s", body)
	}

	r.Header.Set("HX-History-Restore-Request", "true")
	w = httptest.NewRecorder()
	h.List(w, r)
	if !strings.Contains(w.Body.String(), "<html") {
		t.Fatal("历史恢复应返回完整页面")
	}
}

func TestDetailCachedAndPending(t *testing.T) {
	h := newTestHandler(t)
	word, err := models.CreateWordWithAI(h.db, 2, "story", "A story.", "javascript:alert(1)", "",
		`{"primary_meaning":"故事","context_translation":"一个故事。"}`, "[]", "[]", "", "", "[]", "A1", "高频", "强烈推荐")
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(word.ID, 10)
	r := httptest.NewRequest("GET", "/words/"+id+"?c=3&level=A1&q=story&sort=alpha&page=2", nil)
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	h.Detail(w, r)
	body := w.Body.String()
	if !strings.Contains(body, `href="/?c=3&amp;level=A1&amp;page=2&amp;q=story&amp;sort=alpha"`) ||
		strings.Count(body, "一个故事。") != 1 || strings.Contains(body, "查看原文") ||
		strings.Contains(body, `hx-trigger="load"`) || !strings.Contains(body, ">故事</p>") {
		t.Fatalf("已缓存词条渲染错误 %s", body)
	}
	if _, err := h.db.Exec("UPDATE words SET ai_meaning = ''"); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	h.Detail(w, r)
	if !strings.Contains(w.Body.String(), `hx-trigger="load"`) {
		t.Fatal("未生成的解释应异步加载")
	}
}

func TestStarAndDelete(t *testing.T) {
	h := newTestHandler(t)
	word, err := models.CreateWord(h.db, 2, "example", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(word.ID, 10)
	mutate := func(method string, handler http.HandlerFunc) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/words/"+id, nil)
		r.SetPathValue("id", id)
		r.Header.Set("HX-Request", "true")
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %d %s", method, w.Code, w.Body.String())
		}
		return w
	}
	w := mutate("POST", h.Star)
	if !strings.Contains(w.Body.String(), `aria-pressed="true"`) {
		t.Fatal("应返回激活的星标")
	}
	w = httptest.NewRecorder()
	h.List(w, httptest.NewRequest("GET", "/?c=3", nil))
	if !strings.Contains(w.Body.String(), "/words/"+id+"?c=3") || strings.Contains(w.Body.String(), `id="add-dialog"`) {
		t.Fatal("星标视图应保留词库来源并隐藏收词入口")
	}
	if mutate("POST", h.Star).Header().Get("HX-Trigger-After-Swap") != "starRemoved" {
		t.Fatal("取消星标应触发列表刷新")
	}
	if mutate("DELETE", h.Delete).Header().Get("HX-Trigger") != "wordDeleted" {
		t.Fatal("删除词条应触发列表刷新")
	}
}

func TestQuickAdd(t *testing.T) {
	h := newTestHandler(t)
	form := url.Values{"word": {"  table  "}, "context": {"The table is round."}, "c": {"1"}}
	submit := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/words", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("HX-Request", "true")
		w := httptest.NewRecorder()
		h.Create(w, r)
		return w
	}
	w := submit()
	word, err := models.GetWordByText(h.db, "table")
	if err != nil {
		t.Fatal(err)
	}
	if word.Context != form.Get("context") || word.CollectionID != 1 ||
		w.Header().Get("HX-Redirect") != fmt.Sprintf("/words/%d", word.ID) {
		t.Fatal("收词应保存语境和词库并打开详情")
	}
	form.Set("word", "Table")
	form.Set("c", "2")
	w = submit()
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "NGSL") {
		t.Fatal("跨词库重复收词应提示原始词库")
	}
}
