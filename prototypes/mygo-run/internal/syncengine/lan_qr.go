package syncengine

import (
	"errors"
	"fmt"
	"math"
)

// qrVersionSpec holds ISO/IEC 18004 capacity and error-correction parameters
// for a given QR version (1..12) and EC level (L or M).
type qrVersionSpec struct {
	version      int
	ecPerBlock   int
	g1Blocks     int
	g1DataWords  int
	g2Blocks     int
	g2DataWords  int
	totalData    int
	totalWords   int
	alignCenters []int
}

// qrECLevel identifies ISO/IEC 18004 error-correction level format bits.
type qrECLevel int

const (
	qrECL qrECLevel = 1 // format bits 01
	qrECM qrECLevel = 0 // format bits 00
)

var qrAlignmentCenters = [13][]int{
	{},
	{},
	{6, 18},
	{6, 22},
	{6, 26},
	{6, 30},
	{6, 34},
	{6, 22, 38},
	{6, 24, 42},
	{6, 26, 46},
	{6, 28, 50},
	{6, 30, 54},
	{6, 32, 58},
}

// ISO/IEC 18004 Table 9 EC block tables for Versions 1..12.
var qrSpecsM = []qrVersionSpec{
	{version: 1, ecPerBlock: 10, g1Blocks: 1, g1DataWords: 16, totalData: 16, totalWords: 26, alignCenters: qrAlignmentCenters[1]},
	{version: 2, ecPerBlock: 16, g1Blocks: 1, g1DataWords: 28, totalData: 28, totalWords: 44, alignCenters: qrAlignmentCenters[2]},
	{version: 3, ecPerBlock: 26, g1Blocks: 1, g1DataWords: 44, totalData: 44, totalWords: 70, alignCenters: qrAlignmentCenters[3]},
	{version: 4, ecPerBlock: 18, g1Blocks: 2, g1DataWords: 32, totalData: 64, totalWords: 100, alignCenters: qrAlignmentCenters[4]},
	{version: 5, ecPerBlock: 24, g1Blocks: 2, g1DataWords: 43, totalData: 86, totalWords: 134, alignCenters: qrAlignmentCenters[5]},
	{version: 6, ecPerBlock: 16, g1Blocks: 4, g1DataWords: 27, totalData: 108, totalWords: 172, alignCenters: qrAlignmentCenters[6]},
	{version: 7, ecPerBlock: 18, g1Blocks: 4, g1DataWords: 31, totalData: 124, totalWords: 196, alignCenters: qrAlignmentCenters[7]},
	{version: 8, ecPerBlock: 22, g1Blocks: 2, g1DataWords: 38, g2Blocks: 2, g2DataWords: 39, totalData: 154, totalWords: 242, alignCenters: qrAlignmentCenters[8]},
	{version: 9, ecPerBlock: 22, g1Blocks: 3, g1DataWords: 36, g2Blocks: 2, g2DataWords: 37, totalData: 182, totalWords: 292, alignCenters: qrAlignmentCenters[9]},
	{version: 10, ecPerBlock: 26, g1Blocks: 4, g1DataWords: 43, g2Blocks: 1, g2DataWords: 44, totalData: 216, totalWords: 346, alignCenters: qrAlignmentCenters[10]},
	{version: 11, ecPerBlock: 30, g1Blocks: 1, g1DataWords: 50, g2Blocks: 4, g2DataWords: 51, totalData: 254, totalWords: 404, alignCenters: qrAlignmentCenters[11]},
	{version: 12, ecPerBlock: 22, g1Blocks: 6, g1DataWords: 36, g2Blocks: 2, g2DataWords: 37, totalData: 290, totalWords: 466, alignCenters: qrAlignmentCenters[12]},
}

