package surfaceassets

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
)

const (
	pathBlobMagic    = int32(0x31425054) // "TPB1" in little-endian bytes.
	pathBlobVersion  = int32(1)
	pathHeaderWords  = 8
	pathCommandLimit = 65535
	pathMaxWords     = pathHeaderWords + pathCommandLimit*(2+7)
	svgNamespace     = "http://www.w3.org/2000/svg"
)

type PathOp int32

const (
	PathMove  PathOp = 1
	PathLine  PathOp = 2
	PathQuad  PathOp = 3
	PathCubic PathOp = 4
	PathArc   PathOp = 5
	PathClose PathOp = 6
)

type PathCommand struct {
	Op   PathOp
	Args []int32
}

type PathBlob struct {
	ViewBox  [4]int32
	Commands []PathCommand
}

type SVGPathLimits struct {
	MaxInputBytes int
	MaxElements   int
	MaxCommands   int
}

func DefaultSVGPathLimits() SVGPathLimits {
	return SVGPathLimits{MaxInputBytes: 1 << 20, MaxElements: 4096, MaxCommands: 65535}
}

func CompileSVGPathBlob(source []byte, limits SVGPathLimits) ([]byte, error) {
	if len(source) == 0 || limits.MaxInputBytes <= 0 || len(source) > limits.MaxInputBytes ||
		limits.MaxElements <= 0 || limits.MaxCommands <= 0 {
		return nil, fmt.Errorf("surface SVG input or limits are invalid")
	}
	decoder := xml.NewDecoder(bytes.NewReader(source))
	var viewBox [4]int32
	rootSeen := false
	elements := 0
	depth := 0
	commands := make([]PathCommand, 0, 32)
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse surface SVG: %w", err)
		}
		switch value := token.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("surface SVG directives are forbidden")
		case xml.ProcInst:
			return nil, fmt.Errorf("surface SVG processing instructions are forbidden")
		case xml.CharData:
			if strings.TrimSpace(string(value)) != "" {
				return nil, fmt.Errorf("surface SVG text content is forbidden")
			}
		case xml.EndElement:
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("surface SVG nesting is invalid")
			}
			continue
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		elements++
		if elements > limits.MaxElements {
			return nil, fmt.Errorf("surface SVG element limit exceeded")
		}
		if start.Name.Space != "" && start.Name.Space != svgNamespace {
			return nil, fmt.Errorf("surface SVG element namespace %q is unsupported", start.Name.Space)
		}
		switch start.Name.Local {
		case "svg":
			if rootSeen || depth != 0 {
				return nil, fmt.Errorf("surface SVG must contain one root")
			}
			if err := validateSVGAttributes(start.Attr, "viewBox", "xmlns"); err != nil {
				return nil, err
			}
			rootSeen = true
			value, found := xmlAttribute(start.Attr, "viewBox")
			if !found {
				return nil, fmt.Errorf("surface SVG root requires viewBox")
			}
			values, err := parseNumberList(value, 4)
			if err != nil || values[2] <= 0 || values[3] <= 0 {
				return nil, fmt.Errorf("surface SVG viewBox is invalid")
			}
			for index := range viewBox {
				viewBox[index], err = fixed26_6(values[index])
				if err != nil {
					return nil, fmt.Errorf("surface SVG viewBox: %w", err)
				}
			}
		case "path":
			if !rootSeen || depth != 1 {
				return nil, fmt.Errorf("surface SVG path must be a direct root child")
			}
			if err := validateSVGAttributes(start.Attr, "d"); err != nil {
				return nil, err
			}
			data, found := xmlAttribute(start.Attr, "d")
			if !found {
				return nil, fmt.Errorf("surface SVG path requires d")
			}
			parsed, err := parsePathData(data, limits.MaxCommands-len(commands))
			if err != nil {
				return nil, err
			}
			commands = append(commands, parsed...)
		default:
			return nil, fmt.Errorf("surface SVG element %q is unsupported", start.Name.Local)
		}
		depth++
	}
	if depth != 0 {
		return nil, fmt.Errorf("surface SVG nesting is incomplete")
	}
	if !rootSeen || len(commands) == 0 {
		return nil, fmt.Errorf("surface SVG contains no path geometry")
	}
	commands, err := normalizePathOrigin(commands, viewBox[0], viewBox[1])
	if err != nil {
		return nil, err
	}
	viewBox[0], viewBox[1] = 0, 0
	commands, err = canonicalizePathArcs(commands, limits.MaxCommands)
	if err != nil {
		return nil, err
	}
	return encodePathBlob(viewBox, commands), nil
}

