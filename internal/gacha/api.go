package gacha

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	EndpointCSRF         = "https://ak.hypergryph.com/user"
	EndpointGrant        = "https://as.hypergryph.com/user/oauth2/v2/grant"
	EndpointBindingList  = "https://binding-api-account-prod.hypergryph.com/account/binding/v1/binding_list"
	EndpointU8Token      = "https://binding-api-account-prod.hypergryph.com/account/binding/v1/u8_token_by_uid"
	EndpointRoleLogin    = "https://ak.hypergryph.com/user/api/role/login"
	EndpointGachaCate    = "https://ak.hypergryph.com/user/api/inquiry/gacha/cate"
	EndpointGachaHistory = "https://ak.hypergryph.com/user/api/inquiry/gacha/history"

	AppCode                = "be36d44aa36bfb5b"
	BindingAppCode         = "arknights"
	BindingAppCodeBilibili = "arknights_bilibili"
	MaxPageSize            = 50
	Referer                = "https://ak.hypergryph.com/user/inquiryGacha"
	TokenHint              = "token 可能已失效，请重新登录 https://ak.hypergryph.com 后复制最新 token"
)

type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string { return e.Message }

type APIClient struct {
	HTTP *HTTPClient
}

func NewAPIClient(h *HTTPClient) *APIClient {
	if h == nil {
		h = NewHTTPClient(DefaultHTTPOptions())
	}
	return &APIClient{HTTP: h}
}

type bindingEntry struct {
	uid             string
	nickName        string
	isDefault       bool
	channelMasterID string
	appCode         string
}

var tokenErrorRe = regexp.MustCompile(`(?i)token|登录|失效|过期|unauthor`)

func isTokenError(code int, message string) bool {
	switch code {
	case 1001, 1002, 1003, 1004, 1010, 1011, 1012, 400, 401, 403:
		return true
	}
	return tokenErrorRe.MatchString(message)
}

func resolveChannel(e bindingEntry) Channel {
	if e.appCode == BindingAppCodeBilibili || strings.TrimSpace(e.channelMasterID) == "2" {
		return ChannelBilibili
	}
	return ChannelOfficial
}

func (a *APIClient) ListBindings(ctx context.Context, token string) ([]BindingOption, error) {
	normalized := strings.TrimSpace(token)
	if normalized == "" {
		return nil, &APIError{Code: -1, Message: "请先填写 token"}
	}
	a.openCSRFCookie(ctx)
	appToken, err := a.grantAppToken(ctx, normalized)
	if err != nil {
		return nil, err
	}
	entries, err := a.fetchBindingEntries(ctx, appToken)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, &APIError{Code: -1, Message: "该 token 下没有找到明日方舟角色，请先在 https://user.hypergryph.com/bindCharacters 绑定角色并设置默认角色"}
	}
	out := make([]BindingOption, 0, len(entries))
	for _, e := range entries {
		out = append(out, BindingOption{
			UID:       e.uid,
			NickName:  e.nickName,
			Channel:   resolveChannel(e),
			IsDefault: e.isDefault,
		})
	}
	return out, nil
}

func (a *APIClient) OpenSession(ctx context.Context, token, uid string, channel Channel) (RoleSession, error) {
	normalized := strings.TrimSpace(token)
	if normalized == "" {
		return RoleSession{}, &APIError{Code: -1, Message: "请先填写 token"}
	}
	a.openCSRFCookie(ctx)
	appToken, err := a.grantAppToken(ctx, normalized)
	if err != nil {
		return RoleSession{}, err
	}
	entries, err := a.fetchBindingEntries(ctx, appToken)
	if err != nil {
		return RoleSession{}, err
	}
	if len(entries) == 0 {
		return RoleSession{}, &APIError{Code: -1, Message: "该 token 下没有找到明日方舟角色，请先在 https://user.hypergryph.com/bindCharacters 绑定角色"}
	}

	var target *bindingEntry
	if uid != "" {
		for i := range entries {
			if entries[i].uid == uid {
				target = &entries[i]
				break
			}
		}
	}
	if target == nil {
		for i := range entries {
			if entries[i].isDefault {
				target = &entries[i]
				break
			}
		}
	}
	if target == nil {
		target = &entries[0]
	}

	u8Token, err := a.exchangeU8Token(ctx, appToken, target.uid)
	if err != nil {
		return RoleSession{}, err
	}
	if err := a.roleLogin(ctx, u8Token); err != nil {
		return RoleSession{}, err
	}

	nick := target.nickName
	if nick == "" {
		nick = fmt.Sprintf("博士 %s", target.uid)
	}
	ch := channel
	if ch == "" {
		ch = resolveChannel(*target)
	}

	return RoleSession{
		UID:      target.uid,
		NickName: nick,
		Channel:  ch,
		Token:    normalized,
		U8Token:  u8Token,
	}, nil
}

