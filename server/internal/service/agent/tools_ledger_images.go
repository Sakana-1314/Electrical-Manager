package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/file"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/ledger"
)

type ledgerImageSource struct {
	filename string
	mimeType string
	data     []byte
}

func ledgerImageIDs(r schema.LedgerItemRead) []string {
	ids := make([]string, len(r.Images))
	for i, img := range r.Images {
		ids[i] = img.ID
	}
	return ids
}

func ledgerImageSetMismatchError(r schema.LedgerItemRead) *ToolError {
	return toolErrorWithNext("IMAGE_SET_MISMATCH", "image_refs 必须恰好包含该台账当前的全部图片（不重复、不遗漏）",
		map[string]any{"images": ledgerImageViews(r)},
		nextAction("ledger_get_item", "查看当前图片引用后重试", map[string]any{"ref": encodeLedgerItemRef(r.ID)}))
}

func ledgerDecodeBase64Image(raw string) ([]byte, string, error) {
	data := strings.TrimSpace(raw)
	declaredType := ""
	if strings.HasPrefix(strings.ToLower(data), "data:") {
		head, body, ok := strings.Cut(data, ",")
		if !ok || !strings.Contains(strings.ToLower(head), ";base64") {
			return nil, "", &ToolError{Code: "VALIDATION_ERROR", Message: "data_base64 的 data URL 格式无效"}
		}
		declaredType = strings.TrimSpace(strings.Split(strings.TrimPrefix(strings.ToLower(head), "data:"), ";")[0])
		data = body
	}
	data = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, data)
	if data == "" {
		return nil, "", &ToolError{Code: "VALIDATION_ERROR", Message: "data_base64 不能为空"}
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		if decoded2, err2 := base64.RawStdEncoding.DecodeString(data); err2 == nil {
			decoded = decoded2
		} else {
			return nil, "", &ToolError{Code: "VALIDATION_ERROR", Message: "data_base64 不是有效的 Base64 内容"}
		}
	}
	if int64(len(decoded)) > config.S.MaxImageBytes {
		return nil, "", &ToolError{Code: "IMAGE_TOO_LARGE", Message: fmt.Sprintf("单张图片不能超过 %d MB", config.S.MaxImageBytes/(1024*1024))}
	}
	return decoded, declaredType, nil
}

func disallowedImageIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return true
	}
	// 运营商级 NAT（100.64.0.0/10）同样不应由服务端主动访问。
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}

func ledgerImageHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if disallowedImageIP(ip) {
				return fmt.Errorf("disallowed image host")
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("unsupported redirect scheme")
			}
			return nil
		},
	}
}

func ledgerFetchImageURL(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", &ToolError{Code: "VALIDATION_ERROR", Message: "source_url 必须是 http 或 https 图片地址"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", &ToolError{Code: "VALIDATION_ERROR", Message: "source_url 无效"}
	}
	req.Header.Set("User-Agent", "Electrical-Manager/1.0")
	resp, err := ledgerImageHTTPClient().Do(req)
	if err != nil {
		return nil, "", &ToolError{Code: "IMAGE_FETCH_FAILED", Message: "图片下载失败或地址不允许访问"}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", &ToolError{Code: "IMAGE_FETCH_FAILED", Message: fmt.Sprintf("图片下载失败（HTTP %d）", resp.StatusCode)}
	}
	if resp.ContentLength > config.S.MaxImageBytes {
		return nil, "", &ToolError{Code: "IMAGE_TOO_LARGE", Message: fmt.Sprintf("单张图片不能超过 %d MB", config.S.MaxImageBytes/(1024*1024))}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, config.S.MaxImageBytes+1))
	if err != nil {
		return nil, "", &ToolError{Code: "IMAGE_FETCH_FAILED", Message: "图片下载失败"}
	}
	if int64(len(data)) > config.S.MaxImageBytes {
		return nil, "", &ToolError{Code: "IMAGE_TOO_LARGE", Message: fmt.Sprintf("单张图片不能超过 %d MB", config.S.MaxImageBytes/(1024*1024))}
	}
	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" {
		name = ""
	}
	return data, name, nil
}