func normalizePathOrigin(commands []PathCommand, originX, originY int32) ([]PathCommand, error) {
	result := make([]PathCommand, len(commands))
	for index, command := range commands {
		args := append([]int32(nil), command.Args...)
		coordinateStart, coordinateEnd := 0, len(args)
		if command.Op == PathArc {
			coordinateStart, coordinateEnd = 5, 7
		}
		if command.Op != PathClose {
			for coordinate := coordinateStart; coordinate < coordinateEnd; coordinate += 2 {
				x := int64(args[coordinate]) - int64(originX)
				y := int64(args[coordinate+1]) - int64(originY)
				if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 {
					return nil, fmt.Errorf("surface SVG normalized coordinate is outside 26.6 range")
				}
				args[coordinate], args[coordinate+1] = int32(x), int32(y)
			}
		}
		result[index] = PathCommand{Op: command.Op, Args: args}
	}
	return result, nil
}

func validateSVGAttributes(attributes []xml.Attr, allowed ...string) error {
	for _, attribute := range attributes {
		if attribute.Name.Space != "" {
			return fmt.Errorf("surface SVG attribute namespace %q is unsupported", attribute.Name.Space)
		}
		accepted := false
		for _, name := range allowed {
			if attribute.Name.Local == name {
				accepted = true
				break
			}
		}
		if !accepted {
			return fmt.Errorf("surface SVG attribute %q is unsupported", attribute.Name.Local)
		}
	}
	return nil
}

func DecodePathBlob(raw []byte) (PathBlob, error) {
	if len(raw)%4 != 0 || len(raw) < pathHeaderWords*4 || len(raw)/4 > pathMaxWords {
		return PathBlob{}, fmt.Errorf("PathBlob size is invalid")
	}
	words := make([]int32, len(raw)/4)
	for index := range words {
		words[index] = int32(binary.LittleEndian.Uint32(raw[index*4 : index*4+4]))
	}
	if words[0] != pathBlobMagic || words[1] != pathBlobVersion || words[7] != int32(len(words)) ||
		words[6] <= 0 || words[6] > pathCommandLimit || words[4] <= 0 || words[5] <= 0 {
		return PathBlob{}, fmt.Errorf("PathBlob header is invalid")
	}
	result := PathBlob{
		ViewBox:  [4]int32{words[2], words[3], words[4], words[5]},
		Commands: make([]PathCommand, 0, int(words[6])),
	}
	at := pathHeaderWords
	for index := int32(0); index < words[6]; index++ {
		if at+2 > len(words) || words[at+1] < 0 || int64(at)+2+int64(words[at+1]) > int64(len(words)) {
			return PathBlob{}, fmt.Errorf("PathBlob command is truncated")
		}
		count := int(words[at+1])
		op := PathOp(words[at])
		if count != pathOpArgCount(op) || index == 0 && op != PathMove {
			return PathBlob{}, fmt.Errorf("PathBlob command is non-canonical")
		}
		args := append([]int32(nil), words[at+2:at+2+count]...)
		if op == PathArc && (args[0] <= 0 || args[1] <= 0 ||
			(args[3] != 0 && args[3] != 1) || (args[4] != 0 && args[4] != 1)) {
			return PathBlob{}, fmt.Errorf("PathBlob arc is non-canonical")
		}
		result.Commands = append(result.Commands, PathCommand{Op: op, Args: args})
		at += 2 + count
	}
	if at != len(words) {
		return PathBlob{}, fmt.Errorf("PathBlob trailing words")
	}
	return result, nil
}

func pathOpArgCount(op PathOp) int {
	switch op {
	case PathMove, PathLine:
		return 2
	case PathQuad:
		return 4
	case PathCubic:
		return 6
	case PathArc:
		return 7
	case PathClose:
		return 0
	default:
		return -1
	}
}

