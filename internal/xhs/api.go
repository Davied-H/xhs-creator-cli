package xhs

import (
	"context"
	"fmt"
	"net/http"
)

type AccountResponse struct {
	Code    int     `json:"code,omitempty"`
	Success bool    `json:"success"`
	Data    Account `json:"data"`
}

type Account struct {
	UserID          string   `json:"userId,omitempty"`
	UserName        string   `json:"userName,omitempty"`
	Nickname        string   `json:"nickname,omitempty"`
	RedID           string   `json:"redId,omitempty"`
	Role            string   `json:"role,omitempty"`
	Permissions     []string `json:"permissions,omitempty"`
	FansCount       int      `json:"fansCount,omitempty"`
	FollowCount     int      `json:"followCount,omitempty"`
	FavedCount      int      `json:"favedCount,omitempty"`
	PermissionCount int      `json:"permissionCount"`
}

type rawAccount struct {
	Code    int  `json:"code,omitempty"`
	Success bool `json:"success"`
	Data    struct {
		UserID      any      `json:"userId"`
		UserIDAlt   any      `json:"user_id"`
		UserName    string   `json:"userName"`
		Name        string   `json:"name"`
		Nickname    string   `json:"nickname"`
		RedID       string   `json:"redId"`
		RedNum      string   `json:"red_num"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
		FansCount   int      `json:"fans_count"`
		FollowCount int      `json:"follow_count"`
		FavedCount  int      `json:"faved_count"`
	} `json:"data"`
}

type NoteListResponse struct {
	Code    int    `json:"code"`
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Data    struct {
		Notes []Note `json:"notes"`
	} `json:"data"`
}

type Note struct {
	ID             string      `json:"id"`
	Title          string      `json:"title"`
	Type           string      `json:"type"`
	Time           string      `json:"time"`
	ViewCount      int         `json:"viewCount"`
	Likes          int         `json:"likes"`
	CommentsCount  int         `json:"commentsCount"`
	CollectedCount int         `json:"collectedCount"`
	SharedCount    int         `json:"sharedCount"`
	Images         []NoteImage `json:"images,omitempty"`
	PermissionCode int         `json:"permissionCode"`
	PermissionMsg  string      `json:"permissionMsg,omitempty"`
	TabStatus      int         `json:"tabStatus"`
	Sticky         bool        `json:"sticky"`
	Cocreate       bool        `json:"cocreate"`
}

type NoteImage struct {
	URL string `json:"url"`
}

type rawNoteListResponse struct {
	Code    int    `json:"code"`
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Data    struct {
		Notes []struct {
			ID             string      `json:"id"`
			DisplayTitle   string      `json:"display_title"`
			Title          string      `json:"title"`
			Type           string      `json:"type"`
			Time           string      `json:"time"`
			ViewCount      int         `json:"view_count"`
			Likes          int         `json:"likes"`
			CommentsCount  int         `json:"comments_count"`
			CollectedCount int         `json:"collected_count"`
			SharedCount    int         `json:"shared_count"`
			ImagesList     []NoteImage `json:"images_list"`
			PermissionCode int         `json:"permission_code"`
			PermissionMsg  string      `json:"permission_msg"`
			TabStatus      int         `json:"tab_status"`
			Sticky         bool        `json:"sticky"`
			Cocreate       bool        `json:"cocreate"`
		} `json:"notes"`
	} `json:"data"`
}

type TopicSearchResponse struct {
	Code    int     `json:"code"`
	Success bool    `json:"success"`
	Msg     string  `json:"msg"`
	Topics  []Topic `json:"topics"`
}

type Topic struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Link           string `json:"link,omitempty"`
	Type           string `json:"type,omitempty"`
	ViewNum        int64  `json:"viewNum,omitempty"`
	ViewNumText    string `json:"viewNumText,omitempty"`
	DiscussNum     string `json:"discussNum,omitempty"`
	DiscussNumDesc string `json:"discussNumDesc,omitempty"`
}

func (c *Client) Me(ctx context.Context) (*AccountResponse, error) {
	var raw rawAccount
	err := c.requestJSON(ctx, RequestSpec{
		Name:    "account:user-info",
		Method:  http.MethodGet,
		URL:     c.CreatorBaseURL + "/api/galaxy/user/info",
		Referer: c.CreatorBaseURL + "/new/home",
		Origin:  c.CreatorBaseURL,
	}, nil, &raw)
	if err != nil {
		return nil, err
	}
	account := Account{
		UserID:          stringifyID(raw.Data.UserID),
		UserName:        firstNonEmpty(raw.Data.UserName, raw.Data.Name, raw.Data.Nickname),
		Nickname:        firstNonEmpty(raw.Data.Nickname, raw.Data.UserName, raw.Data.Name),
		RedID:           firstNonEmpty(raw.Data.RedID, raw.Data.RedNum),
		Role:            raw.Data.Role,
		Permissions:     raw.Data.Permissions,
		FansCount:       raw.Data.FansCount,
		FollowCount:     raw.Data.FollowCount,
		FavedCount:      raw.Data.FavedCount,
		PermissionCount: len(raw.Data.Permissions),
	}
	if account.UserID == "" {
		account.UserID = stringifyID(raw.Data.UserIDAlt)
	}
	return &AccountResponse{Code: raw.Code, Success: raw.Success, Data: account}, nil
}

func (c *Client) NoteList(ctx context.Context, page int) (*NoteListResponse, error) {
	if page < 0 {
		page = 0
	}
	path := fmt.Sprintf("/api/galaxy/v2/creator/note/user/posted?tab=0&page=%d", page)
	var raw rawNoteListResponse
	err := c.requestJSON(ctx, RequestSpec{
		Name:     "note:list-posted",
		Method:   http.MethodGet,
		URL:      c.CreatorBaseURL + path,
		SignPath: path,
		Referer:  c.CreatorBaseURL + "/new/note-manager",
		Origin:   c.CreatorBaseURL,
		Signed:   true,
	}, nil, &raw)
	if err != nil {
		return nil, err
	}
	out := &NoteListResponse{Code: raw.Code, Success: raw.Success, Msg: raw.Msg}
	for _, item := range raw.Data.Notes {
		title := item.DisplayTitle
		if title == "" {
			title = item.Title
		}
		out.Data.Notes = append(out.Data.Notes, Note{
			ID:             item.ID,
			Title:          title,
			Type:           item.Type,
			Time:           item.Time,
			ViewCount:      item.ViewCount,
			Likes:          item.Likes,
			CommentsCount:  item.CommentsCount,
			CollectedCount: item.CollectedCount,
			SharedCount:    item.SharedCount,
			Images:         item.ImagesList,
			PermissionCode: item.PermissionCode,
			PermissionMsg:  item.PermissionMsg,
			TabStatus:      item.TabStatus,
			Sticky:         item.Sticky,
			Cocreate:       item.Cocreate,
		})
	}
	return out, nil
}

func (c *Client) TopicSearch(ctx context.Context, keyword, title, content string, limit int) (*TopicSearchResponse, error) {
	if limit <= 0 {
		limit = 20
	}
	payload := map[string]any{
		"keyword": keyword,
		"suggest_topic_request": map[string]any{
			"title": title,
			"desc":  content,
		},
		"page": map[string]any{
			"page_size": limit,
			"page":      1,
		},
	}
	var raw struct {
		Code    int    `json:"code"`
		Success bool   `json:"success"`
		Msg     string `json:"msg"`
		Data    struct {
			TopicInfoDTOs []rawTopic `json:"topic_info_dtos"`
			TopicDTOList  []rawTopic `json:"topic_dto_list"`
			Topics        []rawTopic `json:"topics"`
		} `json:"data"`
	}
	err := c.requestJSON(ctx, RequestSpec{
		Name:     "topic:search",
		Method:   http.MethodPost,
		URL:      c.EdithBaseURL + "/web_api/sns/v1/search/topic",
		SignPath: "/web_api/sns/v1/search/topic",
		Referer:  c.CreatorBaseURL + "/publish/publish?source=official",
		Origin:   c.CreatorBaseURL,
		Signed:   true,
	}, payload, &raw)
	if err != nil {
		return nil, err
	}
	topics := normalizeTopics(raw.Data.TopicInfoDTOs)
	if len(topics) == 0 {
		topics = normalizeTopics(raw.Data.TopicDTOList)
	}
	if len(topics) == 0 {
		topics = normalizeTopics(raw.Data.Topics)
	}
	if limit > 0 && len(topics) > limit {
		topics = topics[:limit]
	}
	return &TopicSearchResponse{Code: raw.Code, Success: raw.Success, Msg: raw.Msg, Topics: topics}, nil
}

func (c *Client) TopicSuggest(ctx context.Context, title, content string, images []ImageUploadResult) (*TopicSearchResponse, error) {
	fileIDs := make([]string, 0, len(images))
	for _, image := range images {
		if image.FileID != "" {
			fileIDs = append(fileIDs, image.FileID)
		}
	}
	payload := map[string]any{
		"title":                  title,
		"desc":                   content,
		"file_ids":               fileIDs,
		"source":                 2,
		"topic_round_start_time": 0,
	}
	var raw struct {
		Code    int    `json:"code"`
		Success bool   `json:"success"`
		Msg     string `json:"msg"`
		Data    struct {
			Topics       []rawTopic `json:"topics"`
			TopicDTOList []rawTopic `json:"topic_dto_list"`
		} `json:"data"`
	}
	err := c.requestJSON(ctx, RequestSpec{
		Name:     "topic:suggest",
		Method:   http.MethodPost,
		URL:      c.CreatorBaseURL + "/api/galaxy/v2/creator/recommend/overt/topics",
		SignPath: "/api/galaxy/v2/creator/recommend/overt/topics",
		Referer:  c.CreatorBaseURL + "/publish/publish?source=official",
		Origin:   c.CreatorBaseURL,
		Signed:   true,
	}, payload, &raw)
	if err != nil {
		return nil, err
	}
	topics := normalizeTopics(raw.Data.Topics)
	if len(topics) == 0 {
		topics = normalizeTopics(raw.Data.TopicDTOList)
	}
	return &TopicSearchResponse{Code: raw.Code, Success: raw.Success, Msg: raw.Msg, Topics: topics}, nil
}

type rawTopic struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Link           string `json:"link"`
	Type           string `json:"type"`
	ViewNum        int64  `json:"view_num"`
	ViewNumCamel   int64  `json:"viewNum"`
	DiscussNum     string `json:"discuss_num"`
	DiscussNumDesc string `json:"discuss_num_desc"`
}

func normalizeTopics(raw []rawTopic) []Topic {
	out := make([]Topic, 0, len(raw))
	for _, item := range raw {
		viewNum := item.ViewNum
		if viewNum == 0 {
			viewNum = item.ViewNumCamel
		}
		out = append(out, Topic{
			ID:             item.ID,
			Name:           item.Name,
			Link:           item.Link,
			Type:           firstNonEmpty(item.Type, "topic"),
			ViewNum:        viewNum,
			ViewNumText:    formatCount(viewNum),
			DiscussNum:     item.DiscussNum,
			DiscussNumDesc: item.DiscussNumDesc,
		})
	}
	return out
}

func stringifyID(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return fmt.Sprintf("%.0f", v)
	default:
		return fmt.Sprint(v)
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func formatCount(value int64) string {
	if value <= 0 {
		return ""
	}
	return fmt.Sprint(value)
}
