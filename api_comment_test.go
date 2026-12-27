package pixivgo

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestIllustConversation(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/v3/illust/comments":
			if q.Get("illust_id") != "42" || q.Get("include_total_comments") != "true" {
				t.Error(q)
			}
			w.Write([]byte(`{"comments":[{"id":"17","user":null,"has_replies":true,"stamp":{"stamp_id":"301","stamp_url":"url"}}],"comment_access_control":0,"next_url":"https://app-api.pixiv.net/v3/illust/comments?offset=30"}`))
		case "/v2/illust/comment/replies":
			if q.Get("comment_id") != "17" || q.Get("offset") != "4" {
				t.Error(q)
			}
			w.Write([]byte(`{"comments":[{"id":99,"user":{"id":"5"},"parent_comment":{"id":17}}]}`))
		case "/v1/stamps":
			w.Write([]byte(`{"stamps":[{"stamp_id":301,"stamp_url":"url"}]}`))
		default:
			t.Error(r.URL.Path)
		}
	})
	p, err := c.IllustComments(t.Context(), IllustCommentsParams{IllustID: 42, IncludeTotalComments: Bool(true)})
	if err != nil || p.TotalComments != nil || p.CommentAccessControl.Closed() || len(p.Comments) != 1 || p.NextURL == nil {
		t.Fatalf("page %+v, %v", p, err)
	}
	row := p.Comments[0]
	if row.User != nil || !row.HasReplies || row.ID != 17 || row.Stamp.StampID != 301 {
		t.Fatal(row)
	}
	replies, err := c.IllustCommentReplies(t.Context(), IllustCommentRepliesParams{CommentID: 17, Offset: Int(4)})
	if err != nil || replies.CommentAccessControl != nil || replies.Comments[0].ParentComment.ID != 17 || replies.Comments[0].User.ID != 5 {
		t.Fatalf("replies %+v, %v", replies, err)
	}
	stamps, err := c.CommentStamps(t.Context())
	if err != nil || len(stamps.Stamps) != 1 || stamps.Stamps[0] != *row.Stamp {
		t.Fatal(stamps, err)
	}
}

func TestCommentAccess(t *testing.T) {
	for data, closed := range map[string]bool{`0`: false, `1`: true, `{"can_comment":false}`: false, `{"is_locked":true}`: true, `{"allow":false}`: true} {
		var a CommentAccessControl
		if err := json.Unmarshal([]byte(data), &a); err != nil || a.Closed() != closed {
			t.Errorf("%s: %+v %v", data, a, err)
		}
	}
}

func TestCommentWrites(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.ParseForm() != nil {
			t.Error("expected form")
		}
		switch r.URL.Path {
		case "/v1/illust/comment/add":
			if r.PostForm.Get("illust_id") != "42" {
				t.Error(r.PostForm)
			}
			if r.PostForm.Has("stamp_id") {
				if r.PostForm.Get("stamp_id") != "307" || r.PostForm.Get("parent_comment_id") != "7" || !r.PostForm.Has("comment") || r.PostForm.Get("comment") != "" {
					t.Error(r.PostForm)
				}
				w.Write([]byte(`{"comment_id":15}`))
			} else {
				if r.PostForm.Get("comment") != "猫 + 猫(heart)" || r.PostForm.Has("parent_comment_id") {
					t.Error(r.PostForm)
				}
				w.Write([]byte(`{"comment":{"id":"14"}}`))
			}
		case "/v1/illust/comment/delete":
			if r.PostForm.Get("comment_id") != "14" {
				t.Error(r.PostForm)
			}
			w.WriteHeader(204)
		default:
			t.Error(r.URL.Path)
		}
	})
	if id, err := c.IllustCommentAdd(t.Context(), IllustCommentAddParams{IllustID: 42, Comment: "猫 + 猫(heart)"}); id != 14 || err != nil {
		t.Fatal(id, err)
	}
	if id, err := c.IllustCommentAdd(t.Context(), IllustCommentAddParams{IllustID: 42, StampID: Int(307), ParentCommentID: Int(7)}); id != 15 || err != nil {
		t.Fatal(id, err)
	}
	if err := c.IllustCommentDelete(t.Context(), 14); err != nil {
		t.Fatal(err)
	}
}

func TestMixedCommentRejectedBeforeDispatch(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("mixed input reached upstream")
	})
	if _, err := c.IllustCommentAdd(t.Context(), IllustCommentAddParams{IllustID: 42, Comment: "Hi(heart)", StampID: Int(304)}); err == nil {
		t.Fatal("expected mixed text and stamp to be rejected")
	}
}

func TestCommentUncertainWrite(t *testing.T) {
	for _, code := range []int{200, 307, 401, 503} {
		c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/illust/comment/add" {
				t.Error("replayed write")
			}
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(code)
			w.Write([]byte(`{}`))
		})
		if id, err := c.IllustCommentAdd(t.Context(), IllustCommentAddParams{IllustID: 42, Comment: "!"}); id != 0 || err == nil {
			t.Fatal(code, id, err)
		}
	}
}
