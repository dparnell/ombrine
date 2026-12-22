package jpeg

// Accurate integer inverse DCT, a port of the libjpeg "islow" algorithm
// (Loeffler/Ligtenberg/Moschytz with 13-bit fixed-point constants).

const (
	constBits = 13
	pass1Bits = 2

	fix0_298631336 = 2446
	fix0_390180644 = 3196
	fix0_541196100 = 4433
	fix0_765366865 = 6270
	fix0_899976223 = 7373
	fix1_175875602 = 9633
	fix1_501321110 = 12299
	fix1_847759065 = 15137
	fix1_961570560 = 16069
	fix2_053119869 = 16819
	fix2_562915447 = 20995
	fix3_072711026 = 25172
)

func clamp8(v int32) uint8 {
	if uint32(v) <= 255 {
		return uint8(v)
	}
	if v < 0 {
		return 0
	}
	return 255
}

// idct8x8 transforms the dequantized coefficients in blk (natural order)
// and writes 8 rows of 8 level-shifted, clamped samples to dst, rows
// stride bytes apart. dst must hold at least 7*stride+8 bytes.
func idct8x8(blk *[64]int32, dst []byte, stride int) {
	if stride < 8 || len(dst) < 7*stride+8 {
		return
	}
	var ws [64]int32

	// Pass 1: columns.
	for c := 0; c < 8; c++ {
		in := blk[c:]
		if in[8] == 0 && in[16] == 0 && in[24] == 0 && in[32] == 0 &&
			in[40] == 0 && in[48] == 0 && in[56] == 0 {
			dc := in[0] << pass1Bits
			for r := 0; r < 8; r++ {
				ws[r*8+c] = dc
			}
			continue
		}
		z2, z3 := in[16], in[48]
		z1 := (z2 + z3) * fix0_541196100
		tmp2 := z1 - z3*fix1_847759065
		tmp3 := z1 + z2*fix0_765366865
		z2, z3 = in[0], in[32]
		tmp0 := (z2 + z3) << constBits
		tmp1 := (z2 - z3) << constBits
		tmp10 := tmp0 + tmp3
		tmp13 := tmp0 - tmp3
		tmp11 := tmp1 + tmp2
		tmp12 := tmp1 - tmp2

		tmp0, tmp1, tmp2, tmp3 = in[56], in[40], in[24], in[8]
		z1 = tmp0 + tmp3
		z2 = tmp1 + tmp2
		z3 = tmp0 + tmp2
		z4 := tmp1 + tmp3
		z5 := (z3 + z4) * fix1_175875602
		tmp0 *= fix0_298631336
		tmp1 *= fix2_053119869
		tmp2 *= fix3_072711026
		tmp3 *= fix1_501321110
		z1 *= -fix0_899976223
		z2 *= -fix2_562915447
		z3 *= -fix1_961570560
		z4 *= -fix0_390180644
		z3 += z5
		z4 += z5
		tmp0 += z1 + z3
		tmp1 += z2 + z4
		tmp2 += z2 + z3
		tmp3 += z1 + z4

		const sh = constBits - pass1Bits
		const rnd = 1 << (sh - 1)
		ws[0*8+c] = (tmp10 + tmp3 + rnd) >> sh
		ws[7*8+c] = (tmp10 - tmp3 + rnd) >> sh
		ws[1*8+c] = (tmp11 + tmp2 + rnd) >> sh
		ws[6*8+c] = (tmp11 - tmp2 + rnd) >> sh
		ws[2*8+c] = (tmp12 + tmp1 + rnd) >> sh
		ws[5*8+c] = (tmp12 - tmp1 + rnd) >> sh
		ws[3*8+c] = (tmp13 + tmp0 + rnd) >> sh
		ws[4*8+c] = (tmp13 - tmp0 + rnd) >> sh
	}

	// Pass 2: rows.
	for r := 0; r < 8; r++ {
		w := ws[r*8 : r*8+8 : r*8+8]
		out := dst[r*stride : r*stride+8 : r*stride+8]
		if w[1] == 0 && w[2] == 0 && w[3] == 0 && w[4] == 0 && w[5] == 0 && w[6] == 0 && w[7] == 0 {
			const sh = pass1Bits + 3
			v := clamp8(((w[0] + 1<<(sh-1)) >> sh) + 128)
			out[0], out[1], out[2], out[3], out[4], out[5], out[6], out[7] = v, v, v, v, v, v, v, v
			continue
		}
		z2, z3 := w[2], w[6]
		z1 := (z2 + z3) * fix0_541196100
		tmp2 := z1 - z3*fix1_847759065
		tmp3 := z1 + z2*fix0_765366865
		tmp0 := (w[0] + w[4]) << constBits
		tmp1 := (w[0] - w[4]) << constBits
		tmp10 := tmp0 + tmp3
		tmp13 := tmp0 - tmp3
		tmp11 := tmp1 + tmp2
		tmp12 := tmp1 - tmp2

		tmp0, tmp1, tmp2, tmp3 = w[7], w[5], w[3], w[1]
		z1 = tmp0 + tmp3
		z2 = tmp1 + tmp2
		z3 = tmp0 + tmp2
		z4 := tmp1 + tmp3
		z5 := (z3 + z4) * fix1_175875602
		tmp0 *= fix0_298631336
		tmp1 *= fix2_053119869
		tmp2 *= fix3_072711026
		tmp3 *= fix1_501321110
		z1 *= -fix0_899976223
		z2 *= -fix2_562915447
		z3 *= -fix1_961570560
		z4 *= -fix0_390180644
		z3 += z5
		z4 += z5
		tmp0 += z1 + z3
		tmp1 += z2 + z4
		tmp2 += z2 + z3
		tmp3 += z1 + z4

		const sh = constBits + pass1Bits + 3
		const rnd = 1 << (sh - 1)
		out[0] = clamp8(((tmp10 + tmp3 + rnd) >> sh) + 128)
		out[7] = clamp8(((tmp10 - tmp3 + rnd) >> sh) + 128)
		out[1] = clamp8(((tmp11 + tmp2 + rnd) >> sh) + 128)
		out[6] = clamp8(((tmp11 - tmp2 + rnd) >> sh) + 128)
		out[2] = clamp8(((tmp12 + tmp1 + rnd) >> sh) + 128)
		out[5] = clamp8(((tmp12 - tmp1 + rnd) >> sh) + 128)
		out[3] = clamp8(((tmp13 + tmp0 + rnd) >> sh) + 128)
		out[4] = clamp8(((tmp13 - tmp0 + rnd) >> sh) + 128)
	}
}
