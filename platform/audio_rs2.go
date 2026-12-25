//go:build rs2

package platform

import "browser/platform/rs2"

// OpenAudio opens a playback stream of rs2's mixer. It returns an error
// wrapping ErrNoAudio without sound hardware (use headless.NewAudioStream
// then).
func OpenAudio(c AudioConfig) (AudioStream, error) {
	s, err := rs2.OpenAudio(c)
	if err != nil {
		return nil, err
	}
	return s, nil
}