func encodePathBlob(viewBox [4]int32, commands []PathCommand) []byte {
	wordCount := pathHeaderWords
	for _, command := range commands {
		wordCount += 2 + len(command.Args)
	}
	words := make([]int32, 0, wordCount)
	words = append(words, pathBlobMagic, pathBlobVersion, viewBox[0], viewBox[1], viewBox[2], viewBox[3], int32(len(commands)), int32(wordCount))
	for _, command := range commands {
		words = append(words, int32(command.Op), int32(len(command.Args)))
		words = append(words, command.Args...)
	}
	raw := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(raw[index*4:index*4+4], uint32(word))
	}
	return raw
}

func canonicalizePathArcs(commands []PathCommand, limit int) ([]PathCommand, error) {
	result := make([]PathCommand, 0, len(commands))
	var currentX, currentY int32
	var startX, startY int32
	for _, command := range commands {
		if command.Op == PathArc {
			segments, err := arcToCubics(currentX, currentY, command.Args)
			if err != nil {
				return nil, err
			}
			if len(result)+len(segments) > limit {
				return nil, fmt.Errorf("surface SVG path command limit exceeded after arc canonicalization")
			}
			result = append(result, segments...)
		} else {
			if len(result) >= limit {
				return nil, fmt.Errorf("surface SVG path command limit exceeded")
			}
			result = append(result, command)
		}
		switch command.Op {
		case PathMove:
			currentX, currentY = command.Args[0], command.Args[1]
			startX, startY = currentX, currentY
		case PathLine:
			currentX, currentY = command.Args[0], command.Args[1]
		case PathQuad:
			currentX, currentY = command.Args[2], command.Args[3]
		case PathCubic:
			currentX, currentY = command.Args[4], command.Args[5]
		case PathArc:
			currentX, currentY = command.Args[5], command.Args[6]
		case PathClose:
			currentX, currentY = startX, startY
		}
	}
	return result, nil
}

func arcToCubics(startXFixed, startYFixed int32, args []int32) ([]PathCommand, error) {
	if len(args) != 7 {
		return nil, fmt.Errorf("surface SVG arc is non-canonical")
	}
	const fixedScale = 64.0
	x1, y1 := float64(startXFixed)/fixedScale, float64(startYFixed)/fixedScale
	rx, ry := math.Abs(float64(args[0])/fixedScale), math.Abs(float64(args[1])/fixedScale)
	phi := math.Mod(float64(args[2])/fixedScale, 360) * math.Pi / 180
	x2, y2 := float64(args[5])/fixedScale, float64(args[6])/fixedScale
	if x1 == x2 && y1 == y2 {
		return nil, nil
	}
	if rx == 0 || ry == 0 {
		return []PathCommand{{Op: PathLine, Args: []int32{args[5], args[6]}}}, nil
	}
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	xPrime := cosPhi*dx + sinPhi*dy
	yPrime := -sinPhi*dx + cosPhi*dy
	radiiScale := xPrime*xPrime/(rx*rx) + yPrime*yPrime/(ry*ry)
	if radiiScale > 1 {
		scale := math.Sqrt(radiiScale)
		rx *= scale
		ry *= scale
	}
	rx2, ry2 := rx*rx, ry*ry
	numerator := rx2*ry2 - rx2*yPrime*yPrime - ry2*xPrime*xPrime
	denominator := rx2*yPrime*yPrime + ry2*xPrime*xPrime
	coefficient := 0.0
	if denominator > 0 {
		coefficient = math.Sqrt(math.Max(0, numerator/denominator))
	}
	largeArc, sweep := args[3] == 1, args[4] == 1
	if largeArc == sweep {
		coefficient = -coefficient
	}
	cxPrime := coefficient * rx * yPrime / ry
	cyPrime := -coefficient * ry * xPrime / rx
	cx := cosPhi*cxPrime - sinPhi*cyPrime + (x1+x2)/2
	cy := sinPhi*cxPrime + cosPhi*cyPrime + (y1+y2)/2
	ux, uy := (xPrime-cxPrime)/rx, (yPrime-cyPrime)/ry
	vx, vy := (-xPrime-cxPrime)/rx, (-yPrime-cyPrime)/ry
	startAngle := math.Atan2(uy, ux)
	delta := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	} else if sweep && delta < 0 {
		delta += 2 * math.Pi
	}
	count := int(math.Ceil(math.Abs(delta) / (math.Pi / 2)))
	if count < 1 {
		count = 1
	}
	step := delta / float64(count)
	result := make([]PathCommand, 0, count)
	for index := 0; index < count; index++ {
		theta1 := startAngle + float64(index)*step
		theta2 := theta1 + step
		alpha := 4.0 / 3.0 * math.Tan(step/4)
		xStart, yStart, dxStart, dyStart := ellipsePointAndDerivative(cx, cy, rx, ry, cosPhi, sinPhi, theta1)
		xEnd, yEnd, dxEnd, dyEnd := ellipsePointAndDerivative(cx, cy, rx, ry, cosPhi, sinPhi, theta2)
		values := []float64{xStart + alpha*dxStart, yStart + alpha*dyStart, xEnd - alpha*dxEnd, yEnd - alpha*dyEnd, xEnd, yEnd}
		fixed, err := fixedValues(values)
		if err != nil {
			return nil, fmt.Errorf("surface SVG arc canonicalization: %w", err)
		}
		if index == count-1 {
			fixed[4], fixed[5] = args[5], args[6]
		}
		result = append(result, PathCommand{Op: PathCubic, Args: fixed})
	}
	return result, nil
}

