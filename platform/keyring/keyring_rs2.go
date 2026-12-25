package keyring

func disabled() bool { return true }

// open: OS/2 has no store for passwords.
func open() (Protector, error) { return nil, ErrUnavailable }
