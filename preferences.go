package main

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
)

// Preferences are local to a device and independent of the rotating loopback port.
type Preferences struct {
	Theme    string
	TextSize string
	Compact  bool
	Quiet    bool
	Quality  string
}

func (p Preferences) valid() bool {
	return slices.Contains([]string{"", "large", "largest"}, p.TextSize) &&
		slices.Contains([]string{"system", "light", "dark"}, p.Theme) &&
		slices.Contains([]string{"auto", "native", "sharp", "smooth", "wan", "lite", "jpeg"}, p.Quality)
}
func (a *App) loadPreferences() {
	a.prefs = Preferences{Theme: "system", Quality: "auto"}
	data, err := os.ReadFile(a.path("preferences.json"))
	var p Preferences
	if err == nil && json.Unmarshal(data, &p) == nil && p.valid() {
		a.prefs = p
	}
}
func (a *App) savePreferences(w http.ResponseWriter, r *http.Request) {
	var p Preferences
	if !decode(r, &p) || !p.valid() {
		fail(w, "偏好设置无效", 400)
		return
	}
	a.Lock()
	defer a.Unlock()
	data, _ := json.Marshal(p)
	if writeAtomic(a.path("preferences.json"), data) != nil {
		fail(w, "无法保存偏好设置", 500)
		return
	}
	a.prefs = p
	reply(w, p)
}