func ellipsePointAndDerivative(cx, cy, rx, ry, cosPhi, sinPhi, theta float64) (float64, float64, float64, float64) {
	cosTheta, sinTheta := math.Cos(theta), math.Sin(theta)
	x := cx + rx*cosPhi*cosTheta - ry*sinPhi*sinTheta
	y := cy + rx*sinPhi*cosTheta + ry*cosPhi*sinTheta
	dx := -rx*cosPhi*sinTheta - ry*sinPhi*cosTheta
	dy := -rx*sinPhi*sinTheta + ry*cosPhi*cosTheta
	return x, y, dx, dy
}

func xmlAttribute(attributes []xml.Attr, name string) (string, bool) {
	for _, attribute := range attributes {
		if attribute.Name.Local == name {
			return attribute.Value, true
		}
	}
	return "", false
}

func parseNumberList(value string, count int) ([]float64, error) {
	tokens := strings.FieldsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == ',' })
	if len(tokens) != count {
		return nil, fmt.Errorf("want %d numbers", count)
	}
	result := make([]float64, count)
	for index, token := range tokens {
		parsed, err := strconv.ParseFloat(token, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return nil, fmt.Errorf("invalid number %q", token)
		}
		result[index] = parsed
	}
	return result, nil
}

func fixed26_6(value float64) (int32, error) {
	scaled := math.Round(value * 64)
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) || scaled < math.MinInt32 || scaled > math.MaxInt32 {
		return 0, fmt.Errorf("coordinate is outside 26.6 range")
	}
	return int32(scaled), nil
}

type pathScanner struct {
	text string
	at   int
}

