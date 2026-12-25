package notify

// system: OS/2 has no notifications; the browser shows its own.
func system() Backend { return nil }
