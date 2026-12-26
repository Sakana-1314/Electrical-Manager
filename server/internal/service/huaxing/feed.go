package huaxing

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/importjob"
)

// 微信小程序「数据周期性更新」的华星库存数据源。
//
// 微信客户端每 12 小时用 GET 拉取一次配置的下载地址（携带 appid / token / timestamp），
// 把整个响应体缓存到本地供小程序通过 wx.getBackgroundFetchData 读取；响应体上限 256KB。
// 华星库存约 4000 行，普通 JSON 超过 1.5MB，因此使用紧凑格式：
//   - 字符串列去重后排序，按 UTF-16 前缀做 front-coding（每项 1~3 字节前缀长度 + 后缀）；
//   - 索引 0 表示 null，其余索引指向字典；每行 10 列按字典大小决定位宽，连续位打包为 base64url；
//   - id 默认从 b 开始连续递增；不连续时在 i 中给出完整 id 列表。
//
// 字段顺序固定在 feedFields，格式版本为 1；小程序 utils/huaxing.js 按同一规则解码。

const (
	// FeedMaxBytes 微信客户端单次缓存的数据上限。
	FeedMaxBytes = 256 * 1024
	feedVersion  = 1
	// periodicTokenTTL 周期性更新令牌有效期：用户 7 天内使用过小程序才会触发拉取，
	// 小程序每次启动都会换取新令牌，30 天足够覆盖长期只靠后台更新的场景。
	periodicTokenTTL = 30 * 24 * time.Hour
)

var feedFields = []string{
	"first_inbound_date", "warehouse", "material_code", "name", "model_spec",
	"quantity", "unit_name", "purchaser", "purchase_department", "subitem_no_name",
}

// feedAlphabet 与小程序端一致：URL 安全 base64 字母表（无填充）。
const feedAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// prefixAlphabet 是 front-coding 前缀长度的安全单字节标记（JSON 无需转义的可见 ASCII，
// 共 92 个字符：33..126 去掉双引号与反斜杠）。前 91 个直接表示 0..90，
// 最后一个下标 91 作为转义符，后跟两个 base92 字符表示 91 + q*92 + r。
const prefixAlphabet = "!#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[]^_`abcdefghijklmnopqrstuvwxyz{|}~"

const (
	prefixDirectMax = 90
	prefixEscape    = 91
)

type feedPayload struct {
	V int        `json:"v"`
	B int64      `json:"b"`
	N int        `json:"n"`
	T string     `json:"t"`
	F []string   `json:"f"`
	D [][]string `json:"d"`
	R string     `json:"r"`
	I []int64    `json:"i,omitempty"`
}

type feedCell struct {
	value  string
	isNull bool
}

// feedValue 取某列规范化后的字符串值；数据库 NULL 返回 nil（空串保留，与 null 区分）。
func feedValue(row *model.HuaxingInventory, field int) *string {
	switch field {
	case 0:
		if row.FirstInboundDate == nil {
			return nil
		}
		v := row.FirstInboundDate.String()
		return &v
	case 1:
		return row.Warehouse
	case 2:
		return row.MaterialCode
	case 3:
		return row.Name
	case 4:
		return row.ModelSpec
	case 5:
		if row.Quantity == nil {
			return nil
		}
		v := row.Quantity.Normalized()
		return &v
	case 6:
		return row.UnitName
	case 7:
		return row.Purchaser
	case 8:
		return row.PurchaseDepartment
	case 9:
		return row.SubitemNoName
	}
	return nil
}

// utf16CommonPrefix 返回两个字符串在 UTF-16 码元上的公共前缀长度（与 JS String.slice 一致）；
// 若停在代理对的高位码元则回退一位，避免切出孤立的代理码元。
func utf16CommonPrefix(prev, cur []uint16) int {
	limit := len(prev)
	if len(cur) < limit {
		limit = len(cur)
	}
	n := 0
	for n < limit && prev[n] == cur[n] {
		n++
	}
	if n > 0 && n < len(cur) && cur[n-1] >= 0xD800 && cur[n-1] <= 0xDBFF {
		n--
	}
	return n
}

func encodePrefixLength(n int) string {
	if n <= prefixDirectMax {
		return string(prefixAlphabet[n])
	}
	x := n - (prefixEscape)
	return string([]byte{
		prefixAlphabet[prefixEscape],
		prefixAlphabet[x/len(prefixAlphabet)],
		prefixAlphabet[x%len(prefixAlphabet)],
	})
}

func encodeFrontCodedDict(values []string) []string {
	entries := make([]string, 0, len(values))
	var prev []uint16
	for _, value := range values {
		cur := utf16.Encode([]rune(value))
		n := utf16CommonPrefix(prev, cur)
		entries = append(entries, encodePrefixLength(n)+string(utf16.Decode(cur[n:])))
		prev = cur
	}
	return entries
}