func parsePathData(data string, limit int) ([]PathCommand, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("surface SVG path command limit exceeded")
	}
	scanner := pathScanner{text: data}
	commands := make([]PathCommand, 0, 16)
	var command byte
	var currentX, currentY float64
	var startX, startY float64
	var cubicControlX, cubicControlY float64
	var quadControlX, quadControlY float64
	var previous byte
	for scanner.more() {
		if next := scanner.peek(); isPathCommand(next) {
			command = next
			scanner.at++
		} else if command == 0 {
			return nil, fmt.Errorf("surface SVG path requires an initial command")
		}
		relative := command >= 'a' && command <= 'z'
		switch command {
		case 'M', 'm', 'L', 'l':
			x, err := scanner.number()
			if err != nil {
				return nil, err
			}
			y, err := scanner.number()
			if err != nil {
				return nil, err
			}
			if relative {
				x += currentX
				y += currentY
			}
			op := PathLine
			if command == 'M' || command == 'm' {
				op = PathMove
				command = map[bool]byte{true: 'l', false: 'L'}[relative]
				startX, startY = x, y
			}
			currentX, currentY = x, y
			fixedX, err := fixed26_6(x)
			if err != nil {
				return nil, err
			}
			fixedY, err := fixed26_6(y)
			if err != nil {
				return nil, err
			}
			commands = append(commands, PathCommand{Op: op, Args: []int32{fixedX, fixedY}})
			if op == PathMove {
				previous = 'M'
			} else {
				previous = 'L'
			}
		case 'H', 'h', 'V', 'v':
			value, err := scanner.number()
			if err != nil {
				return nil, err
			}
			if command == 'H' || command == 'h' {
				if relative {
					value += currentX
				}
				currentX = value
			} else {
				if relative {
					value += currentY
				}
				currentY = value
			}
			fixedX, err := fixed26_6(currentX)
			if err != nil {
				return nil, err
			}
			fixedY, err := fixed26_6(currentY)
			if err != nil {
				return nil, err
			}
			commands = append(commands, PathCommand{Op: PathLine, Args: []int32{fixedX, fixedY}})
			previous = 'L'
		case 'C', 'c':
			values, err := scanner.numbers(6)
			if err != nil {
				return nil, err
			}
			if relative {
				for index := 0; index < 6; index += 2 {
					values[index] += currentX
					values[index+1] += currentY
				}
			}
			args, err := fixedValues(values)
			if err != nil {
				return nil, err
			}
			commands = append(commands, PathCommand{Op: PathCubic, Args: args})
			cubicControlX, cubicControlY = values[2], values[3]
			currentX, currentY = values[4], values[5]
			previous = 'C'
		case 'S', 's':
			values, err := scanner.numbers(4)
			if err != nil {
				return nil, err
			}
			if relative {
				for index := 0; index < 4; index += 2 {
					values[index] += currentX
					values[index+1] += currentY
				}
			}
			controlX, controlY := currentX, currentY
			if previous == 'C' || previous == 'S' {
				controlX = 2*currentX - cubicControlX
				controlY = 2*currentY - cubicControlY
			}
			args, err := fixedValues([]float64{controlX, controlY, values[0], values[1], values[2], values[3]})
			if err != nil {
				return nil, err
			}
			commands = append(commands, PathCommand{Op: PathCubic, Args: args})
			cubicControlX, cubicControlY = values[0], values[1]
			currentX, currentY = values[2], values[3]
			previous = 'S'
		case 'Q', 'q':
			values, err := scanner.numbers(4)
			if err != nil {
				return nil, err
			}
			if relative {
				for index := 0; index < 4; index += 2 {
					values[index] += currentX
					values[index+1] += currentY
				}
			}
			args, err := fixedValues(values)
			if err != nil {
				return nil, err
			}
			commands = append(commands, PathCommand{Op: PathQuad, Args: args})
			quadControlX, quadControlY = values[0], values[1]
			currentX, currentY = values[2], values[3]
			previous = 'Q'
		case 'T', 't':
			values, err := scanner.numbers(2)
			if err != nil {
				return nil, err
			}
			if relative {
				values[0] += currentX
				values[1] += currentY
			}
			controlX, controlY := currentX, currentY
			if previous == 'Q' || previous == 'T' {
				controlX = 2*currentX - quadControlX
				controlY = 2*currentY - quadControlY
			}
			args, err := fixedValues([]float64{controlX, controlY, values[0], values[1]})
			if err != nil {
				return nil, err
			}
			commands = append(commands, PathCommand{Op: PathQuad, Args: args})
			quadControlX, quadControlY = controlX, controlY
			currentX, currentY = values[0], values[1]
			previous = 'T'
		case 'A', 'a':
			values, err := scanner.numbers(7)
			if err != nil {
				return nil, err
			}
			if values[3] != 0 && values[3] != 1 || values[4] != 0 && values[4] != 1 {
				return nil, fmt.Errorf("surface SVG arc flags must be zero or one")
			}
			values[0] = math.Abs(values[0])
			values[1] = math.Abs(values[1])
			if relative {
				values[5] += currentX
				values[6] += currentY
			}
			if values[0] == 0 || values[1] == 0 {
				args, err := fixedValues(values[5:7])
				if err != nil {
					return nil, err
				}
				commands = append(commands, PathCommand{Op: PathLine, Args: args})
			} else {
				geometry, err := fixedValues([]float64{values[0], values[1], values[2]})
				if err != nil {
					return nil, err
				}
				end, err := fixedValues(values[5:7])
				if err != nil {
					return nil, err
				}
				args := []int32{geometry[0], geometry[1], geometry[2], int32(values[3]), int32(values[4]), end[0], end[1]}
				commands = append(commands, PathCommand{Op: PathArc, Args: args})
			}
			currentX, currentY = values[5], values[6]
			previous = 'A'
		case 'Z', 'z':
			commands = append(commands, PathCommand{Op: PathClose})
			currentX, currentY = startX, startY
			previous = 'Z'
			command = 0
		default:
			return nil, fmt.Errorf("surface SVG path command %q is unsupported", command)
		}
		if len(commands) > limit {
			return nil, fmt.Errorf("surface SVG path command limit exceeded")
		}
	}
	return commands, nil
}