var qrSpecsL = []qrVersionSpec{
	{version: 1, ecPerBlock: 7, g1Blocks: 1, g1DataWords: 19, totalData: 19, totalWords: 26, alignCenters: qrAlignmentCenters[1]},
	{version: 2, ecPerBlock: 10, g1Blocks: 1, g1DataWords: 34, totalData: 34, totalWords: 44, alignCenters: qrAlignmentCenters[2]},
	{version: 3, ecPerBlock: 15, g1Blocks: 1, g1DataWords: 55, totalData: 55, totalWords: 70, alignCenters: qrAlignmentCenters[3]},
	{version: 4, ecPerBlock: 20, g1Blocks: 1, g1DataWords: 80, totalData: 80, totalWords: 100, alignCenters: qrAlignmentCenters[4]},
	{version: 5, ecPerBlock: 26, g1Blocks: 1, g1DataWords: 108, totalData: 108, totalWords: 134, alignCenters: qrAlignmentCenters[5]},
	{version: 6, ecPerBlock: 18, g1Blocks: 2, g1DataWords: 68, totalData: 136, totalWords: 172, alignCenters: qrAlignmentCenters[6]},
	{version: 7, ecPerBlock: 20, g1Blocks: 2, g1DataWords: 78, totalData: 156, totalWords: 196, alignCenters: qrAlignmentCenters[7]},
	{version: 8, ecPerBlock: 24, g1Blocks: 2, g1DataWords: 97, totalData: 194, totalWords: 242, alignCenters: qrAlignmentCenters[8]},
	{version: 9, ecPerBlock: 30, g1Blocks: 2, g1DataWords: 116, totalData: 232, totalWords: 292, alignCenters: qrAlignmentCenters[9]},
	{version: 10, ecPerBlock: 18, g1Blocks: 2, g1DataWords: 68, g2Blocks: 2, g2DataWords: 69, totalData: 274, totalWords: 346, alignCenters: qrAlignmentCenters[10]},
	{version: 11, ecPerBlock: 20, g1Blocks: 4, g1DataWords: 81, totalData: 324, totalWords: 404, alignCenters: qrAlignmentCenters[11]},
	{version: 12, ecPerBlock: 24, g1Blocks: 2, g1DataWords: 92, g2Blocks: 2, g2DataWords: 93, totalData: 370, totalWords: 466, alignCenters: qrAlignmentCenters[12]},
}

// EncodeQRMatrix encodes content as a standards-compliant ISO/IEC 18004 Byte-mode
// QR code matrix (Versions 1..12, preferring EC Level M and falling back to Level L
// if payload exceeds Level M capacity).
//
// The returned matrix is square of side `21 + 4*(version-1)` where `true` denotes
// a dark module and `false` denotes a light module. It intentionally excludes the
// 4-module quiet zone so UI renderers can apply their preferred margin cleanly.
func EncodeQRMatrix(content string) ([][]bool, error) {
	if content == "" {
		return nil, errors.New("qr: content must not be empty")
	}
	payload := []byte(content)
	spec, ecLevel, err := selectQRSpec(len(payload))
	if err != nil {
		return nil, err
	}

	dataCodewords, err := encodeQRByteData(payload, spec)
	if err != nil {
		return nil, err
	}
	allCodewords := interleaveQRBlocks(dataCodewords, spec)
	dataBits := bytesToBits(allCodewords)

	size := 21 + 4*(spec.version-1)
	base := makeQRGrid(size)
	isFunc := makeQRGrid(size)

	drawQRFunctionPatterns(base, isFunc, spec)
	placeQRDataBits(base, isFunc, dataBits)

	bestMask := 0
	bestPenalty := math.MaxInt
	var bestMatrix [][]bool
	for mask := 0; mask < 8; mask++ {
		cand := cloneQRGrid(base)
		applyQRMask(cand, isFunc, mask)
		drawQRFormatBits(cand, ecLevel, mask)
		p := qrPenaltyScore(cand)
		if p < bestPenalty {
			bestPenalty = p
			bestMask = mask
			bestMatrix = cand
		}
	}
	_ = bestMask
	return bestMatrix, nil
}

func selectQRSpec(byteLen int) (qrVersionSpec, qrECLevel, error) {
	for _, s := range qrSpecsM {
		if byteLen <= qrByteCapacity(s) {
			return s, qrECM, nil
		}
	}
	for _, s := range qrSpecsL {
		if byteLen <= qrByteCapacity(s) {
			return s, qrECL, nil
		}
	}
	return qrVersionSpec{}, qrECL, fmt.Errorf("qr: content length %d exceeds Version 12-L capacity (%d bytes)", byteLen, qrByteCapacity(qrSpecsL[len(qrSpecsL)-1]))
}

func qrCountBits(version int) int {
	if version <= 9 {
		return 8
	}
	return 16
}

