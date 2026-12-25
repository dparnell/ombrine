//go:build rs2

package rs2

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"browser/platform/internal/audiobuf"
	"browser/platform/internal/ptypes"
)

// Sound goes to rs2's mixer (RS2API 301 to 308), as 16-bit stereo.

var (
	rs2api         = syscall.NewLazyDLL("RS2API")
	rs2AudioOpen   = rs2api.NewProc("#301")
	rs2AudioWrite  = rs2api.NewProc("#302")
	rs2AudioPos    = rs2api.NewProc("#303")
	rs2AudioStop   = rs2api.NewProc("#305")
	rs2AudioClose  = rs2api.NewProc("#306")
	rs2AudioVolume = rs2api.NewProc("#307")
	rs2AudioPause  = rs2api.NewProc("#308")
)

const (
	mixerMaxRate = 96000
	// mixerAhead is how much sound waits in the mixer; the rest of the
	// latency asked for is in our ring.
	mixerAhead = 60 * time.Millisecond
	audioTick  = 10 * time.Millisecond
)

// AudioStream is a playback stream of the mixer.
type AudioStream struct {
	c     ptypes.AudioConfig
	ring  *audiobuf.Ring
	every int // of so many frames one is played, for rates the mixer lacks
	rate  int

	mu        sync.Mutex
	h         uintptr
	low       low
	submitted int64 // device frames given to the mixer
	lost      int64 // of these, thrown away by Flush
	played    int64
	seen      uint32
	paused    bool
	quit      chan struct{}
	quitOnce  sync.Once
	gone      chan struct{}
}

// OpenAudio opens a playback stream; an error wrapping ErrNoAudio means
// that there is no sound hardware.
func OpenAudio(c ptypes.AudioConfig) (*AudioStream, error) {
	if err := ptypes.ValidAudioConfig(c); err != nil {
		return nil, err
	}
	s := &AudioStream{c: c, every: 1, rate: c.SampleRate, quit: make(chan struct{}), gone: make(chan struct{})}
	if s.rate > mixerMaxRate {
		s.every = 2
		s.rate /= 2
	}
	if err := rs2AudioOpen.Find(); err != nil {
		return nil, fmt.Errorf("%w: %v", ptypes.ErrNoAudio, err)
	}
	if s.low = newLow(64 << 10); s.low.p == 0 {
		return nil, ptypes.ErrNoAudio
	}
	h := at[uint32](s.low.p, 0)
	if rc := u32(rs2AudioOpen, uintptr(s.rate), 2, 16, s.low.p); rc != 0 {
		s.low.free()
		return nil, fmt.Errorf("%w: SYS%d", ptypes.ErrNoAudio, rc)
	}
	s.h = uintptr(*h)
	s.ring = audiobuf.NewRing(c.Channels, audiobuf.Frames(audiobuf.ClampLatency(c.TargetLatency), c.SampleRate))
	go s.pump()
	return s, nil
}

// mix makes one stereo frame of f, whose channels are mask's.
func mix(f []float32, mask uint32) (l, r float32) {
	switch len(f) {
	case 1:
		return f[0], f[0]
	case 2:
		return f[0], f[1]
	}
	const half = 0.7071
	i := 0
	for bit := uint32(1); bit != 0 && i < len(f); bit <<= 1 {
		if mask&bit == 0 {
			continue
		}
		v := f[i]
		i++
		switch bit {
		case 1 << 0: // front left
			l += v
		case 1 << 1:
			r += v
		case 1 << 2: // centre
			l += v * half
			r += v * half
		case 1 << 3: // the bass loudspeaker's
		case 1 << 4, 1 << 9: // back and side left
			l += v * half
		case 1 << 5, 1 << 10:
			r += v * half
		case 1 << 8: // back centre
			l += v * half * half
			r += v * half * half
		}
	}
	return
}

func to16(v float32) int16 {
	switch {
	case !(v > -1): // (NaN too)
		if v != v {
			return 0
		}
		return -32767
	case v > 1:
		return 32767
	}
	return int16(v * 32767)
}

