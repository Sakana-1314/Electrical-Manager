package sharecard

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// 图片按 5:4 输出（微信转发卡片推荐比例）。
const (
	imageW = 900
	imageH = 720

	cardX = 36
	cardY = 36
	cardW = imageW - cardX*2
	cardH = imageH - cardY*2
	pad   = 52
)

var (
	colBg            = color.RGBA{242, 242, 247, 255}
	colCard          = color.RGBA{255, 255, 255, 255}
	colCardBorder    = color.RGBA{226, 226, 232, 255}
	colDivider       = color.RGBA{229, 229, 234, 255}
	colTextStrong    = color.RGBA{28, 28, 30, 255}
	colTextSecondary = color.RGBA{110, 110, 117, 255}
	colBrand         = color.RGBA{0, 113, 236, 255}
	colBrandTrack    = color.RGBA{229, 229, 234, 255}
	colSuccess       = color.RGBA{27, 122, 51, 255}
)

type tagPalette struct {
	bg color.RGBA
	fg color.RGBA
}

var tagPalettes = map[TagTheme]tagPalette{
	TagDefault: {bg: color.RGBA{242, 242, 247, 255}, fg: color.RGBA{99, 99, 102, 255}},
	TagPrimary: {bg: color.RGBA{234, 243, 255, 255}, fg: color.RGBA{0, 98, 206, 255}},
	TagSuccess: {bg: color.RGBA{233, 247, 236, 255}, fg: color.RGBA{20, 108, 46, 255}},
	TagWarning: {bg: color.RGBA{255, 243, 224, 255}, fg: color.RGBA{133, 71, 0, 255}},
	TagDanger:  {bg: color.RGBA{253, 236, 234, 255}, fg: color.RGBA{198, 40, 40, 255}},
}

//go:embed fonts/NotoSansSC-Regular.ttf fonts/NotoSansSC-Bold.ttf
var fontFS embed.FS

var (
	fontOnce    sync.Once
	fontErr     error
	regularFont *opentype.Font
	boldFont    *opentype.Font
	faceMu      sync.Mutex
	faceCache   = map[string]font.Face{}
)

func loadFonts() error {
	fontOnce.Do(func() {
		reg, err := fontFS.ReadFile("fonts/NotoSansSC-Regular.ttf")
		if err != nil {
			fontErr = err
			return
		}
		bold, err := fontFS.ReadFile("fonts/NotoSansSC-Bold.ttf")
		if err != nil {
			fontErr = err
			return
		}
		regularFont, fontErr = opentype.Parse(reg)
		if fontErr != nil {
			return
		}
		boldFont, fontErr = opentype.Parse(bold)
	})
	return fontErr
}

