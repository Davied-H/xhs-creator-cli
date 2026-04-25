package xhs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
)

type Manifest struct {
	Title      string          `json:"title"`
	Content    string          `json:"content"`
	Images     []string        `json:"images"`
	Topics     []string        `json:"topics,omitempty"`
	TopicIDs   []ManifestTopic `json:"topicIds,omitempty"`
	Visibility string          `json:"visibility,omitempty"`
	Copyable   *bool           `json:"copyable,omitempty"`
}

type ManifestTopic struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Link string `json:"link,omitempty"`
}

type PublishPreview struct {
	Title      string          `json:"title"`
	Content    string          `json:"content"`
	Images     []ImageFileInfo `json:"images"`
	Topics     []string        `json:"topics,omitempty"`
	TopicIDs   []ManifestTopic `json:"topicIds,omitempty"`
	Visibility string          `json:"visibility"`
	Copyable   bool            `json:"copyable"`
	WouldPost  bool            `json:"wouldPost"`
}

type PublishResult struct {
	Success             bool                `json:"success"`
	Msg                 string              `json:"msg"`
	NoteID              string              `json:"noteId"`
	ShareLink           string              `json:"shareLink"`
	Score               int                 `json:"score"`
	UploadedImages      []ImageUploadResult `json:"uploadedImages"`
	ResolvedTopics      []Topic             `json:"resolvedTopics,omitempty"`
	BusinessBindResults []any               `json:"businessBindResults,omitempty"`
}

type PublishResponse struct {
	Result  int    `json:"result"`
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Data    struct {
		ID    string `json:"id"`
		Score int    `json:"score"`
	} `json:"data"`
	ShareLink           string `json:"share_link"`
	BusinessBindResults []any  `json:"business_bind_results"`
}

type TopicResolveError struct {
	Name       string  `json:"name"`
	Candidates []Topic `json:"candidates"`
}

func (e *TopicResolveError) Error() string {
	names := make([]string, 0, len(e.Candidates))
	for _, candidate := range e.Candidates {
		if candidate.Name != "" {
			names = append(names, candidate.Name)
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("未找到精确匹配的话题：%s", e.Name)
	}
	return fmt.Sprintf("未找到精确匹配的话题：%s；候选：%s", e.Name, strings.Join(names, ", "))
}

func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 manifest 失败: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("解析 manifest JSON 失败: %w", err)
	}
	return &manifest, nil
}

func (m Manifest) CopyableValue() bool {
	if m.Copyable == nil {
		return true
	}
	return *m.Copyable
}

func (m Manifest) VisibilityValue() string {
	if m.Visibility == "" {
		return "public"
	}
	return m.Visibility
}

func (m Manifest) Validate() error {
	title := strings.TrimSpace(m.Title)
	content := strings.TrimSpace(m.Content)
	if title == "" {
		return fmt.Errorf("标题不能为空")
	}
	if content == "" {
		return fmt.Errorf("正文不能为空")
	}
	if len([]rune(title)) > 20 {
		return fmt.Errorf("标题最多 20 个字符")
	}
	if len([]rune(content)) > 1000 {
		return fmt.Errorf("正文最多 1000 个字符")
	}
	if len(m.Images) == 0 {
		return fmt.Errorf("至少需要一张图片")
	}
	if m.VisibilityValue() != "public" {
		return fmt.Errorf("首版只支持 public 可见性")
	}
	if !m.CopyableValue() {
		return fmt.Errorf("首版只支持允许正文复制")
	}
	for _, topic := range m.TopicIDs {
		if strings.TrimSpace(topic.ID) == "" || strings.TrimSpace(topic.Name) == "" {
			return fmt.Errorf("topicIds 中 id 和 name 都不能为空")
		}
	}
	return nil
}

func (m Manifest) Preview() (*PublishPreview, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	images := make([]ImageFileInfo, 0, len(m.Images))
	for _, path := range m.Images {
		info, err := InspectImage(path)
		if err != nil {
			return nil, err
		}
		images = append(images, info)
	}
	return &PublishPreview{
		Title:      m.Title,
		Content:    m.Content,
		Images:     images,
		Topics:     m.Topics,
		TopicIDs:   m.TopicIDs,
		Visibility: m.VisibilityValue(),
		Copyable:   m.CopyableValue(),
		WouldPost:  false,
	}, nil
}

func (c *Client) PublishImage(ctx context.Context, manifest Manifest) (*PublishResult, error) {
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	resolved, err := c.ResolveTopics(ctx, manifest.Title, manifest.Content, manifest.Topics, manifest.TopicIDs)
	if err != nil {
		return nil, err
	}
	uploads, err := c.UploadImages(ctx, manifest.Images)
	if err != nil {
		return nil, err
	}
	payload, err := BuildPublishPayload(manifest, uploads, resolved)
	if err != nil {
		return nil, err
	}
	var out PublishResponse
	if err := c.requestJSON(ctx, RequestSpec{
		Name:     "publish:image",
		Method:   http.MethodPost,
		URL:      c.EdithBaseURL + "/web_api/sns/v2/note",
		SignPath: "/web_api/sns/v2/note",
		Referer:  c.CreatorBaseURL + "/publish/publish?source=official",
		Origin:   c.CreatorBaseURL,
		Signed:   true,
	}, payload, &out); err != nil {
		return nil, err
	}
	return &PublishResult{
		Success:             out.Success,
		Msg:                 out.Msg,
		NoteID:              out.Data.ID,
		ShareLink:           out.ShareLink,
		Score:               out.Data.Score,
		UploadedImages:      uploads,
		ResolvedTopics:      resolved,
		BusinessBindResults: out.BusinessBindResults,
	}, nil
}

