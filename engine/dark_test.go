package engine

import (
	"testing"
)

func TestForcedDarkPage(t *testing.T) {
	tp := newTestPage(t, false, func(c *Config) { c.ForcedDark = true })
	tp.load(`data:text/html,<body style="background:%23fff;color:%23000;margin:0"><div style="height:2000px">text</div>`)
	img, err := tp.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(400, 300); c.R > 60 || c.G > 60 || c.B > 60 {
		t.Fatalf("forced dark page not dark: %v", c)
	}
	tp.SetForcedDark(false)
	tp.idle()
	img, _ = tp.Snapshot(false)
	if c := img.RGBAAt(400, 300); c.R != 255 || c.G != 255 || c.B != 255 {
		t.Fatalf("light page after turning dark mode off: %v", c)
	}
	tp.SetForcedDark(true)
	tp.idle()
	img, _ = tp.Snapshot(false)
	if c := img.RGBAAt(400, 300); c.R > 60 {
		t.Fatalf("dark mode not re-enabled: %v", c)
	}
	// pages with their own dark theme use it (prefers-color-scheme: dark)
	tp.load(`data:text/html,<style>body{background:%23fff} @media (prefers-color-scheme: dark){body{background:rgb(0,0,90)}}</style><body>x`)
	img, _ = tp.Snapshot(false)
	if c := img.RGBAAt(400, 300); c.R != 0 || c.G != 0 || c.B != 90 {
		t.Fatalf("page dark theme not used as is: %v", c)
	}
}
