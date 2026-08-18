package main

import (
	"reflect"
	"testing"
)

// TestThemeColorRolesInRange 回归测试：所有主题的每一个颜色语义角色，其饱和度(S)与亮度(L)
// 必须落在 [0,100]，否则 Shirei 的 HSLAColor 在 S>100 时会因中间量为负、uint8 回绕而把色相
// 整体错乱（曾导致粉色主题边框变金黄、橙色主题边框变粉红）。钳制逻辑在 hsl() 中。
// Regression test: every color role of every theme must keep saturation/lightness within
// [0,100]; otherwise Shirei's HSLAColor wraps a negative intermediate into the wrong hue.
func TestThemeColorRolesInRange(t *testing.T) {
	ids := enumerateThemes()
	if len(ids) == 0 {
		t.Fatal("no themes enumerated")
	}
	for _, id := range ids {
		d := themeDefOf(id)
		var th theme
		if d.Dark {
			th = buildDark(d)
		} else {
			th = buildLight(d)
		}
		v := reflect.ValueOf(th)
		typ := v.Type()
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.Type != reflect.TypeOf([4]float32{}) {
				continue // 跳过 Name 等非颜色字段 / skip non-color fields
			}
			c := v.Field(i).Interface().([4]float32)
			if c[1] < 0 || c[1] > 100 {
				t.Errorf("%s.%s saturation out of range: %.1f", id, f.Name, c[1])
			}
			if c[2] < 0 || c[2] > 100 {
				t.Errorf("%s.%s lightness out of range: %.1f", id, f.Name, c[2])
			}
		}
	}
}