// encodePeriodicFeed 把全量华星库存编码成 256KB 内的紧凑 JSON（无数据库依赖，便于单测）。
func encodePeriodicFeed(rows []model.HuaxingInventory, lastImportAt string) ([]byte, error) {
	n := len(rows)
	columns := make([][]feedCell, len(feedFields))
	dicts := make([][]string, len(feedFields))
	entries := make([][]string, len(feedFields))
	indexMaps := make([]map[string]int, len(feedFields))
	widths := make([]int, len(feedFields))

	for fi := range feedFields {
		cells := make([]feedCell, n)
		unique := map[string]struct{}{}
		for ri := range rows {
			value := feedValue(&rows[ri], fi)
			if value == nil {
				cells[ri] = feedCell{isNull: true}
				continue
			}
			cells[ri] = feedCell{value: *value}
			unique[*value] = struct{}{}
		}
		values := make([]string, 0, len(unique))
		for value := range unique {
			values = append(values, value)
		}
		sort.Strings(values)
		columns[fi] = cells
		dicts[fi] = values
		entries[fi] = encodeFrontCodedDict(values)

		index := make(map[string]int, len(values))
		for i, value := range values {
			// 索引 0 留给 null，字符串值从 1 开始。
			index[value] = i + 1
		}
		indexMaps[fi] = index

		width := 1
		for (1 << width) < len(values)+1 {
			width++
		}
		widths[fi] = width
	}

	var packed strings.Builder
	var acc uint64
	var bitCount uint
	for ri := 0; ri < n; ri++ {
		for fi := range feedFields {
			idx := 0
			if !columns[fi][ri].isNull {
				idx = indexMaps[fi][columns[fi][ri].value]
			}
			width := uint(widths[fi])
			acc = (acc << width) | uint64(idx)
			bitCount += width
			for bitCount >= 6 {
				bitCount -= 6
				packed.WriteByte(feedAlphabet[(acc>>bitCount)&63])
				acc &= (1 << bitCount) - 1
			}
		}
	}
	if bitCount > 0 {
		packed.WriteByte(feedAlphabet[(acc<<(6-bitCount))&63])
	}

	baseID := int64(0)
	contiguous := true
	for i := range rows {
		if i == 0 {
			baseID = rows[i].ID
			continue
		}
		if rows[i].ID != rows[i-1].ID+1 {
			contiguous = false
			break
		}
	}
	var ids []int64
	if !contiguous {
		ids = make([]int64, n)
		for i := range rows {
			ids[i] = rows[i].ID
		}
	}

	payload := feedPayload{
		V: feedVersion,
		B: baseID,
		N: n,
		T: lastImportAt,
		F: append([]string(nil), feedFields...),
		D: entries,
		R: packed.String(),
		I: ids,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// BuildPeriodicFeed 生成微信小程序周期性更新的华星库存数据体（GET 响应原文）。
func BuildPeriodicFeed(s *db.Session) ([]byte, error) {
	var rows []model.HuaxingInventory
	if err := s.Select(&rows, "SELECT "+model.ColsHuaxingInventory+" FROM huaxing_inventory ORDER BY id"); err != nil {
		return nil, err
	}
	last, err := importjob.LatestImportFinishedAt(s, JobType)
	if err != nil {
		return nil, err
	}
	lastImportAt := ""
	if last != nil {
		lastImportAt = jtype.NewUTC(*last).String()
	}
	body, err := encodePeriodicFeed(rows, lastImportAt)
	if err != nil {
		return nil, err
	}
	if len(body) > FeedMaxBytes {
		return nil, fmt.Errorf("华星库存周期性更新数据超过 256KB 上限（%d 字节）", len(body))
	}
	return body, nil
}

type periodicTokenPayload struct {
	UserID    int64 `json:"u"`
	ExpiresAt int64 `json:"e"`
}

func periodicTokenKey() []byte {
	mac := hmac.New(sha256.New, []byte(config.S.JWTSecret))
	mac.Write([]byte("electrical-manager:huaxing-periodic-token:v1"))
	return mac.Sum(nil)
}

// CreatePeriodicToken 为持有 huaxing:read 的用户签发周期性更新令牌；
// 令牌作为 wx.setBackgroundFetchToken 的值，由微信客户端在拉取数据时通过 token 查询参数带回。
func CreatePeriodicToken(userID int64, now time.Time) (string, time.Time) {
	expires := now.UTC().Add(periodicTokenTTL)
	raw, _ := json.Marshal(periodicTokenPayload{UserID: userID, ExpiresAt: expires.Unix()})
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, periodicTokenKey())
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, expires
}

// ValidatePeriodicToken 校验周期性更新令牌的签名、用途与有效期。
func ValidatePeriodicToken(token string, now time.Time) bool {
	token = strings.TrimSpace(token)
	payloadPart, sigPart, ok := strings.Cut(token, ".")
	if !ok || payloadPart == "" || sigPart == "" || strings.Contains(sigPart, ".") {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, periodicTokenKey())
	mac.Write([]byte(payloadPart))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return false
	}
	var payload periodicTokenPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	return payload.UserID > 0 && payload.ExpiresAt > now.Unix()
}