func faceFor(bold bool, size float64) (font.Face, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%t-%.2f", bold, size)
	faceMu.Lock()
	defer faceMu.Unlock()
	if face, ok := faceCache[key]; ok {
		return face, nil
	}
	src := regularFont
	if bold {
		src = boldFont
	}
	face, err := opentype.NewFace(src, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	faceCache[key] = face
	return face, nil
}

// Render 把卡片渲染为 900×720 PNG 字节。
func Render(card Card) ([]byte, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, imageW, imageH))
	fillRect(img, 0, 0, imageW, imageH, colBg)
	// 圆角卡片：先画描边色，再内缩 2px 画卡片底色，保证圆角边缘平滑。
	fillRoundRect(img, cardX, cardY, cardW, cardH, 34, colCardBorder)
	fillRoundRect(img, cardX+2, cardY+2, cardW-4, cardH-4, 32, colCard)

	left := float64(cardX + pad)
	right := float64(cardX + cardW - pad)
	contentW := right - left
	contentTop := float64(cardY + pad)
	contentBottom := float64(cardY + cardH - pad)

	hasFooter := len(card.Footer) > 0 || card.Progress != nil
	footerTop := contentBottom
	if hasFooter {
		footerTop = contentBottom - 164
	}

	y := contentTop
	if card.TopLine != "" || len(card.Tags) > 0 {
		tagsW, tagsH := measureTags(card.Tags)
		if card.TopLine != "" {
			face, _ := faceFor(false, 26)
			avail := contentW
			if tagsW > 0 {
				avail -= tagsW + 20
			}
			line := truncateToWidth(card.TopLine, face, avail)
			drawText(img, face, left, y+ascent(face), colTextSecondary, line)
		}
		if len(card.Tags) > 0 {
			drawTags(img, card.Tags, right-tagsW, y+(40-tagsH)/2)
		}
		y += math.Max(40, tagsH) + 16
	}

	if card.Title != "" || len(card.TitleTags) > 0 {
		tagsW, tagsH := measureTags(card.TitleTags)
		maxLines := card.TitleMaxLines
		if maxLines <= 0 {
			maxLines = 2
		}
		titleFace, _ := faceFor(true, 48)
		titleW := contentW
		if tagsW > 0 {
			titleW -= tagsW + 18
		}
		if hasFooter && titleW > 80 {
			// 按剩余垂直空间限制标题行数，避免与页脚重叠。
			lineH := 62.0
			availLines := int((footerTop - 16 - y) / lineH)
			if availLines < 1 {
				availLines = 1
			}
			if availLines < maxLines {
				maxLines = availLines
			}
		}
		lines := wrapText(card.Title, titleFace, titleW, maxLines)
		lineH := 62.0
		for i, line := range lines {
			drawText(img, titleFace, left, y+ascent(titleFace)+float64(i)*lineH, colTextStrong, line)
		}
		if len(card.TitleTags) > 0 {
			drawTags(img, card.TitleTags, right-tagsW, y+6)
		}
		titleH := float64(len(lines)) * lineH
		if tagsH > titleH {
			titleH = tagsH + 6
		}
		y += titleH + 6
	}

	if card.Subtitle != "" {
		face, _ := faceFor(false, 30)
		lines := wrapText(card.Subtitle, face, contentW, 2)
		lineH := 42.0
		for i, line := range lines {
			drawText(img, face, left, y+ascent(face)+float64(i)*lineH, colTextSecondary, line)
		}
		y += float64(len(lines))*lineH + 4
	}

	if card.Note != "" {
		face, _ := faceFor(false, 27)
		line := truncateToWidth(card.Note, face, contentW)
		drawText(img, face, left, y+ascent(face), colTextSecondary, line)
		y += 36
	}

	if len(card.MetaTags) > 0 || card.MetaNote != "" {
		y += 6
		tagsW, tagsH := measureTags(card.MetaTags)
		if len(card.MetaTags) > 0 {
			drawTags(img, card.MetaTags, left, y+(40-tagsH)/2)
		}
		if card.MetaNote != "" {
			face, _ := faceFor(false, 27)
			x := left
			if tagsW > 0 {
				x = left + tagsW + 14
			}
			line := truncateToWidth(card.MetaNote, face, right-x)
			drawText(img, face, x, y+(40-27)/2+ascent(face), colTextSecondary, line)
		}
		y += math.Max(40, tagsH)
	}

	if hasFooter {
		drawFooter(img, card, left, right, contentW, footerTop)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawFooter(img *image.RGBA, card Card, left, right, contentW, footerTop float64) {
	fillRoundRect(img, int(left), int(footerTop), int(contentW), 2, 1, colDivider)
	startY := footerTop + 30

	if card.Progress != nil {
		label := ""
		if len(card.Footer) > 0 {
			label = card.Footer[0].Label
		}
		labelFace, _ := faceFor(false, 26)
		if label != "" {
			drawText(img, labelFace, left, startY+ascent(labelFace), colTextSecondary, label)
		}
		progress := *card.Progress
		if progress < 0 {
			progress = 0
		}
		if progress > 100 {
			progress = 100
		}
		pct := fmt.Sprintf("%d%%", progress)
		pctW := textWidth(labelFace, pct)
		drawText(img, labelFace, right-pctW, startY+ascent(labelFace), colTextSecondary, pct)

		trackY := int(startY + 50)
		trackH := 14
		fillRoundRect(img, int(left), trackY, int(contentW), trackH, trackH/2, colBrandTrack)
		if progress > 0 {
			fillW := float64(contentW) * float64(progress) / 100
			minW := float64(trackH)
			if fillW < minW {
				fillW = minW
			}
			if fillW > contentW {
				fillW = contentW
			}
			fillColor := colBrand
			if progress >= 100 {
				fillColor = colSuccess
			}
			fillRoundRect(img, int(left), trackY, int(fillW+0.5), trackH, trackH/2, fillColor)
		}
		return
	}

	blocks := card.Footer
	if len(blocks) > 2 {
		blocks = blocks[:2]
	}
	halfGap := 20.0
	blockW := contentW
	if len(blocks) == 2 {
		blockW = (contentW - halfGap) / 2
	}
	for i, block := range blocks {
		x := left
		alignRight := false
		if len(blocks) == 2 && i == 1 {
			x = left + blockW + halfGap
			alignRight = true
		}
		labelFace, _ := faceFor(false, 26)
		if block.Label != "" {
			labelX := x
			if alignRight {
				labelX = x + blockW - textWidth(labelFace, block.Label)
			}
			drawText(img, labelFace, labelX, startY+ascent(labelFace), colTextSecondary, block.Label)
		}
		valueTop := startY + 40
		if block.Emphasis {
			drawEmphasisValue(img, block, x, blockW, valueTop, alignRight)
		} else {
			face, _ := faceFor(true, 32)
			lines := wrapText(block.Value, face, blockW, 2)
			lineH := 44.0
			for j, line := range lines {
				lineX := x
				if alignRight {
					lineX = x + blockW - textWidth(face, line)
				}
				drawText(img, face, lineX, valueTop+ascent(face)+float64(j)*lineH, colTextStrong, line)
			}
		}
	}
}

func drawEmphasisValue(img *image.RGBA, block FooterBlock, x, blockW, valueTop float64, alignRight bool) {
	value := block.Value
	if value == "" && block.Unit == "" {
		return
	}
	unit := block.Unit
	// 数值与单位作为一个整体右对齐 / 左对齐；数值过长时逐步缩小字号。
	size := 62.0
	for {
		valueFace, _ := faceFor(true, size)
		unitFace, _ := faceFor(false, 30)
		valueW := textWidth(valueFace, value)
		unitW := 0.0
		if unit != "" {
			unitW = 8 + textWidth(unitFace, unit)
		}
		if valueW+unitW <= blockW || size <= 34 {
			totalW := valueW + unitW
			startX := x
			if alignRight {
				startX = x + blockW - totalW
			}
			baseline := valueTop + ascent(valueFace) + (size-30)*0.15
			if value != "" {
				drawText(img, valueFace, startX, baseline, colTextStrong, value)
			}
			if unit != "" {
				unitX := startX + valueW + 8
				drawText(img, unitFace, unitX, baseline-2, colTextSecondary, unit)
			}
			return
		}
		size -= 4
	}
}

func measureTags(tags []Tag) (float64, float64) {
	if len(tags) == 0 {
		return 0, 0
	}
	face, err := faceFor(false, 24)
	if err != nil {
		return 0, 40
	}
	total := 0.0
	for i, tag := range tags {
		if i > 0 {
			total += 8
		}
		w := textWidth(face, tag.Text) + 2*14
		if w < 44 {
			w = 44
		}
		total += w
	}
	return total, 40
}

func drawTags(img *image.RGBA, tags []Tag, x, y float64) {
	if len(tags) == 0 {
		return
	}
	face, _ := faceFor(false, 24)
	curX := x
	for _, tag := range tags {
		palette, ok := tagPalettes[tag.Theme]
		if !ok {
			palette = tagPalettes[TagDefault]
		}
		w := textWidth(face, tag.Text) + 2*14
		if w < 44 {
			w = 44
		}
		fillRoundRect(img, int(curX), int(y), int(w+0.5), 40, 20, palette.bg)
		baseline := y + 20 + (ascent(face)-descent(face))/2
		drawText(img, face, curX+14, baseline, palette.fg, tag.Text)
		curX += w + 8
	}
}

// ---------------- 文本帮助函数 ----------------

func ascent(face font.Face) float64 {
	return float64(face.Metrics().Ascent) / 64
}

func descent(face font.Face) float64 {
	return float64(face.Metrics().Descent) / 64
}

func textWidth(face font.Face, text string) float64 {
	return float64(font.MeasureString(face, text)) / 64
}

func drawText(img *image.RGBA, face font.Face, x, baseline float64, c color.RGBA, text string) {
	if text == "" {
		return
	}
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(math.Round(x * 64)), Y: fixed.Int26_6(math.Round(baseline * 64))},
	}
	d.DrawString(text)
}