func (s *AudioStream) pump() {
	defer close(s.gone)
	ch, mask := s.c.Channels, s.c.EffectiveChannelMask()
	buf := make([]float32, max(1, s.rate/100)*s.every*ch)
	t := time.NewTicker(audioTick)
	defer t.Stop()
	for {
		s.mu.Lock()
		s.query()
		for !s.paused && time.Duration(s.queued())*time.Second/time.Duration(s.rate) < mixerAhead {
			n := s.ring.Read(buf) / ch / s.every
			if n == 0 {
				break
			}
			out := unsafe.Slice((*int16)(ptr(s.low.p)), n*2)
			for i := range n {
				l, r := mix(buf[i*s.every*ch:][:ch], mask)
				out[i*2], out[i*2+1] = to16(l), to16(r)
			}
			if rc := u32(rs2AudioWrite, s.h, s.low.p, uintptr(n*4)); rc != 0 {
				s.ring.Close(ptypes.ErrAudioLost)
				break
			}
			s.submitted += int64(n)
		}
		s.mu.Unlock()
		select {
		case <-s.quit:
			s.mu.Lock()
			rs2AudioStop.Call(s.h)
			rs2AudioClose.Call(s.h)
			s.h = 0
			s.low.free()
			s.mu.Unlock()
			return
		case <-t.C:
		}
	}
}

// query reads how far the mixer is (s.mu held).
func (s *AudioStream) query() {
	if s.h == 0 {
		return
	}
	p := at[uint32](s.low.p, 0)
	if u32(rs2AudioPos, s.h, s.low.p) == 0 {
		// It counts bytes in 32 bits; whole frames now, the rest later.
		d := (*p - s.seen) / 4
		s.seen += d * 4
		s.played += int64(d)
	}
}

func (s *AudioStream) queued() int64 { return max(0, s.submitted-s.lost-s.played) }

// Write implements AudioStream.
func (s *AudioStream) Write(p []float32) (int, error) { return s.ring.Write(p) }

// Writable implements AudioStream.
func (s *AudioStream) Writable() int { return s.ring.Writable() }

// Position implements AudioStream.
func (s *AudioStream) Position() (int64, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.query()
	return s.played * int64(s.every), time.Now()
}

// Latency implements AudioStream.
func (s *AudioStream) Latency() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.query()
	return audiobuf.Duration(int64(s.ring.Buffered())+s.queued()*int64(s.every), s.c.SampleRate)
}

func (s *AudioStream) pause(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ring.Err(); err != nil {
		return err
	}
	if on != s.paused && s.h != 0 {
		s.paused = on
		v := uintptr(0)
		if on {
			v = 1
		}
		rs2AudioPause.Call(s.h, v)
	}
	return nil
}

// Pause implements AudioStream.
func (s *AudioStream) Pause() error { return s.pause(true) }

// Resume implements AudioStream.
func (s *AudioStream) Resume() error { return s.pause(false) }

// Flush implements AudioStream.
func (s *AudioStream) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ring.Err(); err != nil {
		return err
	}
	s.ring.Discard()
	if s.h != 0 {
		rs2AudioStop.Call(s.h)
		s.query()
		s.lost += s.queued()
	}
	return nil
}

// Drain implements AudioStream.
func (s *AudioStream) Drain() error {
	if err := s.ring.WaitEmpty(); err != nil {
		return err
	}
	for {
		s.mu.Lock()
		s.query()
		left := s.queued()
		s.mu.Unlock()
		if left == 0 {
			return s.ring.Err()
		}
		select {
		case <-s.ring.Done():
			return s.ring.Err()
		case <-time.After(audioTick):
		}
	}
}

// Close implements AudioStream.
func (s *AudioStream) Close() error {
	s.ring.Close(ptypes.ErrAudioClosed)
	s.quitOnce.Do(func() { close(s.quit) })
	<-s.gone
	return nil
}

// Done implements AudioStream.
func (s *AudioStream) Done() <-chan struct{} { return s.ring.Done() }

// Err implements AudioStream.
func (s *AudioStream) Err() error { return s.ring.Err() }

// Config implements AudioStream.
func (s *AudioStream) Config() ptypes.AudioConfig { return s.c }