func (c *Client) ResolveTopics(ctx context.Context, title, content string, names []string, ids []ManifestTopic) ([]Topic, error) {
	out := make([]Topic, 0, len(names)+len(ids))
	seen := map[string]bool{}
	for _, topic := range ids {
		t := Topic{ID: strings.TrimSpace(topic.ID), Name: strings.TrimSpace(topic.Name), Link: topic.Link, Type: "topic"}
		key := t.ID + "\x00" + t.Name
		if t.ID == "" || t.Name == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		res, err := c.TopicSearch(ctx, name, title, content, 10)
		if err != nil {
			return nil, err
		}
		var exact *Topic
		for _, candidate := range res.Topics {
			if candidate.Name == name {
				item := candidate
				exact = &item
				break
			}
		}
		if exact == nil {
			return nil, &TopicResolveError{Name: name, Candidates: res.Topics}
		}
		key := exact.ID + "\x00" + exact.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, *exact)
	}
	return out, nil
}

func BuildPublishPayload(manifest Manifest, images []ImageUploadResult, topics []Topic) (map[string]any, error) {
	if len(images) == 0 {
		return nil, fmt.Errorf("缺少已上传图片")
	}
	desc := descWithTopicMarkers(manifest.Content, topics)
	hashTags := make([]map[string]any, 0, len(topics))
	for _, topic := range topics {
		item := map[string]any{
			"id":   topic.ID,
			"name": topic.Name,
			"type": "topic",
		}
		if topic.Link != "" {
			item["link"] = topic.Link
		}
		hashTags = append(hashTags, item)
	}
	imageItems := make([]map[string]any, 0, len(images))
	for _, image := range images {
		imageItems = append(imageItems, map[string]any{
			"file_id": image.FileID,
			"width":   image.Width,
			"height":  image.Height,
			"metadata": map[string]any{
				"source": -1,
			},
			"stickers": map[string]any{
				"version":  2,
				"floating": []any{},
			},
			"extra_info_json": imageExtraInfo(image),
		})
	}
	source := map[string]any{
		"type": "web",
		"ids":  "",
		"extraInfo": map[string]any{
			"subType":  "official",
			"systemId": "web",
		},
	}
	sourceJSON, _ := json.Marshal(source)
	businessBinds := map[string]any{
		"version":                  1,
		"noteId":                   0,
		"bizType":                  0,
		"noteOrderBind":            map[string]any{},
		"notePostTiming":           map[string]any{},
		"noteCollectionBind":       map[string]any{"id": ""},
		"noteSketchCollectionBind": map[string]any{"id": ""},
		"coProduceBind":            map[string]any{"enable": true},
		"noteCopyBind":             map[string]any{"copyable": true},
		"interactionPermissionBind": map[string]any{
			"commentPermission": 0,
		},
		"optionRelationList": []any{},
	}
	businessBindsJSON, _ := json.Marshal(businessBinds)
	capaTrace := map[string]any{
		"recommend_title": map[string]any{
			"recommend_title_id": "",
			"is_use":             3,
			"used_index":         -1,
		},
		"recommendTitle": []any{},
		"recommend_topics": map[string]any{
			"used": topicTraceItems(topics),
		},
	}
	capaTraceJSON, _ := json.Marshal(capaTrace)
	return map[string]any{
		"common": map[string]any{
			"type":           "normal",
			"note_id":        "",
			"source":         string(sourceJSON),
			"title":          manifest.Title,
			"desc":           desc,
			"ats":            []any{},
			"hash_tag":       hashTags,
			"business_binds": string(businessBindsJSON),
			"privacy_info": map[string]any{
				"op_type":  1,
				"type":     0,
				"user_ids": []any{},
			},
			"goods_info":      map[string]any{},
			"biz_relations":   []any{},
			"capa_trace_info": map[string]any{"contextJson": string(capaTraceJSON)},
		},
		"image_info": map[string]any{
			"images": imageItems,
		},
		"video_info": nil,
	}, nil
}

func descWithTopicMarkers(content string, topics []Topic) string {
	desc := strings.TrimSpace(content)
	markers := make([]string, 0, len(topics))
	for _, topic := range topics {
		if topic.Name == "" {
			continue
		}
		marker := fmt.Sprintf("#%s[话题]#", topic.Name)
		if !strings.Contains(desc, marker) {
			markers = append(markers, marker)
		}
	}
	if len(markers) == 0 {
		return desc
	}
	if desc == "" {
		return strings.Join(markers, " ")
	}
	return desc + "\n" + strings.Join(markers, " ")
}

func topicTraceItems(topics []Topic) []map[string]any {
	out := make([]map[string]any, 0, len(topics))
	for _, topic := range topics {
		out = append(out, map[string]any{
			"id":           topic.ID,
			"name":         topic.Name,
			"topic_source": "cli",
		})
	}
	return out
}
