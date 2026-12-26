package v2ex

import "encoding/json"

// Envelope is the common response shape of V2EX API 2.0.
type Envelope struct {
	Success    *bool           `json:"success"`
	Message    string          `json:"message"`
	Result     json.RawMessage `json:"result"`
	Pagination *Pagination     `json:"pagination,omitempty"`
}

type Pagination struct {
	Pages   int `json:"pages"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

type MemberSummary struct {
	Username string `json:"username"`
}

type Notification struct {
	ID       int64         `json:"id"`
	MemberID int64         `json:"member_id"`
	Text     string        `json:"text"`
	Payload  *string       `json:"payload"`
	Created  int64         `json:"created"`
	Member   MemberSummary `json:"member"`
}

type Member struct {
	ID           int64   `json:"id"`
	Username     string  `json:"username"`
	Bio          *string `json:"bio"`
	Website      *string `json:"website"`
	GitHub       *string `json:"github"`
	Twitter      *string `json:"twitter"`
	PSN          *string `json:"psn"`
	BTC          *string `json:"btc"`
	Location     *string `json:"location"`
	Tagline      *string `json:"tagline"`
	URL          string  `json:"url"`
	Avatar       string  `json:"avatar"`
	AvatarNormal string  `json:"avatar_normal"`
	AvatarLarge  string  `json:"avatar_large"`
	Created      int64   `json:"created"`
	LastModified int64   `json:"last_modified"`
	Pro          int64   `json:"pro"`
	ProTier      int64   `json:"pro_tier"`
}

type Node struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Title        string `json:"title"`
	Header       string `json:"header"`
	Footer       string `json:"footer"`
	Avatar       string `json:"avatar"`
	URL          string `json:"url"`
	Topics       int    `json:"topics"`
	FounderID    int64  `json:"founder_id"`
	Created      int64  `json:"created"`
	LastModified int64  `json:"last_modified"`
}

type Supplement struct {
	ID      int64  `json:"id"`
	Content string `json:"content"`
	Created int64  `json:"created"`
}

type Topic struct {
	ID           int64        `json:"id"`
	Title        string       `json:"title"`
	Content      string       `json:"content"`
	URL          string       `json:"url"`
	Created      int64        `json:"created"`
	LastModified int64        `json:"last_modified"`
	LastTouched  int64        `json:"last_touched"`
	LastReplyBy  string       `json:"last_reply_by"`
	Replies      int          `json:"replies"`
	Stars        int          `json:"stars"`
	Thanks       int          `json:"thanks"`
	Member       *Member      `json:"member,omitempty"`
	Node         *Node        `json:"node,omitempty"`
	Supplements  []Supplement `json:"supplements,omitempty"`
}

type Reply struct {
	ID      int64  `json:"id"`
	Content string `json:"content"`
	Created int64  `json:"created"`
	Member  Member `json:"member"`
}

// TokenInfo describes a Personal Access Token. Numeric pointers keep text
// rendering resilient when the API omits optional fields.
type TokenInfo struct {
	Token       string `json:"token"`
	Scope       string `json:"scope"`
	Expiration  *int64 `json:"expiration"`
	GoodForDays *int64 `json:"good_for_days"`
	Created     *int64 `json:"created"`
	LastUsed    *int64 `json:"last_used"`
	TotalUsed   *int64 `json:"total_used"`
}
