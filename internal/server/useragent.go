package server

import "strings"

// deviceName turns a browser's User-Agent into something a person
// recognises, such as "Safari on iPhone" or "Chrome on Windows". It's only
// a label: anything it can't tell is left out, and "" means it can't tell
// either.
func deviceName(ua string) string {
	has := func(s string) bool { return strings.Contains(ua, s) }
	var device string
	switch {
	case has("iPad"), has("Macintosh") && has("Mobile/"):
		// iPadOS asks for desktop sites, so says it's a Mac, but a mobile one.
		device = "iPad"
	case has("iPhone"):
		device = "iPhone"
	case has("Android") && has("Mobile"):
		device = "Android phone"
	case has("Android"):
		device = "Android tablet"
	case has("CrOS"):
		device = "Chromebook"
	case has("Windows"):
		device = "Windows"
	case has("Macintosh"), has("Mac OS X"):
		device = "Mac"
	case has("Linux"):
		device = "Linux"
	}
	var browser string
	switch {
	case has("Edg/"), has("EdgiOS/"), has("EdgA/"):
		browser = "Edge"
	case has("OPR/"):
		browser = "Opera"
	case has("SamsungBrowser/"):
		browser = "Samsung Internet"
	case has("Firefox/"), has("FxiOS/"):
		browser = "Firefox"
	case has("CriOS/"), has("Chrome/"):
		browser = "Chrome"
	case has("Safari/"), device == "iPhone", device == "iPad":
		browser = "Safari"
	}
	switch {
	case browser != "" && device != "":
		return browser + " on " + device
	case device != "":
		return device
	}
	return browser
}