func qrByteCapacity(s qrVersionSpec) int {
	headerBits := 4 + qrCountBits(s.version)
	return (s.totalData*8 - headerBits) / 8
}

type qrBitBuffer struct {
	bits []bool
}

func (b *qrBitBuffer) appendBits(val, count int) {
	for i := count - 1; i >= 0; i-- {
		b.bits = append(b.bits, ((val>>i)&1) != 0)
	}
}

func encodeQRByteData(payload []byte, spec qrVersionSpec) ([]byte, error) {
	if len(payload) > qrByteCapacity(spec) {
		return nil, fmt.Errorf("qr: payload too large for version %d", spec.version)
	}
	totalDataBits := spec.totalData * 8
	var buf qrBitBuffer
	buf.appendBits(0b0100, 4) // Byte mode indicator
	buf.appendBits(len(payload), qrCountBits(spec.version))
	for _, bt := range payload {
		buf.appendBits(int(bt), 8)
	}
	// Terminator (up to 4 zero bits)
	term := totalDataBits - len(buf.bits)
	if term > 4 {
		term = 4
	}
	buf.appendBits(0, term)
	// Align to byte boundary
	if rem := len(buf.bits) % 8; rem != 0 {
		buf.appendBits(0, 8-rem)
	}
	out := make([]byte, 0, spec.totalData)
	for i := 0; i < len(buf.bits); i += 8 {
		var bt byte
		for j := 0; j < 8; j++ {
			bt <<= 1
			if buf.bits[i+j] {
				bt |= 1
			}
		}
		out = append(out, bt)
	}
	padToggle := false
	for len(out) < spec.totalData {
		if !padToggle {
			out = append(out, 0xEC)
		} else {
			out = append(out, 0x11)
		}
		padToggle = !padToggle
	}
	return out, nil
}

func interleaveQRBlocks(data []byte, spec qrVersionSpec) []byte {
	numBlocks := spec.g1Blocks + spec.g2Blocks
	dataBlocks := make([][]byte, 0, numBlocks)
	ecBlocks := make([][]byte, 0, numBlocks)
	divisor := rsGeneratorPoly(spec.ecPerBlock)

	offset := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := data[offset : offset+spec.g1DataWords]
		offset += spec.g1DataWords
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsComputeRemainder(blk, divisor))
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := data[offset : offset+spec.g2DataWords]
		offset += spec.g2DataWords
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsComputeRemainder(blk, divisor))
	}

	maxDataLen := spec.g1DataWords
	if spec.g2DataWords > maxDataLen {
		maxDataLen = spec.g2DataWords
	}
	out := make([]byte, 0, spec.totalWords)
	for i := 0; i < maxDataLen; i++ {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for _, ec := range ecBlocks {
			out = append(out, ec[i])
		}
	}
	return out
}

// Reed-Solomon arithmetic over GF(2^8) with primitive polynomial 0x11D.
func gf256Mul(a, b byte) byte {
	var res byte
	for i := 0; i < 8; i++ {
		if (b & 1) != 0 {
			res ^= a
		}
		hi := (a & 0x80) != 0
		a <<= 1
		if hi {
			a ^= 0x1D
		}
		b >>= 1
	}
	return res
}

// rsGeneratorPoly computes the monic generator polynomial coefficients (excluding leading x^degree term).
func rsGeneratorPoly(degree int) []byte {
	result := make([]byte, degree)
	result[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			result[j] = gf256Mul(result[j], root)
			if j+1 < degree {
				result[j] ^= result[j+1]
			}
		}
		root = gf256Mul(root, 2)
	}
	return result
}

func rsComputeRemainder(data, divisor []byte) []byte {
	rem := make([]byte, len(divisor))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		for i, coeff := range divisor {
			rem[i] ^= gf256Mul(coeff, factor)
		}
	}
	return rem
}

func bytesToBits(data []byte) []bool {
	out := make([]bool, len(data)*8)
	idx := 0
	for _, b := range data {
		for i := 7; i >= 0; i-- {
			out[idx] = ((b >> i) & 1) != 0
			idx++
		}
	}
	return out
}

func makeQRGrid(size int) [][]bool {
	g := make([][]bool, size)
	for r := range g {
		g[r] = make([]bool, size)
	}
	return g
}

func cloneQRGrid(src [][]bool) [][]bool {
	dst := make([][]bool, len(src))
	for r := range src {
		dst[r] = make([]bool, len(src[r]))
		copy(dst[r], src[r])
	}
	return dst
}