func (a *APIClient) openCSRFCookie(ctx context.Context) {
	_, _, _ = a.HTTP.Request(ctx, "GET", EndpointCSRF, map[string]string{
		"referer": "https://ak.hypergryph.com/",
		"accept":  "text/html,application/json",
	}, nil, 0)
}

func (a *APIClient) grantAppToken(ctx context.Context, token string) (string, error) {
	j, err := a.HTTP.PostJSON(ctx, EndpointGrant, map[string]any{
		"token":   token,
		"appCode": AppCode,
		"type":    1,
	}, map[string]string{
		"origin":  "https://ak.hypergryph.com",
		"referer": "https://ak.hypergryph.com/",
	})
	if err != nil {
		return "", err
	}
	if err := assertOK(j, "登录凭证校验失败", true); err != nil {
		return "", err
	}
	data, _ := j["data"].(map[string]any)
	appToken, _ := data["token"].(string)
	appToken = strings.TrimSpace(appToken)
	if appToken == "" {
		return "", &APIError{Code: -1, Message: "登录凭证校验失败：未返回 app token"}
	}
	return appToken, nil
}

func (a *APIClient) fetchBindingEntries(ctx context.Context, appToken string) ([]bindingEntry, error) {
	entries := make([]bindingEntry, 0)
	seen := make(map[string]bool)

	for _, appCode := range []string{BindingAppCode, BindingAppCodeBilibili} {
		params := url.Values{"token": {appToken}, "appCode": {appCode}}
		j, err := a.HTTP.GetJSON(ctx, EndpointBindingList+"?"+params.Encode(), map[string]string{
			"referer": "https://ak.hypergryph.com/",
		})
		if err != nil {
			return nil, err
		}
		if err := assertOK(j, "获取绑定角色失败", true); err != nil {
			return nil, err
		}
		data, _ := j["data"].(map[string]any)
		list, _ := data["list"].([]any)
		for _, item := range list {
			source, ok := item.(map[string]any)
			if !ok || source == nil {
				continue
			}
			var bindingList []any
			if bl, ok := source["bindingList"].([]any); ok {
				bindingList = bl
			} else if bl, ok := source["binding_list"].([]any); ok {
				bindingList = bl
			}
			for _, raw := range bindingList {
				binding, ok := raw.(map[string]any)
				if !ok || binding == nil {
					continue
				}
				uid := pickString(binding, "uid", "playerUid", "player_uid")
				if uid == "" || seen[uid] {
					continue
				}
				seen[uid] = true
				nick := pickString(binding, "nickName", "nick_name", "nickname", "name")
				if nick == "" {
					nick = pickString(source, "nickName", "nick_name")
				}
				entries = append(entries, bindingEntry{
					uid:             uid,
					nickName:        nick,
					isDefault:       pickBool(binding, "isDefault", "is_default"),
					channelMasterID: pickString(binding, "channelMasterId", "channel_master_id"),
					appCode:         appCode,
				})
			}
		}
		if len(entries) > 0 {
			break
		}
	}
	return entries, nil
}

func (a *APIClient) exchangeU8Token(ctx context.Context, appToken, uid string) (string, error) {
	j, err := a.HTTP.PostJSON(ctx, EndpointU8Token, map[string]any{
		"token": appToken,
		"uid":   uid,
	}, map[string]string{
		"referer": "https://ak.hypergryph.com/",
	})
	if err != nil {
		return "", err
	}
	if err := assertOK(j, "换取角色 token 失败", true); err != nil {
		return "", err
	}
	data, _ := j["data"].(map[string]any)
	u8, _ := data["token"].(string)
	u8 = strings.TrimSpace(u8)
	if u8 == "" {
		return "", &APIError{Code: -1, Message: "换取角色 token 失败：未返回 u8 token"}
	}
	return u8, nil
}