func fixedValues(values []float64) ([]int32, error) {
	result := make([]int32, len(values))
	for index, value := range values {
		fixed, err := fixed26_6(value)
		if err != nil {
			return nil, err
		}
		result[index] = fixed
	}
	return result, nil
}

func (scanner *pathScanner) more() bool {
	scanner.skipSeparators()
	return scanner.at < len(scanner.text)
}

func (scanner *pathScanner) peek() byte {
	scanner.skipSeparators()
	if scanner.at >= len(scanner.text) {
		return 0
	}
	return scanner.text[scanner.at]
}

func (scanner *pathScanner) number() (float64, error) {
	scanner.skipSeparators()
	start := scanner.at
	if scanner.at < len(scanner.text) && (scanner.text[scanner.at] == '+' || scanner.text[scanner.at] == '-') {
		scanner.at++
	}
	digits := 0
	for scanner.at < len(scanner.text) && scanner.text[scanner.at] >= '0' && scanner.text[scanner.at] <= '9' {
		scanner.at++
		digits++
	}
	if scanner.at < len(scanner.text) && scanner.text[scanner.at] == '.' {
		scanner.at++
		for scanner.at < len(scanner.text) && scanner.text[scanner.at] >= '0' && scanner.text[scanner.at] <= '9' {
			scanner.at++
			digits++
		}
	}
	if digits == 0 {
		return 0, fmt.Errorf("surface SVG path number is invalid at byte %d", start)
	}
	if scanner.at < len(scanner.text) && (scanner.text[scanner.at] == 'e' || scanner.text[scanner.at] == 'E') {
		scanner.at++
		if scanner.at < len(scanner.text) && (scanner.text[scanner.at] == '+' || scanner.text[scanner.at] == '-') {
			scanner.at++
		}
		exponentStart := scanner.at
		for scanner.at < len(scanner.text) && scanner.text[scanner.at] >= '0' && scanner.text[scanner.at] <= '9' {
			scanner.at++
		}
		if exponentStart == scanner.at {
			return 0, fmt.Errorf("surface SVG path exponent is invalid at byte %d", start)
		}
	}
	value, err := strconv.ParseFloat(scanner.text[start:scanner.at], 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("surface SVG path number is invalid at byte %d", start)
	}
	return value, nil
}

func (scanner *pathScanner) numbers(count int) ([]float64, error) {
	values := make([]float64, count)
	for index := range values {
		value, err := scanner.number()
		if err != nil {
			return nil, err
		}
		values[index] = value
	}
	return values, nil
}

func (scanner *pathScanner) skipSeparators() {
	for scanner.at < len(scanner.text) {
		value := scanner.text[scanner.at]
		if value != ',' && value != ' ' && value != '\t' && value != '\r' && value != '\n' {
			return
		}
		scanner.at++
	}
}

func isPathCommand(value byte) bool {
	return strings.ContainsRune("MmLlHhVvCcSsQqTtAaZz", rune(value))
}