func setFuncModule(grid, isFunc [][]bool, r, c int, dark bool) {
	if r < 0 || c < 0 || r >= len(grid) || c >= len(grid) {
		return
	}
	grid[r][c] = dark
	isFunc[r][c] = true
}

func drawQRFunctionPatterns(grid, isFunc [][]bool, spec qrVersionSpec) {
	size := len(grid)

	// Timing patterns
	for i := 0; i < size; i++ {
		dark := i%2 == 0
		setFuncModule(grid, isFunc, 6, i, dark)
		setFuncModule(grid, isFunc, i, 6, dark)
	}

	// Finder patterns + 1-module light separator
	drawFinder(grid, isFunc, 3, 3)
	drawFinder(grid, isFunc, 3, size-4)
	drawFinder(grid, isFunc, size-4, 3)

	// Alignment patterns
	centers := spec.alignCenters
	for i, r := range centers {
		for j, c := range centers {
			if (i == 0 && j == 0) ||
				(i == 0 && j == len(centers)-1) ||
				(i == len(centers)-1 && j == 0) {
				continue
			}
			drawAlignment(grid, isFunc, r, c)
		}
	}

	// Reserve format info modules
	for i := 0; i <= 5; i++ {
		setFuncModule(grid, isFunc, i, 8, false)
	}
	setFuncModule(grid, isFunc, 7, 8, false)
	setFuncModule(grid, isFunc, 8, 8, false)
	setFuncModule(grid, isFunc, 8, 7, false)
	for i := 9; i < 15; i++ {
		setFuncModule(grid, isFunc, 8, 14-i, false)
	}
	for i := 0; i < 8; i++ {
		setFuncModule(grid, isFunc, 8, size-1-i, false)
	}
	for i := 8; i < 15; i++ {
		setFuncModule(grid, isFunc, size-15+i, 8, false)
	}
	// Fixed dark module
	setFuncModule(grid, isFunc, size-8, 8, true)

	// Version information (Versions >= 7)
	if spec.version >= 7 {
		drawQRVersionBits(grid, isFunc, spec.version)
	}
}

func drawFinder(grid, isFunc [][]bool, cr, cc int) {
	for dr := -4; dr <= 4; dr++ {
		for dc := -4; dc <= 4; dc++ {
			dist := absInt(dr)
			if absInt(dc) > dist {
				dist = absInt(dc)
			}
			dark := dist != 2 && dist != 4
			setFuncModule(grid, isFunc, cr+dr, cc+dc, dark)
		}
	}
}

func drawAlignment(grid, isFunc [][]bool, cr, cc int) {
	for dr := -2; dr <= 2; dr++ {
		for dc := -2; dc <= 2; dc++ {
			dist := absInt(dr)
			if absInt(dc) > dist {
				dist = absInt(dc)
			}
			setFuncModule(grid, isFunc, cr+dr, cc+dc, dist != 1)
		}
	}
}

func drawQRVersionBits(grid, isFunc [][]bool, version int) {
	size := len(grid)
	rem := version
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (version << 12) | rem
	for i := 0; i < 18; i++ {
		dark := ((bits >> i) & 1) != 0
		a := size - 11 + i%3
		b := i / 3
		setFuncModule(grid, isFunc, a, b, dark)
		setFuncModule(grid, isFunc, b, a, dark)
	}
}

func drawQRFormatBits(grid [][]bool, ecLevel qrECLevel, mask int) {
	size := len(grid)
	data := (int(ecLevel) << 3) | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412

	// First copy around top-left finder (bit 0 at (0,8), bit 14 at (8,0)).
	for i := 0; i <= 5; i++ {
		grid[i][8] = ((bits >> i) & 1) != 0
	}
	grid[7][8] = ((bits >> 6) & 1) != 0
	grid[8][8] = ((bits >> 7) & 1) != 0
	grid[8][7] = ((bits >> 8) & 1) != 0
	for i := 9; i < 15; i++ {
		grid[8][14-i] = ((bits >> i) & 1) != 0
	}

	// Second copy around top-right and bottom-left finders.
	for i := 0; i < 8; i++ {
		grid[8][size-1-i] = ((bits >> i) & 1) != 0
	}
	for i := 8; i < 15; i++ {
		grid[size-15+i][8] = ((bits >> i) & 1) != 0
	}
	// Fixed dark module.
	grid[size-8][8] = true
}