func (a *APIClient) roleLogin(ctx context.Context, u8Token string) error {
	j, err := a.HTTP.PostJSON(ctx, EndpointRoleLogin, map[string]any{
		"token":       u8Token,
		"source_from": "",
		"share_type":  "",
		"share_by":    "",
	}, map[string]string{
		"origin":  "https://ak.hypergryph.com",
		"referer": Referer,
	})
	if err != nil {
		return err
	}
	return assertOK(j, "角色登录失败", false)
}

func (a *APIClient) FetchCategories(ctx context.Context, session RoleSession) ([]Category, error) {
	j, err := a.HTTP.GetJSON(ctx, EndpointGachaCate, map[string]string{
		"x-role-token": session.U8Token,
		"referer":      Referer,
	})
	if err != nil {
		return nil, err
	}
	if err := assertOK(j, "获取卡池分类失败", true); err != nil {
		return nil, err
	}

	var list []any
	switch d := j["data"].(type) {
	case []any:
		list = d
	case map[string]any:
		if l, ok := d["list"].([]any); ok {
			list = l
		}
	}

	cats := make([]Category, 0, len(list))
	seen := make(map[string]bool)
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			continue
		}
		id := pickString(m, "id", "cateId", "category", "categoryId", "poolType")
		if id == "" || seen[id] {
			continue
		}
		name := pickString(m, "name", "cateName", "categoryName", "label", "title")
		if name == "" {
			name = id
		}
		seen[id] = true
		cats = append(cats, Category{ID: id, Name: name})
	}
	if len(cats) == 0 {
		for _, item := range list {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				t := strings.TrimSpace(s)
				cats = append(cats, Category{ID: t, Name: t})
			}
		}
	}
	return cats, nil
}

func (a *APIClient) FetchHistoryPage(ctx context.Context, session RoleSession, categoryID string, pageSize int, cursor *Cursor) (HistoryPage, error) {
	size := pageSize
	if size <= 0 {
		size = MaxPageSize
	}
	size = clampInt(size, 1, MaxPageSize)

	params := url.Values{
		"uid":      {session.UID},
		"category": {categoryID},
		"size":     {strconv.Itoa(size)},
	}
	if cursor != nil {
		params.Set("gachaTs", strconv.FormatInt(cursor.GachaTS, 10))
		params.Set("pos", strconv.Itoa(cursor.Pos))
	}

	j, err := a.HTTP.GetJSON(ctx, EndpointGachaHistory+"?"+params.Encode(), map[string]string{
		"x-role-token": session.U8Token,
		"referer":      Referer,
	})
	if err != nil {
		return HistoryPage{}, err
	}
	if err := assertOK(j, "获取寻访记录失败", true); err != nil {
		return HistoryPage{}, err
	}

	data, _ := j["data"].(map[string]any)
	list, _ := data["list"].([]any)
	records := make([]Record, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			continue
		}
		if r, ok := NormalizeRecord(m, categoryID); ok {
			records = append(records, r)
		}
	}
	hasMore := len(records) >= size
	if b, ok := data["hasMore"].(bool); ok {
		hasMore = b
	}
	return HistoryPage{Records: records, HasMore: hasMore, Raw: len(list)}, nil
}

func assertOK(j map[string]any, fallback string, requireData bool) error {
	code := 0
	if f, ok := j["code"].(float64); ok {
		code = int(f)
	}
	dataVal, dataExists := j["data"]
	hasData := dataExists && dataVal != nil
	if code == 0 && (!requireData || hasData) {
		return nil
	}

	message := ""
	if s, ok := j["msg"].(string); ok && strings.TrimSpace(s) != "" {
		message = s
	} else if s, ok := j["message"].(string); ok {
		message = s
	}
	message = strings.TrimSpace(message)

	if code == 0 {
		return &APIError{Code: 0, Message: fallback}
	}
	hint := ""
	if isTokenError(code, message) {
		hint = "（" + TokenHint + "）"
	}
	msg := message
	if msg == "" {
		msg = fallback
	}
	return &APIError{Code: code, Message: fmt.Sprintf("[%d] %s%s", code, msg, hint)}
}
