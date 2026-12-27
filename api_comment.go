package pixivgo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// IllustCommentsParams are the parameters for IllustComments.
type IllustCommentsParams struct {
	IllustID             int
	Offset               *int
	IncludeTotalComments *bool
	NoAuth               bool
}

// IllustComments returns comments on an illustration.
func (c *Client) IllustComments(ctx context.Context, params IllustCommentsParams) (*IllustCommentsResponse, error) {
	v := url.Values{"illust_id": {strconv.Itoa(params.IllustID)}}
	if params.Offset != nil {
		v.Set("offset", strconv.Itoa(*params.Offset))
	}
	if params.IncludeTotalComments != nil {
		v.Set("include_total_comments", formatBool(*params.IncludeTotalComments))
	}
	resp, err := c.doGet(ctx, "/v3/illust/comments", v, params.NoAuth)
	if err != nil {
		return nil, err
	}
	return parseComments(resp)
}

// CommentAccessControl preserves both the numeric and object forms. Personal
// posting permission is independent of the artwork's visibility setting.
type CommentAccessControl struct {
	Value      *int  `json:"-"`
	IsLocked   bool  `json:"is_locked,omitempty"`
	CanComment *bool `json:"can_comment,omitempty"`
	Allow      *bool `json:"allow,omitempty"`
}

func (a *CommentAccessControl) UnmarshalJSON(data []byte) error {
	type object CommentAccessControl
	var v object
	var err error
	if len(data) > 0 && data[0] == '{' {
		err = json.Unmarshal(data, &v)
	} else {
		err = json.Unmarshal(data, &v.Value)
	}
	*a = CommentAccessControl(v)
	return err
}

func (a CommentAccessControl) MarshalJSON() ([]byte, error) {
	if a.Value != nil {
		return json.Marshal(*a.Value)
	}
	type object CommentAccessControl
	return json.Marshal(object(a))
}

func (a *CommentAccessControl) Closed() bool {
	return a != nil && (a.IsLocked || a.Allow != nil && !*a.Allow || a.Value != nil && *a.Value == 1)
}

func parseComments(resp *http.Response) (*IllustCommentsResponse, error) {
	page, err := parseResponse[IllustCommentsResponse](resp)
	if err != nil {
		return nil, err
	}
	if page.Comments == nil && !page.CommentAccessControl.Closed() {
		return nil, &PixivError{Message: "missing comment list", StatusCode: resp.StatusCode}
	}
	return page, nil
}

type IllustCommentRepliesParams struct {
	CommentID int
	Offset    *int
}

// IllustCommentReplies returns one page of the specified comment's thread.
func (c *Client) IllustCommentReplies(ctx context.Context, params IllustCommentRepliesParams) (*IllustCommentsResponse, error) {
	v := url.Values{"comment_id": {strconv.Itoa(params.CommentID)}}
	if params.Offset != nil {
		v.Set("offset", strconv.Itoa(*params.Offset))
	}
	resp, err := c.doGet(ctx, "/v2/illust/comment/replies", v, false)
	if err != nil {
		return nil, err
	}
	return parseComments(resp)
}

// CommentStamps returns the available stamp catalog.
func (c *Client) CommentStamps(ctx context.Context) (*CommentStampsResponse, error) {
	resp, err := c.doGet(ctx, "/v1/stamps", nil, false)
	if err != nil {
		return nil, err
	}
	result, err := parseResponse[CommentStampsResponse](resp)
	if err == nil && result.Stamps == nil {
		return nil, &PixivError{Message: "missing stamp list", StatusCode: resp.StatusCode}
	}
	return result, err
}

// IllustCommentAddParams carries text (including inline emoji codes) or one
// standalone stamp. Reject mixed input instead of silently losing content.
type IllustCommentAddParams struct {
	IllustID        int
	Comment         string
	StampID         *int
	ParentCommentID *int
}

// postComment sends once. A 307 or 308 must never replay a public write.
func (c *Client) postComment(ctx context.Context, path string, form url.Values) (*http.Response, error) {
	client := c.Clone()
	hc := *client.httpClient
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.httpClient = &hc
	return client.doPost(ctx, path, form, false)
}

// IllustCommentAdd returns the ID assigned by Pixiv. A failed or incomplete
// response does not imply that it is safe to submit the comment again.
func (c *Client) IllustCommentAdd(ctx context.Context, p IllustCommentAddParams) (int, error) {
	if p.IllustID <= 0 || p.ParentCommentID != nil && *p.ParentCommentID <= 0 ||
		p.StampID != nil && (*p.StampID <= 0 || p.Comment != "") ||
		p.StampID == nil && strings.TrimSpace(p.Comment) == "" {
		return 0, errors.New("invalid comment parameters")
	}
	v := url.Values{"illust_id": {strconv.Itoa(p.IllustID)}, "comment": {p.Comment}}
	if p.StampID != nil {
		v.Set("stamp_id", strconv.Itoa(*p.StampID))
	}
	if p.ParentCommentID != nil {
		v.Set("parent_comment_id", strconv.Itoa(*p.ParentCommentID))
	}
	resp, err := c.postComment(ctx, "/v1/illust/comment/add", v)
	if err != nil {
		return 0, err
	}
	result, err := parseResponse[struct {
		CommentID *FlexInt `json:"comment_id"`
		Comment   *struct {
			ID FlexInt `json:"id"`
		} `json:"comment"`
	}](resp)
	if err != nil {
		return 0, err
	}
	if result.CommentID != nil && *result.CommentID > 0 {
		return result.CommentID.Int(), nil
	}
	if result.Comment != nil && result.Comment.ID > 0 {
		return result.Comment.ID.Int(), nil
	}
	return 0, &PixivError{Message: "missing comment ID", StatusCode: resp.StatusCode}
}

// IllustCommentDelete requests deletion by comment ID.
func (c *Client) IllustCommentDelete(ctx context.Context, commentID int) error {
	if commentID <= 0 {
		return errors.New("invalid comment ID")
	}
	resp, err := c.postComment(ctx, "/v1/illust/comment/delete", url.Values{"comment_id": {strconv.Itoa(commentID)}})
	if err != nil {
		return err
	}
	return checkResponse(resp)
}