func placeQRDataBits(grid, isFunc [][]bool, bits []bool) {
	size := len(grid)
	bitIdx := 0
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < size; vert++ {
			for j := 0; j < 2; j++ {
				col := right - j
				upward := ((right + 1) & 2) == 0
				row := vert
				if upward {
					row = size - 1 - vert
				}
				if !isFunc[row][col] && bitIdx < len(bits) {
					grid[row][col] = bits[bitIdx]
					bitIdx++
				}
			}
		}
	}
}

func applyQRMask(grid, isFunc [][]bool, mask int) {
	size := len(grid)
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if isFunc[r][c] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (r+c)%2 == 0
			case 1:
				invert = r%2 == 0
			case 2:
				invert = c%3 == 0
			case 3:
				invert = (r+c)%3 == 0
			case 4:
				invert = (r/2+c/3)%2 == 0
			case 5:
				invert = (r*c)%2+(r*c)%3 == 0
			case 6:
				invert = ((r*c)%2+(r*c)%3)%2 == 0
			case 7:
				invert = ((r+c)%2+(r*c)%3)%2 == 0
			}
			if invert {
				grid[r][c] = !grid[r][c]
			}
		}
	}
}

// qrPenaltyScore implements the four ISO/IEC 18004 §8.8.2 masking penalty rules.
func qrPenaltyScore(grid [][]bool) int {
	size := len(grid)
	penalty := 0

	// Rule 1 & 3 along rows
	for r := 0; r < size; r++ {
		runColor := false
		runLen := 0
		var hist [7]int
		for c := 0; c < size; c++ {
			cur := grid[r][c]
			if cur == runColor {
				runLen++
				if runLen == 5 {
					penalty += 3
				} else if runLen > 5 {
					penalty++
				}
			} else {
				pushRun(&hist, runLen)
				if !runColor && hasFinderPattern(hist) {
					penalty += 40
				}
				runColor = cur
				runLen = 1
			}
		}
		pushRun(&hist, runLen)
		if !runColor && hasFinderPattern(hist) {
			penalty += 40
		}
		if runColor {
			// Check trailing finder pattern flanked by virtual white border.
			pushRun(&hist, size)
			if hasFinderPattern(hist) {
				penalty += 40
			}
		}
	}

	// Rule 1 & 3 along columns
	for c := 0; c < size; c++ {
		runColor := false
		runLen := 0
		var hist [7]int
		for r := 0; r < size; r++ {
			cur := grid[r][c]
			if cur == runColor {
				runLen++
				if runLen == 5 {
					penalty += 3
				} else if runLen > 5 {
					penalty++
				}
			} else {
				pushRun(&hist, runLen)
				if !runColor && hasFinderPattern(hist) {
					penalty += 40
				}
				runColor = cur
				runLen = 1
			}
		}
		pushRun(&hist, runLen)
		if !runColor && hasFinderPattern(hist) {
			penalty += 40
		}
		if runColor {
			pushRun(&hist, size)
			if hasFinderPattern(hist) {
				penalty += 40
			}
		}
	}

	// Rule 2: 2x2 same-color blocks
	for r := 0; r < size-1; r++ {
		for c := 0; c < size-1; c++ {
			v := grid[r][c]
			if v == grid[r][c+1] && v == grid[r+1][c] && v == grid[r+1][c+1] {
				penalty += 3
			}
		}
	}

	// Rule 4: dark module balance
	dark := 0
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if grid[r][c] {
				dark++
			}
		}
	}
	total := size * size
	k := (absInt(dark*20-total*10) + total - 1) / total
	if k > 0 {
		penalty += (k - 1) * 10
	}
	return penalty
}

func pushRun(hist *[7]int, length int) {
	copy(hist[1:], hist[:6])
	hist[0] = length
}

func hasFinderPattern(h [7]int) bool {
	n := h[1]
	if n <= 0 || h[2] != n || h[3] != n*3 || h[4] != n || h[5] != n {
		return false
	}
	core := (h[0] >= n*4 && h[6] >= 0) || (h[6] >= n*4 && h[0] >= 0)
	_ = core
	return (h[0] >= n*4) || (h[6] >= n*4)
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