func truncateToWidth(text string, face font.Face, maxWidth float64) string {
	if maxWidth <= 0 {
		return ""
	}
	if textWidth(face, text) <= maxWidth {
		return text
	}
	ellipsis := "…"
	runes := []rune(text)
	for len(runes) > 0 {
		candidate := string(runes) + ellipsis
		if textWidth(face, candidate) <= maxWidth {
			return candidate
		}
		runes = runes[:len(runes)-1]
	}
	return ellipsis
}

func wrapText(text string, face font.Face, maxWidth float64, maxLines int) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if maxLines <= 0 {
		maxLines = 1
	}
	var lines []string
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for pi, para := range paragraphs {
		if para == "" {
			if pi > 0 && len(lines) > 0 {
				lines = append(lines, "")
			}
			continue
		}
		current := ""
		for _, r := range para {
			candidate := current + string(r)
			if current != "" && textWidth(face, candidate) > maxWidth {
				lines = append(lines, strings.TrimRight(current, " "))
				current = string(r)
				if current == " " {
					current = ""
				}
			} else {
				current = candidate
			}
		}
		if current != "" {
			lines = append(lines, strings.TrimRight(current, " "))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = truncateToWidth(lines[maxLines-1]+"…", face, maxWidth)
	}
	return lines
}

