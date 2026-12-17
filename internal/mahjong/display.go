package mahjong

import (
	"fmt"
	"strings"
)

var chineseNumerals = [9]string{"一", "二", "三", "四", "五", "六", "七", "八", "九"}
var honorStrings = [7]string{"東", "南", "西", "北", "白", "發", "中"}
var tileUnicode = []string{
	"🀇", "🀈", "🀉", "🀊", "🀋", "🀌", "🀍", "🀎", "🀏",
	"🀙", "🀚", "🀛", "🀜", "🀝", "🀞", "🀟", "🀠", "🀡",
	"🀐", "🀑", "🀒", "🀓", "🀔", "🀕", "🀖", "🀗", "🀘",
	"🀀", "🀁", "🀂", "🀃", "🀆", "🀅", "🀄︎",
}

// TileString returns the Chinese name of a 0-33 tile type.
func TileString(tile34 int) string {
	switch {
	case tile34 >= 0 && tile34 < 9:
		return chineseNumerals[tile34] + "萬"
	case tile34 >= 9 && tile34 < 18:
		return chineseNumerals[tile34-9] + "饼"
	case tile34 >= 18 && tile34 < 27:
		return chineseNumerals[tile34-18] + "索"
	case tile34 >= 27 && tile34 < 34:
		return honorStrings[tile34-27]
	default:
		return fmt.Sprintf("?%d", tile34)
	}
}

// TenhouTileString returns the Chinese name of a 0-135 tile ID (including red fives).
func TenhouTileString(tileID int) string {
	switch tileID {
	case 16:
		return "赤五萬"
	case 52:
		return "赤五饼"
	case 88:
		return "赤五索"
	default:
		return TileString(tileID / 4)
	}
}

// TenhouTileUnicode returns a Unicode Mahjong tile glyph for a 0-135 tile ID.
func TenhouTileUnicode(tileID int) string {
	switch tileID {
	case 16:
		return "赤🀋"
	case 52:
		return "赤🀝"
	case 88:
		return "赤🀔"
	default:
		t := tileID / 4
		if t >= 0 && t < len(tileUnicode) {
			return tileUnicode[t]
		}
		return "?"
	}
}

// FormatTiles returns space-separated Chinese names for tile IDs.
func FormatTiles(tileIDs []int) string {
	parts := make([]string, len(tileIDs))
	for i, id := range tileIDs {
		parts[i] = TenhouTileString(id)
	}
	return strings.Join(parts, " ")
}

// ANSI color helpers matching mahjong/display.py.
func Yellow(s string) string  { return "\033[1;33m" + s + "\033[0m" }
func Green(s string) string   { return "\033[1;32m" + s + "\033[0m" }
func Red(s string) string     { return "\033[1;31m" + s + "\033[0m" }
func Blue(s string) string    { return "\033[1;34m" + s + "\033[0m" }
func Cyan(s string) string    { return "\033[1;36m" + s + "\033[0m" }
func Magenta(s string) string { return "\033[1;35m" + s + "\033[0m" }