func ledgerReadImageSource(ctx context.Context, args ledgerAddImageArgs) (ledgerImageSource, error) {
	hasBase64 := args.DataBase64 != nil && strings.TrimSpace(*args.DataBase64) != ""
	hasURL := args.SourceURL != nil && strings.TrimSpace(*args.SourceURL) != ""
	if hasBase64 == hasURL {
		return ledgerImageSource{}, &ToolError{Code: "VALIDATION_ERROR", Message: "data_base64 与 source_url 必须且只能提供一个"}
	}
	var data []byte
	var detected, filename string
	if hasBase64 {
		var err error
		data, detected, err = ledgerDecodeBase64Image(*args.DataBase64)
		if err != nil {
			return ledgerImageSource{}, err
		}
	} else {
		var err error
		data, filename, err = ledgerFetchImageURL(ctx, *args.SourceURL)
		if err != nil {
			return ledgerImageSource{}, err
		}
	}
	mimeType := ""
	if args.MimeType != nil {
		mimeType = strings.ToLower(strings.TrimSpace(*args.MimeType))
	}
	if mimeType == "" {
		mimeType = detected
	}
	if mimeType == "" {
		mimeType = strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	}
	if !file.AcceptedTypes[mimeType] {
		return ledgerImageSource{}, &ToolError{Code: "INVALID_IMAGE_TYPE", Message: "仅支持 JPEG、PNG 或 WebP 图片"}
	}
	if args.Filename != nil && strings.TrimSpace(*args.Filename) != "" {
		filename = strings.TrimSpace(*args.Filename)
	}
	if filename == "" {
		filename = "image"
	}
	return ledgerImageSource{filename: filename, mimeType: mimeType, data: data}, nil
}

func ledgerAddItemImage(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerAddImageArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	source, err := ledgerReadImageSource(s.Ctx(), args)
	if err != nil {
		return nil, err
	}
	item, te := ledgerLoadItemForWrite(s, args.Ref, args.Version)
	if te != nil {
		return nil, te
	}
	if len(item.Images) >= ledgerImageLimit {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: fmt.Sprintf("一条台账最多 %d 张图片", ledgerImageLimit)}
	}
	saved, err := file.SaveImageInSession(s, source.filename, source.mimeType, bytes.NewReader(source.data))
	if err != nil {
		return nil, err
	}
	for _, img := range item.Images {
		if img.ID == saved.ID {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "该图片已挂在此台账上，未重复添加"}
		}
	}
	ids := append(ledgerImageIDs(item), saved.ID)
	updated, err := ledger.UpdateItem(s, item.ID, schema.LedgerItemUpdate{Version: args.Version, ImageIDs: &ids})
	if err != nil {
		return nil, err
	}
	result, err := ledgerItemSuccess(s, updated.ID, caller, "已为台账「"+updated.Name+"」添加图片")
	if err != nil {
		return nil, err
	}
	if itemView, ok := result["item"].(map[string]any); ok {
		if images, ok := itemView["images"].([]map[string]any); ok && len(images) > 0 {
			result["image_ref"] = images[len(images)-1]["image_ref"]
		}
	}
	return result, nil
}

func ledgerRemoveItemImage(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerRemoveImageArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	item, te := ledgerLoadItemForWrite(s, args.Ref, args.Version)
	if te != nil {
		return nil, te
	}
	fileID, te := decodeLedgerImageRef(args.ImageRef, item.ID)
	if te != nil {
		return nil, te
	}
	current := ledgerImageIDs(item)
	ids := make([]string, 0, len(current))
	found := false
	for _, id := range current {
		if id == fileID {
			found = true
			continue
		}
		ids = append(ids, id)
	}
	if !found {
		return nil, toolErrorWithNext("IMAGE_NOT_FOUND", "该图片不在当前台账上（可能已被移除或引用已过期）",
			map[string]any{"images": ledgerImageViews(item)},
			nextAction("ledger_get_item", "查看最新图片引用", map[string]any{"ref": args.Ref}))
	}
	updated, err := ledger.UpdateItem(s, item.ID, schema.LedgerItemUpdate{Version: args.Version, ImageIDs: &ids})
	if err != nil {
		return nil, err
	}
	return ledgerItemSuccess(s, updated.ID, caller, "已从台账「"+updated.Name+"」移除 1 张图片")
}

func ledgerReorderItemImages(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerReorderImagesArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	item, te := ledgerLoadItemForWrite(s, args.Ref, args.Version)
	if te != nil {
		return nil, te
	}
	current := ledgerImageIDs(item)
	if len(args.ImageRefs) != len(current) {
		return nil, ledgerImageSetMismatchError(item)
	}
	ordered := make([]string, 0, len(args.ImageRefs))
	seen := map[string]bool{}
	for _, ref := range args.ImageRefs {
		fileID, te := decodeLedgerImageRef(ref, item.ID)
		if te != nil {
			return nil, te
		}
		if seen[fileID] {
			return nil, ledgerImageSetMismatchError(item)
		}
		seen[fileID] = true
		ordered = append(ordered, fileID)
	}
	for _, id := range current {
		if !seen[id] {
			return nil, ledgerImageSetMismatchError(item)
		}
	}
	same := true
	for i := range current {
		if current[i] != ordered[i] {
			same = false
			break
		}
	}
	if same {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "图片顺序未发生变化"}
	}
	updated, err := ledger.UpdateItem(s, item.ID, schema.LedgerItemUpdate{Version: args.Version, ImageIDs: &ordered})
	if err != nil {
		return nil, err
	}
	return ledgerItemSuccess(s, updated.ID, caller, "已调整台账「"+updated.Name+"」的图片顺序")
}