// ---------------- 像素绘制 ----------------

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	if x < 0 {
		w += x
		x = 0
	}
	if y < 0 {
		h += y
		y = 0
	}
	if x+w > img.Bounds().Dx() {
		w = img.Bounds().Dx() - x
	}
	if y+h > img.Bounds().Dy() {
		h = img.Bounds().Dy() - y
	}
	for py := y; py < y+h; py++ {
		row := img.Pix[py*img.Stride:]
		for px := x; px < x+w; px++ {
			off := px * 4
			row[off] = c.R
			row[off+1] = c.G
			row[off+2] = c.B
			row[off+3] = 255
		}
	}
}

func fillRoundRect(img *image.RGBA, x, y, w, h, r int, c color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	if r*2 > w {
		r = w / 2
	}
	if r*2 > h {
		r = h / 2
	}
	if r <= 0 {
		fillRect(img, x, y, w, h, c)
		return
	}
	rf := float64(r)
	x0, y0 := float64(x), float64(y)
	x1, y1 := float64(x+w), float64(y+h)
	innerLeft, innerRight := x0+rf, x1-rf
	innerTop, innerBottom := y0+rf, y1-rf
	minX := maxInt(x, 0)
	maxX := minInt(x+w, img.Bounds().Dx())
	minY := maxInt(y, 0)
	maxY := minInt(y+h, img.Bounds().Dy())
	for py := minY; py < maxY; py++ {
		fy := float64(py) + 0.5
		dy := 0.0
		if fy < innerTop {
			dy = innerTop - fy
		} else if fy > innerBottom {
			dy = fy - innerBottom
		}
		for px := minX; px < maxX; px++ {
			fx := float64(px) + 0.5
			dx := 0.0
			if fx < innerLeft {
				dx = innerLeft - fx
			} else if fx > innerRight {
				dx = fx - innerRight
			}
			cov := 1.0
			if dx > 0 && dy > 0 {
				dist := math.Hypot(dx, dy)
				cov = rf - dist + 0.5
				if cov < 0 {
					cov = 0
				} else if cov > 1 {
					cov = 1
				}
			}
			if cov > 0 {
				blendPixel(img, px, py, c, cov)
			}
		}
	}
}

func blendPixel(img *image.RGBA, x, y int, c color.RGBA, alpha float64) {
	if alpha >= 1 {
		off := y*img.Stride + x*4
		img.Pix[off] = c.R
		img.Pix[off+1] = c.G
		img.Pix[off+2] = c.B
		img.Pix[off+3] = 255
		return
	}
	off := y*img.Stride + x*4
	inv := 1 - alpha
	img.Pix[off] = uint8(math.Round(float64(img.Pix[off])*inv + float64(c.R)*alpha))
	img.Pix[off+1] = uint8(math.Round(float64(img.Pix[off+1])*inv + float64(c.G)*alpha))
	img.Pix[off+2] = uint8(math.Round(float64(img.Pix[off+2])*inv + float64(c.B)*alpha))
	img.Pix[off+3] = 255
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
